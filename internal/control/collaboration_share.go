package control

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
)

func (s *Server) communityShare(w http.ResponseWriter, r *http.Request, session browserSession) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	id := r.PathValue("id")
	switch r.PathValue("kind") {
	case "role":
		version, err := strconv.Atoi(r.URL.Query().Get("version"))
		if t, ok := s.store.visibleRoles(session.Group)[id]; ok && err == nil {
			entry := t.catalogEntry(session, "zh-CN")
			if slices.Contains(entry.MyVersions, version) {
				for _, p := range t.Versions {
					if p.Version == version {
						writeJSON(w, 200, p)
						return
					}
				}
			}
		}
	case "team":
		if t := s.store.fixedTeamByID(id); t != nil && t.editableBy(session) {
			writeJSON(w, 200, t)
			return
		}
	}
	fail(w, 403, "仅可分享自己创建或编辑的模板版本")
}

var githubLogin = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$")

func communityLogin(login string) string {
	if githubLogin.MatchString(login) {
		return login
	}
	return ""
}
