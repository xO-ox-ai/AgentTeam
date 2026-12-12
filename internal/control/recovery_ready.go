package control

import (
	"context"
	"net/http"
	"time"
)

type recoveryReadiness struct {
	Phase string `json:"phase"`
	Code  string `json:"code,omitempty"`
}

// The repair check uses the same credential as the executor and initializes the
// same shared app connection as the browser. It does not create a thread or turn.
func (s *Server) recoveryReady(w http.ResponseWriter, r *http.Request) {
	d, ok := s.executorDevice(r)
	if !ok || d.Revoked {
		fail(w, http.StatusUnauthorized, "invalid device credential")
		return
	}
	if !s.allowRecoveryReadiness(d.ID) {
		fail(w, http.StatusTooManyRequests, "recovery check rate limit exceeded")
		return
	}
	rt := s.runtime(d.ID)
	if rt.currentPeer() == nil {
		writeJSON(w, http.StatusOK, recoveryReadiness{Phase: "executor_offline", Code: "EXEC_DISCONNECTED"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	a, err := s.getApp(ctx, d)
	// Recovery may rotate the credential or remove the device during the check.
	if current, ok := s.executorDevice(r); !ok || current.Revoked {
		fail(w, http.StatusUnauthorized, "invalid device credential")
		return
	}
	if rt.currentPeer() == nil {
		writeJSON(w, http.StatusOK, recoveryReadiness{Phase: "executor_offline", Code: "EXEC_DISCONNECTED"})
		return
	}
	if err != nil || a == nil || s.deviceHealth(d.ID).AppState != "running" {
		writeJSON(w, http.StatusOK, recoveryReadiness{Phase: "app_unavailable", Code: "SHARED_RUNTIME_UNAVAILABLE"})
		return
	}
	writeJSON(w, http.StatusOK, recoveryReadiness{Phase: "ready"})
}

func (s *Server) allowRecoveryReadiness(device string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := "recovery-ready:" + device
	now := time.Now()
	if times := s.attempts[key]; len(times) != 0 && now.Sub(times[0]) < time.Second {
		return false
	}
	s.attempts[key] = []time.Time{now}
	return true
}
