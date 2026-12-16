package control

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// The public projection is distinct from the write-only credential input.
// Controllers, collaboration state and model prompts must never serialize a secret.
type connectionTarget struct {
	Kind        string `json:"kind"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Auth        string `json:"auth"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Database    string `json:"database,omitempty"`
	Scope       string `json:"scope"`
}

type connectionInput struct {
	connectionTarget
	Name       string `json:"name"`
	ReadOnly   *bool  `json:"read_only,omitempty"`
	Secret     string `json:"secret,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	Version    int    `json:"version,omitempty"`
}

type connectionView struct {
	connectionTarget
	ID       string `json:"id"`
	Name     string `json:"name"`
	ReadOnly bool   `json:"read_only"`
	Version  int    `json:"version"`
}

// Missing access flags from older peers must never imply write access.
func (v *connectionView) UnmarshalJSON(raw []byte) error {
	type view connectionView
	entry := view{ReadOnly: true}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return err
	}
	*v = connectionView(entry)
	return nil
}

type connectionCommand struct {
	ID       string              `json:"id,omitempty"`
	Input    *connectionInput    `json:"input,omitempty"`
	Version  int                 `json:"version,omitempty"`
	Delivery *connectionDelivery `json:"delivery,omitempty"`
}

type connectionDelivery struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type connectionResult struct {
	Connections []connectionView `json:"connections,omitempty"`
	Connection  *connectionView  `json:"connection,omitempty"`
	Items       []string         `json:"items,omitempty"`
	Key         string           `json:"key,omitempty"`
}

const (
	connectionLimit      = 40
	connectionGrantLimit = 6
	connectionRowLimit   = 20
	connectionByteLimit  = 8192
	connectionTimeout    = 10 * time.Second
)

var (
	connectionHost        = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,251}[a-zA-Z0-9])?$`)
	connectionSchema      = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)
	connectionPin         = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
	connectionProviderKey = regexp.MustCompile(`(?i)^(sk-[a-z0-9_-]{16,}|bearer\s+|AIza[0-9A-Za-z_-]{30,})`)
	connectionDeliveryKey = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

func (in *connectionInput) normalize() bool {
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.ToLower(strings.TrimSpace(in.Host))
	in.Username = strings.TrimSpace(in.Username)
	if in.ReadOnly == nil {
		value := true
		in.ReadOnly = &value
	}
	if in.Auth == "" {
		in.Auth = "password"
	}
	if in.Port == 0 {
		in.Port = map[string]int{"ssh": 22, "postgres": 5432, "mysql": 3306, "webdav": 443}[in.Kind]
	}
	if in.Kind == "postgres" && in.Scope == "" {
		in.Scope = "public"
	}
	if in.Kind == "mysql" && in.Scope == "" {
		in.Scope = in.Database
	}
	if in.Port < 1 || in.Port > 65535 || in.Name == "" || len(in.Name) > 150 || in.Username == "" || len(in.Username) > 160 ||
		strings.ContainsAny(in.Username, ":\x00") || strings.ContainsFunc(in.Name+in.Username+in.Scope, unicode.IsControl) ||
		!connectionHost.MatchString(in.Host) && net.ParseIP(in.Host) == nil || strings.Contains(in.Host, "..") ||
		in.Version < 0 || len(in.Secret) > 32768 || len(in.Passphrase) > 512 || strings.ContainsRune(in.Secret+in.Passphrase, 0) ||
		connectionProviderKey.MatchString(strings.TrimSpace(in.Secret)) || connectionProviderKey.MatchString(strings.TrimSpace(in.Passphrase)) {
		return false
	}
	if in.Auth == "key" {
		if in.Kind != "ssh" || in.Secret != "" && (!strings.HasPrefix(in.Secret, "-----BEGIN ") || !strings.Contains(in.Secret, "PRIVATE KEY-----")) {
			return false
		}
	} else if in.Auth != "password" || in.Passphrase != "" || len(in.Secret) > 2048 {
		return false
	}
	if in.Kind != "ssh" && in.Fingerprint != "" {
		return false
	}
	switch in.Kind {
	case "ssh", "webdav":
		if in.Kind == "ssh" && !connectionPin.MatchString(in.Fingerprint) {
			return false
		}
		if len(in.Scope) > 512 || !strings.HasPrefix(in.Scope, "/") || strings.ContainsAny(in.Scope, "\\?#%") || in.Database != "" {
			return false
		}
		for _, part := range strings.Split(in.Scope, "/") {
			if part == ".." || part == "." {
				return false
			}
		}
		in.Scope = path.Clean(in.Scope)
		return in.Scope != "/" || in.Kind == "ssh" && *in.ReadOnly
	case "mysql", "postgres":
		return connectionSchema.MatchString(in.Database) && connectionSchema.MatchString(in.Scope) &&
			(in.Kind != "mysql" || in.Scope == in.Database)
	}
	return false
}

type connectionProblem string

const (
	invalidConnection     connectionProblem = "invalid"
	missingConnection     connectionProblem = "missing"
	busyConnection        connectionProblem = "busy"
	staleConnection       connectionProblem = "changed"
	readOnlyConnection    connectionProblem = "readonly"
	blockedConnection     connectionProblem = "blocked"
	unavailableConnection connectionProblem = "unavailable"
	uncertainDelivery     connectionProblem = "uncertain"
)

func (p connectionProblem) fail(w http.ResponseWriter) {
	status, message := 502, "连接失败，请检查账号、网络和服务器身份验证"
	switch p {
	case invalidConnection:
		status, message = 400, "请检查连接名称、地址、范围、认证方式及凭据"
	case missingConnection:
		status, message = 404, "连接不存在或已撤销"
	case busyConnection:
		status, message = 429, "连接正在使用或已达限制，请稍后再试"
	case staleConnection:
		status, message = 409, "连接或协作已经变更，请刷新后重新确认"
	case readOnlyConnection:
		status, message = 403, "只读连接禁止写入"
	case blockedConnection:
		status, message = 403, "目标不在允许的连接网络范围内"
	case uncertainDelivery:
		status, message = 409, "写入结果待确认，请先在目标中核对交付编号，避免重复提交"
	}
	fail(w, status, message)
}

func (s *Server) registerConnections(mux *http.ServeMux) {
	for _, route := range []string{
		"GET /api/connections", "POST /api/connections", "PUT /api/connections/{connection}",
		"DELETE /api/connections/{connection}", "POST /api/connections/{connection}/inspect",
	} {
		mux.HandleFunc(route, s.authorized(s.manageConnections))
	}
	mux.HandleFunc("PUT /api/collaborations/{id}/connections", s.authorized(s.bindConnections))
	mux.HandleFunc("POST /api/collaborations/{id}/connections/{connection}/preview", s.authorized(s.publishConnection))
	mux.HandleFunc("POST /api/collaborations/{id}/connections/{connection}/publish", s.authorized(s.publishConnection))
}

func (s *Server) manageConnections(w http.ResponseWriter, r *http.Request, session browserSession) {
	w.Header().Set("Cache-Control", "no-store")
	cmd := connectionCommand{ID: r.PathValue("connection")}
	if cmd.ID != "" && !collaborationIDPattern.MatchString(cmd.ID) {
		missingConnection.fail(w)
		return
	}
	action, status := "list", http.StatusOK
	switch {
	case r.Method == "DELETE":
		action = "delete"
	case r.Method == "POST" && cmd.ID != "":
		var in struct {
			Version int `json:"version"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Version < 1 {
			invalidConnection.fail(w)
			return
		}
		action, cmd.Version = "inspect", in.Version
	case r.Method == "POST" || r.Method == "PUT":
		var in connectionInput
		if !decode(w, r, &in) {
			return
		}
		if !in.normalize() || cmd.ID == "" && (in.Secret == "" || in.Version != 0) || cmd.ID != "" && in.Version < 1 ||
			in.Secret == "" && in.Passphrase != "" {
			invalidConnection.fail(w)
			return
		}
		cmd.Input = &in
		action = "update"
		if cmd.ID == "" {
			action, status = "create", 201
		}
	}
	res, problem := s.connectionCall(r.Context(), session, action, cmd)
	if problem != "" {
		problem.fail(w)
		return
	}
	if action == "list" {
		writeJSON(w, status, append([]connectionView{}, res.Connections...))
		return
	}
	if res.Connection != nil {
		writeJSON(w, status, res.Connection)
		return
	}
	writeJSON(w, status, res)
}

func validConnectionIDs(ids []string) bool {
	if len(ids) > connectionGrantLimit {
		return false
	}
	for i, id := range ids {
		if !collaborationIDPattern.MatchString(id) || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

func (s *Server) selectedConnections(ctx context.Context, principal browserSession, ids []string) ([]connectionView, connectionProblem) {
	if len(ids) == 0 {
		return nil, ""
	}
	if !validConnectionIDs(ids) {
		return nil, invalidConnection
	}
	res, problem := s.connectionCall(ctx, principal, "list", connectionCommand{})
	if problem != "" {
		return nil, problem
	}
	// Preserve the original indices. A revoked entry leaves a hole and can
	// never make an earlier tool request resolve to a different account.
	selected := make([]connectionView, len(ids))
	for index, id := range ids {
		i := slices.IndexFunc(res.Connections, func(item connectionView) bool { return item.ID == id })
		if i < 0 {
			problem = missingConnection
			continue
		}
		selected[index] = res.Connections[i]
	}
	return selected, problem
}

func (s *Server) bindConnections(w http.ResponseWriter, r *http.Request, session browserSession) {
	var in struct {
		Revision int      `json:"revision"`
		IDs      []string `json:"connection_ids"`
	}
	if !decode(w, r, &in) {
		return
	}
	if _, problem := s.selectedConnections(r.Context(), session, in.IDs); problem != "" {
		problem.fail(w)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group || run.Loan != nil {
		fail(w, 404, "协作不存在")
		return
	}
	if run.Revision != in.Revision || collaborationActive(run) || collaborationSchedulesBusy(run) || run.Status == "unknown" {
		staleConnection.fail(w)
		return
	}
	copy := *run
	copy.ConnectionIDs = in.IDs
	copy.ConnectionContext = copy.ConnectionContext || len(in.IDs) > 0
	if err := s.saveCollaborationLocked(&copy); err != nil {
		fail(w, 500, "无法保存协作")
		return
	}
	writeJSON(w, 200, s.collaborationViewLocked(&copy))
}

// Publish is owner-initiated. No model-generated command, path, SQL or request
// body is accepted. Resolve one exact, visible result from the approved revision.
func (s *Server) publishConnection(w http.ResponseWriter, r *http.Request, session browserSession) {
	w.Header().Set("Cache-Control", "no-store")
	preview := strings.HasSuffix(r.URL.Path, "/preview")
	var in struct {
		Revision int    `json:"revision"`
		Version  int    `json:"version"`
		TaskID   string `json:"task_id"`
		Confirm  bool   `json:"confirm"`
		Key      string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	if preview == in.Confirm || in.Version <= 0 {
		invalidConnection.fail(w)
		return
	}
	id := r.PathValue("connection")
	s.store.mu.Lock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group || run.Loan != nil || !slices.Contains(run.ConnectionIDs, id) {
		s.store.mu.Unlock()
		missingConnection.fail(w)
		return
	}
	if run.Revision != in.Revision || run.Status != "completed" || collaborationSchedulesBusy(run) {
		s.store.mu.Unlock()
		staleConnection.fail(w)
		return
	}
	message := run.Summary
	if in.TaskID != "" {
		t := collaborationTaskIndex(run.Tasks)[in.TaskID]
		if t == nil || t.Status != "completed" || t.OfficeGuest || t.OfficeFrom != "" {
			s.store.mu.Unlock()
			invalidConnection.fail(w)
			return
		}
		message = t.Result
	}
	message, _ = inlineChartRefs(message)
	// Same source and content yield the same target name, including after a
	// browser timeout. The destination must support create-only semantics.
	identity, _ := json.Marshal([]string{session.Group, id, run.ID, in.TaskID, message})
	key := hashToken(string(identity))[:32]
	s.store.mu.Unlock()
	if strings.TrimSpace(message) == "" || len(message) > connectionByteLimit || !connectionDeliveryKey.MatchString(key) {
		invalidConnection.fail(w)
		return
	}
	if preview {
		views, problem := s.selectedConnections(r.Context(), session, []string{id})
		if problem != "" {
			problem.fail(w)
			return
		}
		if views[0].Version != in.Version {
			staleConnection.fail(w)
			return
		}
		if views[0].ReadOnly {
			readOnlyConnection.fail(w)
			return
		}
		writeJSON(w, 200, connectionDelivery{Key: key, Text: message})
		return
	}
	if in.Key != key {
		staleConnection.fail(w)
		return
	}
	res, problem := s.connectionCall(r.Context(), session, "publish", connectionCommand{ID: id, Version: in.Version, Delivery: &connectionDelivery{Key: key, Text: message}})
	if problem != "" {
		problem.fail(w)
		return
	}
	writeJSON(w, 200, res)
}
