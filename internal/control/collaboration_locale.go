package control

import (
	"slices"
	"strings"

	"agentteam/internal/l10n"
)

// System versions have no creation timestamp. Imported and user-edited profiles
// keep their original text, even when they reuse a built-in role ID.
func (p roleProfile) localizedDefault(lang string) roleProfile {
	if lang != "en" || p.Version != 1 || !p.CreatedAt.IsZero() || p.Author != "系统" {
		return p
	}
	messages := l10n.Messages(lang)
	if name := messages["role."+p.ID]; name != "" {
		p.Name = name
		p.Prompt = messages["brief."+p.ID]
	}
	return p
}

func (t *fixedTeam) localizedDefault(lang string) *fixedTeam {
	if t == nil || !t.Builtin {
		return t
	}
	messages := l10n.Messages(lang)
	key := "preset." + strings.TrimPrefix(t.ID, "builtin-")
	name := messages[key]
	if name == "" {
		return t
	}
	view := *t
	view.Name, view.BaseName = name, name
	view.Members = slices.Clone(t.Members)
	for i := range view.Members {
		view.Members[i].Profile = view.Members[i].Profile.localizedDefault(lang)
	}
	if t.Workflow != nil {
		graph := *t.Workflow
		graph.Tasks = slices.Clone(graph.Tasks)
		for i := range graph.Tasks {
			if title := messages[key+"."+graph.Tasks[i].ID]; title != "" {
				graph.Tasks[i].Title = title
			}
			if criteria := messages[key+".criteria."+graph.Tasks[i].ID]; criteria != "" {
				graph.Tasks[i].Criteria = criteria
			}
		}
		graph.Gates = slices.Clone(graph.Gates)
		for i := range graph.Gates {
			if title := messages[key+".gate."+graph.Gates[i].ID]; title != "" {
				graph.Gates[i].Title = title
			}
		}
		view.Workflow = &graph
	}
	return &view
}
