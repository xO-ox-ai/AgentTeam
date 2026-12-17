package control

import (
	"encoding/json"
	"net/url"
	"strings"
)

const Version = "0.2.17"

func (s *Server) groupAllowed(owner, target string) bool { return owner == target }
func (s *Server) sessionData(session browserSession) map[string]any {
	out := map[string]any{"csrf_token": session.CSRF, "username": session.Email, "email": session.Email, "auth_mode": "local", "version": Version, "is_admin": false, "auto_login": session.Remember, "expires_at": session.Expires}
	s.store.mu.Lock()
	historyRange := s.store.data.HistoryRanges[session.Group]
	s.store.mu.Unlock()
	if historyRange == "" {
		historyRange = "30"
	}
	out["history_range"] = historyRange
	return out
}
func (s *Server) environmentInfo(id string) []byte {
	rt := s.runtime(id)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if len(rt.info) == 0 {
		return []byte("null")
	}
	return append([]byte{}, rt.info...)
}

type executorEnvironmentInfo struct {
	CWD string `json:"cwd"`
	OS  string `json:"platformOs"`
}

func (s *Server) autoDeviceInfo(id string, raw json.RawMessage) {
	var info executorEnvironmentInfo
	if json.Unmarshal(raw, &info) != nil {
		return
	}
	u, err := url.Parse(info.CWD)
	path := ""
	if err == nil && u.Scheme == "file" && u.Host == "" {
		path = u.Path
		if len(path) > 3 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	d := s.store.data.Devices[id]
	if d == nil {
		return
	}
	if d.CodexPath == "codex" && path != "" && d.CodexAuto {
		exe := "codex"
		if info.OS == "windows" {
			exe = "codex.exe"
		}
		d.CodexPath = strings.TrimRight(path, "/\\") + "/" + exe
		s.store.dirty = true
	}
	if len(d.Projects) == 0 && path != "" {
		d.Projects = []Project{{ID: uuid(), Name: "启动目录", Path: path}}
		s.store.dirty = true
	}
	if !d.NameCustom && strings.HasPrefix(d.Name, "Codex PC · ") && info.OS != "" {
		d.Name = info.OS + " PC · " + id[:6]
		s.store.dirty = true
	}
}
