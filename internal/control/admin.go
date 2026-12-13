package control

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"strings"
	"sync"
	"time"
)

// Only verified identity metadata and counters are stored here. Never bodies, credentials,
// request URLs, headers, commands, IPs or user agents. Daily totals: 90 days; events: 30 days/1000.
type usageAccount struct {
	LastBindingStage string    `json:"last_binding_stage,omitempty"`
	LastBindingAt    time.Time `json:"last_binding_at,omitempty"`
	Group            string    `json:"group"`
	Email            string    `json:"email"`
	Logins           int64     `json:"logins"`
	Failures         int64     `json:"login_failures"`
	Requests         int64     `json:"api_requests"`
	Errors           int64     `json:"api_errors"`
	Bytes            int64     `json:"response_bytes"`
	LastLogin        time.Time `json:"last_login"`
	LastLogout       time.Time `json:"last_logout"`
	LastSeen         time.Time `json:"last_seen"`
}
type usageDay struct {
	Date         string `json:"date"`
	Logins       int64  `json:"logins"`
	Failures     int64  `json:"login_failures"`
	Requests     int64  `json:"api_requests"`
	Errors       int64  `json:"api_errors"`
	Bytes        int64  `json:"response_bytes"`
	Milliseconds int64  `json:"duration_ms"`
	Syncs        int64  `json:"syncs"`
}
type usageEvent struct {
	AssistantCLI string    `json:"assistant_cli,omitempty"`
	DeviceID     string    `json:"device_id,omitempty"`
	Email        string    `json:"email"`
	Kind         string    `json:"kind"`
	At           time.Time `json:"at"`
}
type usageDisk struct {
	Version  int                      `json:"version"`
	Since    time.Time                `json:"since"`
	Accounts map[string]*usageAccount `json:"accounts"`
	Days     map[string]*usageDay     `json:"days"`
	Events   []usageEvent             `json:"events"`
}
type usageStore struct {
	mu      sync.Mutex
	data    usageDisk
	path    string
	dirty   bool
	flushed time.Time
}

func openUsage(root string) (*usageStore, error) {
	u := &usageStore{path: filepath.Join(root, "usage.json"), data: usageDisk{Version: 1, Since: time.Now().UTC(), Accounts: map[string]*usageAccount{}, Days: map[string]*usageDay{}, Events: []usageEvent{}}}
	raw, err := os.ReadFile(u.path)
	if err == nil {
		if err = json.Unmarshal(raw, &u.data); err != nil {
			return nil, errors.New("invalid usage statistics file")
		}
		if u.data.Version != 1 || u.data.Accounts == nil || u.data.Days == nil {
			return nil, errors.New("unsupported usage statistics file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	u.prune(time.Now())
	return u, nil
}
func (u *usageStore) prune(now time.Time) {
	for day := range u.data.Days {
		if day < now.UTC().AddDate(0, 0, -89).Format("2006-01-02") {
			delete(u.data.Days, day)
			u.dirty = true
		}
	}
	events := u.data.Events
	keep := events[:0]
	for _, e := range events {
		if e.At.After(now.AddDate(0, 0, -30)) {
			keep = append(keep, e)
		}
	}
	if len(keep) > 1000 {
		keep = keep[len(keep)-1000:]
	}
	if len(keep) != len(events) {
		u.dirty = true
	}
	u.data.Events = keep
}
func (u *usageStore) day(now time.Time) *usageDay {
	key := now.UTC().Format("2006-01-02")
	d := u.data.Days[key]
	if d == nil {
		d = &usageDay{Date: key}
		u.data.Days[key] = d
	}
	return d
}
func (u *usageStore) account(s browserSession) *usageAccount {
	a := u.data.Accounts[s.Group]
	if a == nil {
		a = &usageAccount{Group: s.Group, Email: s.Email}
		u.data.Accounts[s.Group] = a
	}
	return a
}
func (u *usageStore) loginEvent(s browserSession, kind string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now().UTC()
	a := u.account(s)
	if kind == "login" {
		a.Logins++
		a.Email = s.Email
		a.LastLogin = now
		u.day(now).Logins++
	} else {
		a.LastLogout = now
	}
	a.LastSeen = now
	u.data.Events = append(u.data.Events, usageEvent{Email: a.Email, Kind: kind, At: now})
	u.dirty = true
	u.prune(now)
}
func (u *usageStore) bindingEvent(group, device, stage string) {
	u.bindingEventForAssistant(group, device, stage, "")
}

func (u *usageStore) bindingEventForAssistant(group, device, stage, assistant string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now().UTC()
	a := u.account(browserSession{Group: group})
	a.LastBindingStage, a.LastBindingAt = stage, now
	u.data.Events = append(u.data.Events, usageEvent{Email: a.Email, Kind: stage, At: now, DeviceID: device, AssistantCLI: assistant})
	u.dirty = true
	u.prune(now)
}

func (s *Server) browserBindingStage(w http.ResponseWriter, r *http.Request, session browserSession) {
	stage := r.PathValue("stage")
	switch stage {
	case "bind_opened", "bind_copy_windows", "bind_copy_shell", "bind_copy_failed", "bind_create_failed":
		s.audit.bindingEvent(session.Group, "", stage)
		w.WriteHeader(http.StatusNoContent)
	default:
		fail(w, 400, "未知绑定阶段")
	}
}

func (s *Server) localBindingStage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.executorDevice(r)
	if !ok || d.Revoked {
		fail(w, 401, "invalid device credential")
		return
	}
	stage := r.PathValue("stage")
	switch stage {
	case "bind_cli_missing", "bind_cli_version_failed", "bind_ollama_unavailable", "bind_model_check_failed", "bind_assistant_ready",
		"bind_windows_started", "bind_shell_started", "bind_bundle_failed", "bind_setup_started", "bind_setup_failed", "bind_codex_found", "bind_shell_failed":
		s.audit.bindingEventForAssistant(d.Group, d.ID, stage, d.AssistantCLI)
		w.WriteHeader(http.StatusNoContent)
	default:
		fail(w, 400, "未知绑定阶段")
	}
}

func (u *usageStore) loginFailure(email string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now().UTC()
	u.day(now).Failures++
	// Failed submitted identities are not trusted account registrations.
	for _, a := range u.data.Accounts {
		if strings.EqualFold(a.Email, email) {
			a.Failures++
			u.data.Events = append(u.data.Events, usageEvent{Email: a.Email, Kind: "login_failed", At: now})
			break
		}
	}
	u.dirty = true
	u.prune(now)
}
func (u *usageStore) request(s browserSession, path string, status int, bytes int64, duration time.Duration) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now().UTC()
	a := u.account(s)
	d := u.day(now)
	a.Requests++
	d.Requests++
	a.Bytes += bytes
	d.Bytes += bytes
	a.LastSeen = now
	d.Milliseconds += duration.Milliseconds()
	if status >= 400 {
		a.Errors++
		d.Errors++
	}
	if strings.HasSuffix(path, "/sync") && status < 300 {
		d.Syncs++
	}
	u.dirty = true
}
func (u *usageStore) flush(force bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.prune(time.Now())
	if !u.dirty || !force && time.Since(u.flushed) < 15*time.Second {
		return nil
	}
	raw, err := json.Marshal(u.data)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(u.path+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(u.path+".tmp", u.path); err != nil {
		return err
	}
	u.dirty = false
	u.flushed = time.Now()
	return nil
}

type usageResponse struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *usageResponse) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }
func (w *usageResponse) Write(p []byte) (int, error) {
	n, e := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, e
}
func (w *usageResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
