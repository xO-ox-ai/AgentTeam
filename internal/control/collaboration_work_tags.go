package control

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	workTagError    = "每台终端最多 48 个不重复的标签，每个标签限 32 字"
	workTagMismatch = "终端不再满足所选标签，请重新选择工作范围"
)

// Built-in keys are stable across languages. Custom labels are owner data.
// Tags describe a machine; they never grant access or change its permissions.
func normalizeWorkTags(tags []string) bool {
	if len(tags) > 48 {
		return false
	}
	for i, raw := range tags {
		name := strings.TrimSpace(raw)
		if name == "" || utf8.RuneCountInString(name) > 32 || strings.IndexFunc(name, unicode.IsControl) >= 0 || slices.ContainsFunc(tags[:i], func(prev string) bool { return strings.EqualFold(prev, name) }) {
			return false
		}
		tags[i] = name
	}
	return true
}

func (s *Server) matchesWorkTagsLocked(group string, scope *officeScope, required []string) bool {
	if len(required) == 0 {
		return true
	}
	if scope == nil {
		return false
	}
	for _, entry := range s.store.data.CollaborationPools[group] {
		if entry.DeviceID != scope.DeviceID {
			continue
		}
		for _, name := range required {
			if !slices.ContainsFunc(entry.Tags, func(tag string) bool { return strings.EqualFold(tag, name) }) {
				return false
			}
		}
		return true
	}
	return false
}

func (s *Server) validateOfficeJobLocked(run *collaborationRun, job collaborationJob) string {
	if !run.matchesOfficeJob(job) {
		return officeScopeChanged
	}
	if run.Office != nil && run.Loan == nil {
		m := run.Office.Messages[len(run.History)]
		if !s.matchesWorkTagsLocked(run.Group, m.Scope, m.ScopeTags) {
			return workTagMismatch
		}
	}
	return ""
}
