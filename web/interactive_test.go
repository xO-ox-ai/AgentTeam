package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedChartViewerPolicy(t *testing.T) {
	handler := Handler()
	for _, path := range []string{"/chart-frame.html", "/interactive.js", "/interactive.css", "/skill-picker.js", "/codex-viewer-notice.txt"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Fatalf("missing embedded asset %s (%d)", path, w.Code)
		}
		if path != "/chart-frame.html" {
			continue
		}
		policy := w.Header().Get("Content-Security-Policy")
		for _, rule := range []string{"default-src 'none'", "sandbox allow-scripts;", "frame-ancestors 'self'", "connect-src 'none'", "form-action 'none'", "object-src 'none'", "base-uri 'none'"} {
			if !strings.Contains(policy, rule) {
				t.Fatalf("missing viewer policy %q", rule)
			}
		}
		if strings.Contains(policy, "allow-same-origin") || strings.Contains(policy, "unsafe-eval") || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "@@CHART_") {
			t.Fatal("viewer must be isolated and include the bundled controls")
		}
	}
}
