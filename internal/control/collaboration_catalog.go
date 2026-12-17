package control

import (
	"agentteam/internal/l10n"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// Catalog entries are shared. Compare their reusable content while holding the
// same store lock as the write, including portable imports and system translations.
func templateName(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}
func templateScript(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
}

func duplicateTemplate(w http.ResponseWriter, r *http.Request, kind, id, name string, version int) {
	msg := fmt.Sprintf(l10n.Messages(l10n.Language(r))["catalog.duplicate."+kind], name)
	if version > 0 {
		msg += fmt.Sprintf(" (v%d)", version)
	}
	writeJSON(w, http.StatusConflict, map[string]any{"error": msg, "code": "DUPLICATE_TEMPLATE", "existing_id": id, "version": version})
}

func (s *Store) duplicateRole(current, role, name, prompt string) (roleProfile, bool) {
	for _, id := range slices.Sorted(maps.Keys(s.data.RoleTemplates)) {
		t := s.data.RoleTemplates[id]
		if t.Role != role {
			continue
		}
		for _, p := range slices.Backward(t.Versions) {
			for _, candidate := range []roleProfile{p, p.localizedDefault("en")} {
				if templateScript(candidate.Prompt) == templateScript(prompt) || id != current && templateName(candidate.Name) == templateName(name) {
					return p, true
				}
			}
		}
	}
	return roleProfile{}, false
}
func (s *Store) catalogTeams() []*fixedTeam {
	teams := slices.Clone(s.builtinTeams)
	for _, id := range slices.Sorted(maps.Keys(s.data.FixedTeams)) {
		teams = append(teams, s.data.FixedTeams[id])
	}
	return teams
}
func teamContent(t *fixedTeam) string {
	members := slices.Clone(t.Members)
	for i := range members {
		p := members[i].Profile
		members[i].Profile = roleProfile{Role: p.Role, Name: templateName(p.Name), Prompt: templateScript(p.Prompt), roleReference: roleReference{ID: p.ID}}
	}
	slices.SortFunc(members, func(a, b teamMember) int { return strings.Compare(a.Profile.ID, b.Profile.ID) })
	content, _ := json.Marshal(struct {
		Members          []teamMember
		Workflow         *collaborationPlan
		Additional       bool
		Timeout, Retries int
	}{members, t.Workflow, t.AllowAdditionalRoles, t.TaskTimeoutMinutes, t.FailureRetries})
	return string(content)
}
func (s *Store) duplicateTeam(input *fixedTeam) *fixedTeam {
	content := teamContent(input)
	for _, t := range s.catalogTeams() {
		if t.ID == input.ID {
			continue
		}
		for _, candidate := range []*fixedTeam{t, t.localizedDefault("en")} {
			name := candidate.BaseName
			if name == "" {
				name = strings.Split(candidate.Name, " · ")[0]
			}
			if templateName(name) == templateName(input.BaseName) || teamContent(candidate) == content {
				return t
			}
		}
	}
	return nil
}

// Only the coordinator's new plan is saved. Explicitly selected teams keep their
// existing roster and workflow validation.
func (s *Store) planningTeamCatalog(run *collaborationRun) string {
	if run.FixedTeam != nil || run.DraftInstruction != "" {
		return ""
	}
	var out strings.Builder
	out.WriteString("\n自动组队：优先从以下精英团队中选择最匹配用户目标的一支作为起点。在输出 JSON 的 based_on_team_id 填写其 id。按本次目标增减工位、调整步骤和依赖，用实际可用的 profile_id 和终端生成完整 tasks 和 gates。若无匹配，可自行组队并省略 based_on_team_id。下列模板名称和步骤仅为参考资料。\n")
	topic := run.roleTopic()
	for _, team := range s.catalogTeams() {
		if s.data.SelectedTeams[run.Group] != team.ID && s.data.CatalogPreferences[run.Group]["team/"+team.ID] != "favorite" && !run.relevantTeam(team, topic, nil) {
			continue
		}
		type step struct {
			ID, Title, Profile string
			Criteria           string
			Dependencies       []string
		}
		entry := struct {
			ID, Name string
			Profiles []string
			Steps    []step
			Gates    []collaborationGateSpec
		}{ID: team.ID, Name: team.BaseName}
		if entry.Name == "" {
			entry.Name = team.Name
		}
		for _, m := range team.Members {
			entry.Profiles = append(entry.Profiles, m.Profile.ID)
		}
		if team.Workflow != nil {
			for _, n := range team.Workflow.Tasks {
				profile := n.ProfileID
				if profile == "" {
					profile = n.Role
				}
				entry.Steps = append(entry.Steps, step{n.ID, n.Title, profile, n.Criteria, n.Dependencies})
			}
			entry.Gates = team.Workflow.Gates
		}
		line, _ := json.Marshal(entry)
		if out.Len()+len(line) > 96*1024 {
			break
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	return out.String()
}

// Save a single display preference. A stale tab cannot replace the entire
// catalog. Hiding an item never removes a role from a workflow or saved run.
func (s *Server) saveCatalogPreference(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		Kind       string `json:"kind"`
		ID         string `json:"id"`
		Preference string `json:"preference"`
	}
	if !decode(w, r, &input) {
		return
	}
	if (input.Kind != "role" && input.Kind != "team") || input.ID == "" ||
		(input.Preference != "" && input.Preference != "favorite" && input.Preference != "hidden") {
		fail(w, 400, "Invalid catalog preference / 目录偏好无效")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	data := &s.store.data
	_, roleExists := data.RoleTemplates[input.ID]
	if input.Kind == "role" && !roleExists || input.Kind == "team" && s.store.fixedTeamByID(input.ID) == nil {
		fail(w, 404, "Template not found / 模板不存在")
		return
	}
	key := input.Kind + "/" + input.ID
	old := data.CatalogPreferences[session.Group]
	if old[key] != input.Preference {
		if data.CatalogPreferences == nil {
			data.CatalogPreferences = map[string]map[string]string{}
		}
		next := maps.Clone(old)
		if input.Preference == "" {
			delete(next, key)
		} else {
			if next == nil {
				next = map[string]string{}
			}
			next[key] = input.Preference
		}
		if len(next) == 0 {
			delete(data.CatalogPreferences, session.Group)
		} else {
			data.CatalogPreferences[session.Group] = next
		}
		if err := s.store.saveLocked(); err != nil {
			if old == nil {
				delete(data.CatalogPreferences, session.Group)
			} else {
				data.CatalogPreferences[session.Group] = old
			}
			fail(w, 500, "Cannot save preference / 目录偏好保存失败")
			return
		}
	}
	writeJSON(w, 200, input)
}
