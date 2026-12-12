package control

import (
	"net/http"
	"strings"
	"time"
)

func sessionLifetime(remember bool) time.Duration {
	if remember {
		return 30 * 24 * time.Hour
	}
	return 12 * time.Hour
}

func (s *Server) restoreBrowserSessions() {
	for hash, session := range s.store.data.Sessions {
		expected := s.store.Group("account:" + session.AccountID)
		if s.store.data.Accounts[session.Email].ID != session.AccountID || session.AccountID == "" || !session.Remember || time.Now().After(session.Expires) || len(hash) != 64 || session.CSRF == "" || expected == "" || expected != session.Group {
			delete(s.store.data.Sessions, hash)
			s.store.dirty = true
			continue
		}
		s.sessions[hash] = session
	}
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, session browserSession) {
	token := randomToken()
	hash := hashToken(token)
	oldHash := ""
	if cookie, err := r.Cookie("agentteam_session"); err == nil {
		oldHash = hashToken(cookie.Value)
	}
	s.store.mu.Lock()
	old, oldExists := s.store.data.Sessions[oldHash]
	delete(s.store.data.Sessions, oldHash)
	if session.Remember {
		s.store.data.Sessions[hash] = session
	}
	if session.Remember || oldExists {
		s.store.dirty = true
		if err := s.store.saveLocked(); err != nil {
			delete(s.store.data.Sessions, hash)
			if oldExists {
				s.store.data.Sessions[oldHash] = old
			}
			s.store.dirty = true
			s.store.mu.Unlock()
			fail(w, 500, "无法保存自动登录状态，请重试")
			return
		}
	}
	s.store.mu.Unlock()
	s.mu.Lock()
	delete(s.sessions, oldHash)
	s.sessions[hash] = session
	s.mu.Unlock()
	cookie := &http.Cookie{Name: "agentteam_session", Value: token, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(s.cfg.PublicURL, "https:"), SameSite: http.SameSiteStrictMode}
	if session.Remember {
		cookie.MaxAge = int(time.Until(session.Expires).Seconds())
		cookie.Expires = session.Expires
	}
	s.audit.loginEvent(session, "login")
	http.SetCookie(w, cookie)
	writeJSON(w, 200, s.sessionData(session))
}

func (s *Server) revokeBrowserSession(hash string) error {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	old, exists := s.store.data.Sessions[hash]
	if !exists {
		return nil
	}
	delete(s.store.data.Sessions, hash)
	s.store.dirty = true
	if err := s.store.saveLocked(); err != nil {
		s.store.data.Sessions[hash] = old
		s.store.dirty = true
		return err
	}
	return nil
}

// A proxy's shared RemoteAddr must not impose the per-account threshold on everybody.
// No forwarded IP header is trusted. Account and broader peer limits are independent.
func (s *Server) allowLogin(peer, email string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	keys := []string{"peer:" + peer, "account:" + hashToken(email)}
	limits := []int{100, 10}
	for i, key := range keys {
		times := s.attempts[key]
		recent := times[:0]
		for _, at := range times {
			if now.Sub(at) < time.Minute {
				recent = append(recent, at)
			}
		}
		if len(recent) > 0 {
			s.attempts[key] = recent
		} else {
			delete(s.attempts, key)
		}
		if len(recent) >= limits[i] {
			return false
		}
	}
	if len(s.attempts) >= 10000 {
		for key, times := range s.attempts {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= time.Minute {
				delete(s.attempts, key)
			}
		}
		if len(s.attempts) >= 10000 {
			return false
		}
	}
	for _, key := range keys {
		s.attempts[key] = append(s.attempts[key], now)
	}
	return true
}
