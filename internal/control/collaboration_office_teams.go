package control

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// References are advisory. Never attach an Elite Team's workflow, prompts,
// models, device choices or author information to an office message.
type officeHireSuggestion struct {
	roleReference
	Name string `json:"name"`
}

func (s *Store) officeCandidates(run *collaborationRun) []officeHireSuggestion {
	if len(run.Office.Members) > collaborationMaxTasks || len(run.Office.Messages[len(run.History)].Mentions) > 1 {
		return nil
	}
	session := browserSession{Group: run.Group, AccountID: run.AccountID, Email: run.Email}
	prefs := s.data.CatalogPreferences[run.Group]
	used := map[string]bool{}
	scope := run.Office.Messages[len(run.History)].Scope
	for _, id := range run.Office.Members {
		if !run.inOfficeScope(id, scope) {
			continue
		}
		p := run.RoleProfiles[id]
		used[p.ID] = true
		used["name/"+strings.ToLower(p.Name)] = true
	}
	topic := run.roleTopic()
	var options []officeHireSuggestion
	for _, id := range slices.Sorted(maps.Keys(s.data.RoleTemplates)) {
		t := s.data.RoleTemplates[id]
		if t.Role == "coordinator" || len(t.Versions) == 0 || used[id] || prefs["role/"+id] == "hidden" {
			continue
		}
		p, ok := t.preferredVersion(session)
		if !ok {
			p = t.Versions[len(t.Versions)-1]
		}
		p = p.localizedDefault(run.Office.Language)
		if prefs["role/"+id] != "favorite" && !p.matchesTopic(topic) {
			continue
		}
		if invalidOfficeName(p.Name) || used["name/"+strings.ToLower(p.Name)] {
			continue
		}
		options = append(options, officeHireSuggestion{p.roleReference, p.Name})
	}
	slices.SortStableFunc(options, func(a, b officeHireSuggestion) int {
		return strings.Compare(prefs["role/"+b.ID], prefs["role/"+a.ID])
	})
	return options
}

func (team *fixedTeam) officeDisplayName() string {
	name := team.BaseName
	if name == "" {
		name, _, _ = strings.Cut(team.Name, " · ")
	}
	return trimCollaborationText(name, 120)
}

func (s *Store) officeTeamGuide(run *collaborationRun) string {
	prefs := s.data.CatalogPreferences[run.Group]
	selected := s.data.SelectedTeams[run.Group]
	present := map[string]string{}
	m := run.Office.Messages[len(run.History)]
	for _, seat := range m.Members {
		if len(m.Mentions) <= 1 || slices.Contains(m.Mentions, seat) {
			present[run.officeProfile(seat).ID] = seat
		}
	}
	// Rehiring a profile creates a fresh seat ID. Keep it distinct from
	// catalog IDs, which cannot be used as dispatch targets.
	type teamStep struct {
		ID      string   `json:"id"`
		Profile string   `json:"profile"`
		Title   string   `json:"title"`
		After   []string `json:"after,omitempty"`
	}
	type reference struct {
		ID                string     `json:"id"`
		Name              string     `json:"name"`
		Roles             []string   `json:"profiles"`
		Steps             []teamStep `json:"steps,omitempty"`
		priority, matched int
	}
	var refs []reference
	topic := run.roleTopic()
	for _, team := range s.catalogTeams() {
		pref := prefs["team/"+team.ID]
		if pref == "hidden" || team.ID != selected && pref != "favorite" && !run.relevantTeam(team, topic, present) {
			continue
		}
		team = team.localizedDefault(run.Office.Language)
		ref := reference{ID: team.ID, Name: team.officeDisplayName()}
		switch {
		case team.ID == selected:
			ref.priority = 3
		case pref == "favorite":
			ref.priority = 2
		case !team.Builtin:
			ref.priority = 1
		}
		for _, member := range team.Members {
			id := member.Profile.ID
			if member.Profile.Role == "coordinator" || (present[id] == "" && prefs["role/"+id] == "hidden") {
				continue
			}
			ref.Roles = append(ref.Roles, id)
			if present[id] != "" {
				ref.matched++
			}
		}
		if len(ref.Roles) == 0 {
			continue
		}
		if team.Workflow != nil {
			for _, task := range team.Workflow.Tasks {
				id := task.ProfileID
				if id == "" {
					id = task.Role
				}
				if !slices.Contains(ref.Roles, id) {
					continue
				}
				ref.Steps = append(ref.Steps, teamStep{task.ID, id, trimCollaborationText(task.Title, 120), task.Dependencies})
			}
		}
		refs = append(refs, ref)
	}
	slices.SortStableFunc(refs, func(a, b reference) int {
		if a.priority != b.priority {
			return b.priority - a.priority
		}
		return b.matched - a.matched
	})
	var out strings.Builder
	seats, _ := json.Marshal(present)
	out.WriteString("Current profile to roster member_id: " + string(seats) + "\nElite Team references (most preferred first):\n")
	for _, ref := range refs {
		line, _ := json.Marshal(ref)
		if out.Len()+len(line) > 24*1024 {
			continue
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	out.WriteString("Recruitable profile IDs and names (not roster members):\n")
	limit := out.Len() + 12*1024
	for _, p := range s.officeCandidates(run) {
		line, _ := json.Marshal([2]string{p.ID, p.Name})
		if out.Len()+len(line) > limit {
			break
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	return out.String()
}

// A suggestion only decorates a reply. Hiring still requires the owner's
// normal explicit request and can never change the submitted roster.
func (s *Store) recordOfficePlan(run *collaborationRun, teamID string, ids []string) {
	var name string
	if teamID != "" && s.data.CatalogPreferences[run.Group]["team/"+teamID] != "hidden" {
		if team := s.fixedTeamByID(teamID); team != nil {
			name = team.localizedDefault(run.Office.Language).officeDisplayName()
		}
	}
	var candidates []officeHireSuggestion
	if len(ids) > 0 {
		candidates = s.officeCandidates(run)
	}
	var suggestions []officeHireSuggestion
	for _, id := range ids {
		i := slices.IndexFunc(candidates, func(p officeHireSuggestion) bool { return p.ID == id })
		if i < 0 {
			continue
		}
		suggestions = append(suggestions, candidates[i])
		candidates = slices.Delete(candidates, i, i+1)
		if len(suggestions) >= 3 || len(run.Office.Members)+len(suggestions) > collaborationMaxTasks {
			break
		}
	}
	if len(suggestions) == 0 && name == "" {
		return
	}
	o := *run.Office
	o.Messages = slices.Clone(o.Messages)
	msg := &o.Messages[len(run.History)]
	msg.Suggestions = suggestions
	msg.TeamReference = name
	run.Office = &o
}
