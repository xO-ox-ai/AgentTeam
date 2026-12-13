package control

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

type signature struct {
	Account  string    `json:"account"`
	Accepted bool      `json:"accepted"`
	At       time.Time `json:"at"`
	Note     string    `json:"note,omitempty"`
}
type signingFile struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}
type taskSignoff struct {
	Version    string               `json:"version"`
	Recipients []string             `json:"recipients"`
	Material   string               `json:"material"`
	Files      []signingFile        `json:"files,omitempty"`
	Votes      map[string]signature `json:"votes,omitempty"`
}

func signingUser(session browserSession) string {
	return strings.ToLower(strings.TrimSpace(session.Email))
}
func (s *Server) signInbox(w http.ResponseWriter, r *http.Request, session browserSession) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	var items []map[string]any
	who := signingUser(session)
	for _, run := range s.store.data.Collaborations {
		if run.Status != "running" {
			continue
		}
		for _, t := range run.Tasks {
			sign := t.Signoff
			if t.Status != "awaiting_signature" || sign == nil || !slices.Contains(sign.Recipients, who) {
				continue
			}
			if _, done := sign.Votes[who]; done {
				continue
			}
			items = append(items, map[string]any{"run": run.ID, "task": t.ID, "title": t.Title, "owner": run.Email, "version": sign.Version, "material": sign.Material, "files": sign.Files, "mode": t.SignMode})
		}
	}
	writeJSON(w, 200, items)
}
func (s *Server) signStep(w http.ResponseWriter, r *http.Request, session browserSession) {
	var in struct {
		Task, Version, Material, Note string
		Recipients                    []string
		Keys                          []string
		Accepted                      *bool
		Revision                      int
	}
	if !decode(w, r, &in) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Status != "running" {
		fail(w, 404, "Sign-off unavailable / 会签不存在")
		return
	}
	copy := *run
	copy.Tasks = slices.Clone(run.Tasks)
	t := collaborationTaskIndex(copy.Tasks)[in.Task]
	if t == nil || t.Status != "awaiting_signature" {
		fail(w, 404, "Sign-off unavailable / 会签不存在")
		return
	}
	who := signingUser(session)
	if in.Accepted == nil {
		if run.Group != session.Group {
			fail(w, 404, "Sign-off unavailable / 会签不存在")
			return
		}
		if run.Revision != in.Revision {
			fail(w, 409, "Refresh the current version / 请刷新当前版本")
			return
		}
		if len(in.Recipients) < 1 || len(in.Recipients) > 16 || len(in.Keys) > 8 || len(in.Material) > 12000 || strings.TrimSpace(in.Material) == "" {
			fail(w, 400, "Invalid sign-off material / 会签材料无效")
			return
		}
		sign := &taskSignoff{Version: uuid(), Material: in.Material}
		for _, raw := range in.Recipients {
			name := strings.ToLower(strings.TrimSpace(raw))
			if name == "" || len(name) > 254 || strings.ContainsAny(name, " \t\r\n") || slices.Contains(sign.Recipients, name) {
				fail(w, 400, "Invalid or repeated account / 账号无效或重复")
				return
			}
			sign.Recipients = append(sign.Recipients, name)
		}
		for _, key := range in.Keys {
			if !validImageID(key) {
				fail(w, 400, "Invalid file / 归档文件无效")
				return
			}
			ix := slices.IndexFunc(t.ArtifactFiles, func(f ChatFile) bool { return f.Archive == run.ID+"/artifacts/"+key })
			if ix < 0 {
				fail(w, 400, "File is outside this delivery / 文件不属于本次交付")
				return
			}
			sign.Files = append(sign.Files, signingFile{t.ArtifactFiles[ix].Name, key})
		}
		t.Signoff = sign
	} else {
		prev := t.Signoff
		if prev == nil || !slices.Contains(prev.Recipients, who) {
			fail(w, 404, "Sign-off unavailable / 会签不存在")
			return
		}
		if prev.Version != in.Version || len(in.Note) > 2400 {
			fail(w, 409, "Review the current version / 请重新核对当前版本")
			return
		}
		if _, done := prev.Votes[who]; done {
			fail(w, 409, "Already signed / 已签署")
			return
		}
		sign := *prev
		sign.Votes = maps.Clone(prev.Votes)
		if sign.Votes == nil {
			sign.Votes = map[string]signature{}
		}
		sign.Votes[who] = signature{Account: who, Accepted: *in.Accepted, At: time.Now().UTC(), Note: in.Note}
		t.Signoff = &sign
		if !*in.Accepted {
			t.Status, t.Error = "failed", "Sign-off declined / 会签退回："+in.Note
		} else if t.SignMode == "any" || len(sign.Votes) == len(sign.Recipients) {
			t.Status = "completed"
		}
	}
	if err := s.saveCollaborationLocked(&copy); err != nil {
		fail(w, 500, "Could not save sign-off / 会签保存失败")
		return
	}
	s.wakeCollaborationScheduler()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) signDownload(w http.ResponseWriter, r *http.Request, session browserSession) {
	id, key := r.PathValue("id"), r.PathValue("key")
	if !validImageID(key) {
		fail(w, 404, "File unavailable / 文件不存在")
		return
	}
	s.store.mu.Lock()
	run := s.store.data.Collaborations[id]
	name, group := "", ""
	if run != nil && run.Status == "running" {
		for _, t := range run.Tasks {
			sign := t.Signoff
			if t.Status != "awaiting_signature" || sign == nil || sign.Version != r.PathValue("version") || !slices.Contains(sign.Recipients, signingUser(session)) {
				continue
			}
			for _, f := range sign.Files {
				if f.Key == key {
					name, group = f.Name, run.Group
				}
			}
		}
	}
	s.store.mu.Unlock()
	if name == "" {
		fail(w, 404, "File unavailable / 文件不存在")
		return
	}
	s.serveCollaborationArchive(w, r, group, id, key, name)
}
