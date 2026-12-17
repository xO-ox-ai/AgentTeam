package control

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// A local assistant belongs to an authorized user, not to a named Codex
// executor. Its OAuth credentials and messages stay out of the executor bridge.
type wbLink struct {
	App                                         wbApp
	ClientID, Access, Refresh, OpenID, Revision string
	Until                                       time.Time
	NextID                                      string
	Last                                        wbReceipt
}
type wbReceipt struct{ ID, Hash, Message string }
type wbInput struct {
	ClientID string `json:"client_id"`
	Secret   string `json:"client_secret"`
	Code     string `json:"code"`
	State    string `json:"state"`
	Revision string `json:"revision"`
	ID       string `json:"request_id"`
	Text     string `json:"text"`
}
type wbAttempt struct {
	hash     string
	until    time.Time
	app      wbApp
	personal bool
}
type workBuddyService struct {
	transport http.RoundTripper
	active    map[string]bool
	mu        sync.Mutex
	attempts  map[string]wbAttempt
}

func workBuddyOwner(session browserSession) string {
	return hashToken(session.Group + "\x00" + session.AccountID + "\x00" + strings.ToLower(strings.TrimSpace(session.Email)))
}

func (s *Store) wbCipher() cipher.AEAD {
	k := hmac.New(sha256.New, s.secret)
	k.Write([]byte("agentteam/workbuddy/credentials/v1"))
	block, _ := aes.NewCipher(k.Sum(nil))
	aead, _ := cipher.NewGCMWithRandomNonce(block)
	return aead
}

func (s *Store) wbLoad(owner string) (wbLink, error) {
	var link wbLink
	s.mu.Lock()
	sealed, ok := s.data.WorkBuddy[owner]
	s.mu.Unlock()
	if !ok {
		return link, nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(sealed)
	if err != nil {
		return link, err
	}
	data, err := s.wbCipher().Open(nil, nil, raw, []byte(owner))
	if err != nil {
		return link, err
	}
	if err = json.Unmarshal(data, &link); err != nil || link.Revision == "" {
		return wbLink{}, errors.New("invalid WorkBuddy record")
	}
	return link, nil
}

func (s *Store) wbSave(owner string, link *wbLink) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.WorkBuddy == nil {
		s.data.WorkBuddy = map[string]string{}
	}
	old, exists := s.data.WorkBuddy[owner]
	if link == nil {
		delete(s.data.WorkBuddy, owner)
	} else {
		data, err := json.Marshal(link)
		if err != nil {
			return err
		}
		s.data.WorkBuddy[owner] = base64.RawStdEncoding.EncodeToString(s.wbCipher().Seal(nil, nil, data, []byte(owner)))
	}
	if err := s.saveLocked(); err != nil {
		if exists {
			s.data.WorkBuddy[owner] = old
		} else {
			delete(s.data.WorkBuddy, owner)
		}
		return err
	}
	return nil
}

// Avoid overlapping provider requests or credential replacement for one owner.
// A slow provider request must not lock unrelated browser accounts.
func (w *workBuddyService) begin(owner string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.active == nil {
		w.active = make(map[string]bool)
	}
	if w.active[owner] {
		return false
	}
	w.active[owner] = true
	return true
}

func (w *workBuddyService) end(owner string) {
	w.mu.Lock()
	delete(w.active, owner)
	w.mu.Unlock()
}

func (w *workBuddyService) putAttempt(key string, next wbAttempt) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.attempts == nil {
		w.attempts = map[string]wbAttempt{}
	}
	now := time.Now()
	for k, v := range w.attempts {
		if !v.until.After(now) {
			delete(w.attempts, k)
		}
	}
	if next.hash == "" {
		delete(w.attempts, key)
		return true
	}
	if _, exists := w.attempts[key]; !exists && len(w.attempts) >= 512 {
		return false
	}
	w.attempts[key] = next
	// A cancelled authorization must not hold an app secret indefinitely.
	hash := next.hash
	time.AfterFunc(time.Until(next.until), func() { w.takeAttempt(key, hash) })
	return true
}

func (w *workBuddyService) takeAttempt(key, hash string) (wbAttempt, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	attempt, ok := w.attempts[key]
	if !ok || !hmac.Equal([]byte(attempt.hash), []byte(hash)) {
		return wbAttempt{}, false
	}
	delete(w.attempts, key)
	return attempt, attempt.until.After(time.Now())
}

// Top-level OAuth redirects omit our Strict session cookie. Serve a no-store
// page and finish with a same-origin, CSRF-protected POST in the original session.
func workBuddyReturn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = io.WriteString(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>WorkBuddy</title><script src="/workbuddy-return.js" defer></script></head><body>WorkBuddy…</body></html>`)
}

func (s *Server) workBuddyAPI(w http.ResponseWriter, r *http.Request, session browserSession) {
	w.Header().Set("Cache-Control", "no-store")
	fail := func(reason string) { writeJSON(w, http.StatusOK, map[string]string{"problem": reason}) }
	ok := func(data any) { writeJSON(w, http.StatusOK, data) }
	if session.Group == "" || session.AccountID == "" || session.CSRF == "" {
		rejectHTTP(w, 403)
		return
	}
	owner := workBuddyOwner(session)
	wb := &s.workBuddy
	if !wb.begin(owner) {
		fail("busy")
		return
	}
	defer wb.end(owner)
	var in wbInput
	action := r.PathValue("action")
	if r.Method == http.MethodPost && !decode(w, r, &in) {
		return
	}
	if action == "unlink" {
		wb.putAttempt(owner, wbAttempt{})
		link, err := s.store.wbLoad(owner)
		if err == nil && link.Revision != in.Revision {
			fail("changed")
			return
		}
		if s.store.wbSave(owner, nil) != nil {
			fail("storage")
			return
		}
		ok(map[string]bool{"linked": false})
		return
	}
	link, err := s.store.wbLoad(owner)
	if err != nil {
		fail("storage")
		return
	}
	app := wbApp{os.Getenv("AGENTTEAM_WORKBUDDY_CLIENT_ID"), os.Getenv("AGENTTEAM_WORKBUDDY_CLIENT_SECRET")}
	personal := link.App.ID != ""
	if personal {
		app = link.App
	}
	callback := s.cfg.PublicURL + "/api/workbuddy/callback"
	public, _ := url.Parse(callback)
	secure := public != nil && (public.Scheme == "https" || public.Hostname() == "127.0.0.1" || public.Hostname() == "localhost" || public.Hostname() == "::1")
	configured := wbValue(app.ID, 256) && wbValue(app.Secret, 4096)
	if r.Method == http.MethodGet {
		ok(map[string]any{"configured": configured, "secure": secure, "callback": callback, "linked": link.Revision != "", "revision": link.Revision, "request_id": link.NextID, "scopes": wbScopes})
		return
	}
	if origin := r.Header.Get("Origin"); !secure || origin != "" && origin != s.cfg.PublicURL {
		fail("https")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	switch action {
	case "start":
		if in.ClientID != "" || in.Secret != "" {
			if link.Revision != "" || !wbValue(in.ClientID, 256) || !wbValue(in.Secret, 4096) {
				fail("invalid")
				return
			}
			app = wbApp{in.ClientID, in.Secret}
			personal = true
		} else if !configured {
			fail("setup")
			return
		}
		state := randomToken()
		attempt := wbAttempt{hash: hashToken(session.CSRF + "." + state), until: time.Now().Add(10 * time.Minute), app: app, personal: personal}
		if !wb.putAttempt(owner, attempt) {
			fail("busy")
			return
		}
		params := url.Values{"client_id": {app.ID}, "response_type": {"code"}, "redirect_uri": {callback}, "scope": {wbScopes}, "state": {state}, "prompt": {"consent"}}
		ok(map[string]string{"url": wbAPI + "authorize?" + params.Encode()})
	case "finish":
		attempt, exists := wb.takeAttempt(owner, hashToken(session.CSRF+"."+in.State))
		if !exists || len(in.State) != 64 || !wbValue(in.Code, 4096) {
			fail("expired")
			return
		}
		if reason := wb.exchange(ctx, attempt.app, &link, in.Code, callback); reason != "" {
			fail(reason)
			return
		}
		if attempt.personal {
			link.App = attempt.app
		}
		link.ClientID = attempt.app.ID
		link.Revision, link.NextID = randomToken(), randomToken()
		link.Last = wbReceipt{}
		if s.store.wbSave(owner, &link) != nil {
			fail("storage")
			return
		}
		ok(map[string]bool{"linked": true})
	case "probe", "history", "send":
		if link.Revision == "" || in.Revision != link.Revision {
			fail("changed")
			return
		}
		if !configured || app.ID != link.ClientID {
			fail("reauthorize")
			return
		}
		if action == "send" {
			if !wbValue(in.ID, 96) || len(in.ID) < 16 || len(in.Text) > 16384 || strings.TrimSpace(in.Text) == "" {
				fail("invalid")
				return
			}
			if receipt := link.Last; receipt.ID == in.ID {
				if receipt.Hash != hashToken(in.Text) {
					fail("invalid")
				} else if receipt.Message == "" {
					fail("uncertain")
				} else {
					ok(map[string]string{"message_id": receipt.Message, "request_id": link.NextID})
				}
				return
			}
			if in.ID != link.NextID {
				fail("changed")
				return
			}
		}
		if !link.Until.After(time.Now().Add(time.Minute)) {
			if reason := wb.exchange(ctx, app, &link, "", ""); reason != "" {
				fail(reason)
				return
			}
			if s.store.wbSave(owner, &link) != nil {
				fail("storage")
				return
			}
		}
		if action != "send" {
			result, reason := wb.call(ctx, &link, action, "")
			if reason != "" {
				fail(reason)
				return
			}
			ok(result)
			return
		}
		// Persist a receipt before dispatch. An uncertain send is never replayed.
		link.Last = wbReceipt{ID: in.ID, Hash: hashToken(in.Text)}
		link.NextID = randomToken()
		if s.store.wbSave(owner, &link) != nil {
			fail("storage")
			return
		}
		result, reason := wb.call(ctx, &link, "send", in.Text)
		if reason != "" {
			fail("uncertain")
			return
		}
		link.Last.Message = result.(string)
		if s.store.wbSave(owner, &link) != nil {
			fail("uncertain")
			return
		}
		ok(map[string]any{"message_id": result, "request_id": link.NextID})
	default:
		rejectHTTP(w, 404)
	}
}
