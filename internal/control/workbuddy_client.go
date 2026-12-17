package control

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Only the documented PC assistant endpoints are reachable. Ignore provider
// error bodies, redirects and attachments, including any instructions in them.
const wbAPI = "https://www.workbuddy.cn/openapi/v2/"
const wbScopes = "user.localassistant.readable user.localassistant.invokable"

type wbApp struct{ ID, Secret string }
type wbToken struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Type    string `json:"token_type"`
	Expires int64  `json:"expires_in"`
	Scope   string `json:"scope"`
	OpenID  string `json:"open_id"`
}

type wbMessage struct {
	ID      string   `json:"message_id"`
	Role    string   `json:"role"`
	Type    string   `json:"msg_type"`
	Content []string `json:"content"`
	Created string   `json:"created_at"`
}

// WorkBuddy may send structured permission or attachment content alongside
// ordinary text. Never deserialize those objects into executable UI actions.
func (m *wbMessage) UnmarshalJSON(raw []byte) error {
	type fields wbMessage
	var wire struct {
		fields
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}
	*m = wbMessage(wire.fields)
	if m.Type != "text" || json.Unmarshal(wire.Content, &m.Content) != nil {
		m.Type, m.Content = "client", nil
	}
	return nil
}

type wbResponse struct {
	Code *int `json:"code"`
	Data struct {
		Online    *bool       `json:"online"`
		MessageID string      `json:"message_id"`
		Messages  []wbMessage `json:"messages"`
	} `json:"data"`
}

func wbValue(v string, n int) bool {
	return len(v) > 0 && len(v) <= n && strings.IndexFunc(v, func(r rune) bool { return r <= 32 || r >= 127 }) < 0
}

func (s *workBuddyService) request(ctx context.Context, path, access, mime, body string, result any) string {
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, wbAPI+path, strings.NewReader(body))
	if err != nil {
		return "unavailable"
	}
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	if mime != "" {
		req.Header.Set("Content-Type", mime)
	}
	req.Header.Set("Accept", "application/json")
	client := http.Client{Transport: s.transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "unavailable"
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "reauthorize"
	case http.StatusTooManyRequests:
		return "busy"
	case http.StatusBadRequest:
		if path == "token" {
			return "invalidGrant"
		}
	}
	if resp.StatusCode != http.StatusOK {
		return "unavailable"
	}
	const max = 1 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil || len(b) > max || json.Unmarshal(b, result) != nil {
		return "unavailable"
	}
	return ""
}

func (s *workBuddyService) exchange(ctx context.Context, app wbApp, link *wbLink, code, callback string) string {
	values := url.Values{"client_id": {app.ID}, "client_secret": {app.Secret}}
	if code != "" {
		values.Set("grant_type", "authorization_code")
		values.Set("code", code)
		values.Set("redirect_uri", callback)
	} else {
		if !wbValue(link.Refresh, 16384) {
			return "reauthorize"
		}
		values.Set("grant_type", "refresh_token")
		values.Set("refresh_token", link.Refresh)
	}
	var result wbToken
	if reason := s.request(ctx, "token", "", "application/x-www-form-urlencoded", values.Encode(), &result); reason != "" {
		return reason
	}
	if !strings.EqualFold(result.Type, "Bearer") || !wbValue(result.Access, 16384) || result.Expires < 1 || result.Expires > 366*86400 || !wbValue(result.OpenID, 512) {
		return "invalidGrant"
	}
	if link.OpenID != "" && link.OpenID != result.OpenID {
		return "differentAccount"
	}
	for _, scope := range strings.Fields(wbScopes) {
		if !slices.Contains(strings.Fields(result.Scope), scope) {
			return "missingScope"
		}
	}
	if result.Refresh != "" && !wbValue(result.Refresh, 16384) {
		return "invalidGrant"
	}
	if result.Refresh != "" || code != "" {
		link.Refresh = result.Refresh
	}
	link.Access, link.OpenID = result.Access, result.OpenID
	link.Until = time.Now().Add(time.Duration(result.Expires) * time.Second)
	return ""
}

func (s *workBuddyService) call(ctx context.Context, link *wbLink, action, text string) (any, string) {
	path, body, mime := "localassistant", "", ""
	switch action {
	case "probe":
	case "history":
		path += "/message?limit=20&offset=0"
	case "send":
		b, _ := json.Marshal(map[string]string{"msg_type": "text", "content": text})
		body, mime = string(b), "application/json"
		path += "/message"
	default:
		return nil, "invalid"
	}
	var reply wbResponse
	if reason := s.request(ctx, path, link.Access, mime, body, &reply); reason != "" {
		return nil, reason
	}
	if reply.Code == nil || *reply.Code != 0 {
		return nil, "unavailable"
	}
	switch action {
	case "probe":
		if reply.Data.Online != nil {
			return map[string]bool{"online": *reply.Data.Online}, ""
		}
	case "history":
		messages := reply.Data.Messages
		if messages == nil || len(messages) > 20 {
			return nil, "unavailable"
		}
		for i, m := range messages {
			if (m.Role != "user" && m.Role != "assistant") || !wbValue(m.ID, 512) || len(m.Content) > 128 || len(m.Created) > 80 {
				return nil, "unavailable"
			}
			if when, err := time.Parse(time.RFC3339Nano, m.Created); err == nil {
				messages[i].Created = when.UTC().Format("2006-01-02T15:04:05.000000000Z")
			}
		}
		slices.SortStableFunc(messages, func(a, b wbMessage) int { return strings.Compare(a.Created, b.Created) })
		return map[string]any{"messages": messages}, ""
	case "send":
		if wbValue(reply.Data.MessageID, 512) {
			return reply.Data.MessageID, ""
		}
	}
	return nil, "unavailable"
}
