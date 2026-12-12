package observability

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

type responseCapture struct {
	http.ResponseWriter
	status, bytes int
}

func (w *responseCapture) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseCapture) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	if code >= 200 || code == http.StatusSwitchingProtocols {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *responseCapture) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}
func (w *responseCapture) Flush() { _ = w.FlushError() }
func (w *responseCapture) FlushError() error {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *responseCapture) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

func short(s string, n int) string {
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "�")
	}
	return s
}

// Log only an explicit allowlist. Never log RequestURI, query strings, headers,
// request/response bodies or WebSocket messages: these carry login credentials.
func Access(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var random [16]byte
		_, _ = rand.Read(random[:])
		requestID := hex.EncodeToString(random[:])
		w.Header().Set("X-Request-ID", requestID)
		remote, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			remote = r.RemoteAddr
		}
		fields := []any{"request_id", requestID, "method", short(r.Method, 32), "path", short(r.URL.EscapedPath(), 2048), "remote_ip", short(remote, 128), "started_at", start.UTC().Format(time.RFC3339Nano)}
		// Proxy-reported fields are diagnostic metadata, not trusted identity.
		if ip := net.ParseIP(r.Header.Get("CF-Connecting-IP")); ip != nil {
			fields = append(fields, "cf_client_ip", ip.String())
		}
		if value := r.Header.Get("CF-Ray"); value != "" {
			fields = append(fields, "cf_ray", short(value, 128))
		}
		if value := r.Header.Get("X-Forwarded-For"); value != "" {
			fields = append(fields, "forwarded_for", short(value, 512))
		}
		if value := r.UserAgent(); value != "" {
			fields = append(fields, "user_agent", short(value, 512))
		}
		logger.Info("request_started", fields...)
		capture := &responseCapture{ResponseWriter: w}
		finished := false
		defer func() {
			status := capture.status
			if status == 0 {
				status = http.StatusOK
				if !finished {
					status = http.StatusInternalServerError
				}
			}
			logger.Info("request_finished", append(fields, "status", status, "response_bytes", capture.bytes, "duration_ms", float64(time.Since(start).Microseconds())/1000, "aborted", !finished)...)
		}()
		next.ServeHTTP(capture, r)
		finished = true
	})
}
