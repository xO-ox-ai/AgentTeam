package control

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var skillNamePattern = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}_.:-]{0,95}$`)

type skillChoice struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type skillChoices struct {
	Skills []skillChoice `json:"skills"`
}

// Ask the selected executor about a single known project. Do not accept a
// filesystem path, additional search roots, or installation commands from the UI.
func (s *Server) skillTarget(group, device, project, thread string) (Device, string, bool) {
	d, ok := s.device(group, device)
	if !ok || d.Group != group {
		return Device{}, "", false
	}
	if thread != "" {
		t, ok := s.thread(group, device, thread)
		if !ok || t.Group != group || project != "" && t.ProjectID != project {
			return Device{}, "", false
		}
		if t.CWD != "" {
			return d, t.CWD, true
		}
		project = t.ProjectID
	}
	if project == "" {
		return d, "", true
	}
	for _, p := range d.Projects {
		if p.ID == project && p.Path != "" {
			return d, p.Path, true
		}
	}
	return Device{}, "", false
}

func skillSummary(raw json.RawMessage) (skillChoices, bool) {
	var response struct {
		Data []struct {
			Skills []struct {
				Name, Description, ShortDescription string
				Enabled                             bool
				Interface                           *struct{ ShortDescription string }
			}
		}
	}
	result := skillChoices{Skills: []skillChoice{}}
	// One cwd is requested, including when the executor chooses its default.
	if json.Unmarshal(raw, &response) != nil || response.Data == nil || len(response.Data) > 1 {
		return result, false
	}
	seen := map[string]bool{}
	for _, row := range response.Data {
		for _, entry := range row.Skills {
			if !entry.Enabled || !skillNamePattern.MatchString(entry.Name) || seen[entry.Name] {
				continue
			}
			text := entry.Description
			if entry.ShortDescription != "" {
				text = entry.ShortDescription
			}
			if entry.Interface != nil && entry.Interface.ShortDescription != "" {
				text = entry.Interface.ShortDescription
			}
			text = strings.Join(strings.Fields(text), " ")
			if runes := []rune(text); len(runes) > 160 {
				text = string(runes[:159]) + "…"
			}
			result.Skills = append(result.Skills, skillChoice{Name: entry.Name, Description: text})
			seen[entry.Name] = true
			if len(result.Skills) == 512 {
				return result, true
			}
		}
	}
	return result, true
}

func (s *Server) listSkills(w http.ResponseWriter, r *http.Request, session browserSession) {
	q := r.URL.Query()
	project, thread := q.Get("project"), q.Get("thread")
	device := r.PathValue("device")
	if len(project) > 256 || len(thread) > 128 || q.Has("cwd") || q.Has("cwds") || q.Has("extraRoots") {
		fail(w, 400, "无效的技能查询")
		return
	}
	d, cwd, ok := s.skillTarget(session.Group, device, project, thread)
	if !ok {
		fail(w, 404, "终端或项目不存在")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	a, err := s.getApp(ctx, d)
	if err != nil {
		s.executionFail(w, device, err)
		return
	}
	params := map[string]any{}
	if cwd != "" {
		params["cwds"] = []string{cwd}
	}
	raw, err := a.call(ctx, "skills/list", params)
	if err != nil {
		fail(w, 502, "当前终端暂时无法列出技能")
		return
	}
	current, currentCwd, ok := s.skillTarget(session.Group, device, project, thread)
	if !ok || current.TokenHash != d.TokenHash || currentCwd != cwd {
		fail(w, 404, "终端或项目已变更")
		return
	}
	choices, ok := skillSummary(raw)
	if !ok {
		fail(w, 502, "无法识别终端返回的技能列表")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, choices)
}
