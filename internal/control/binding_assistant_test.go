package control

import (
	"net/http/httptest"
	"testing"
)

func TestAssistantBindingEvents(t *testing.T) {
	s, server := testServerWithoutMaintenance(t)
	owner := browser(t, server.URL, "assistant-stage-user")
	var d struct {
		ID    string `json:"device_id"`
		Token string `json:"device_token"`
	}
	owner.call("POST", "/api/devices", map[string]string{"name": "Test PC", "assistant_cli": "qwen"}, 201, &d)
	for _, stage := range []string{"bind_cli_missing", "bind_cli_version_failed", "bind_ollama_unavailable", "bind_model_check_failed", "bind_assistant_ready"} {
		send := func(token string) int {
			req := httptest.NewRequest("POST", "/cloud/environment/"+d.ID+"/binding-stage/"+stage, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			out := httptest.NewRecorder()
			s.ServeHTTP(out, req)
			return out.Code
		}
		if send("invalid") != 401 || send(d.Token) != 204 {
			t.Fatalf("device authentication or stage rejected: %s", stage)
		}
		s.audit.mu.Lock()
		events := s.audit.data.Events
		latest := events[len(events)-1]
		s.audit.mu.Unlock()
		if latest.Kind != stage || latest.DeviceID != d.ID || latest.AssistantCLI != "qwen" {
			t.Fatalf("wrong event for %s", stage)
		}
	}
}
