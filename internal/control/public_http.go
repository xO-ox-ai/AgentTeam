package control

import (
	"io"
	"mime"
	"net/http"
	"strings"
)

const errorPage = "<!doctype html><html lang=\"en\"><meta charset=\"utf-8\"><title>Request failed</title><h1>Request failed</h1></html>\n"

func rejectHTTP(w http.ResponseWriter, status int) {
	lang := w.Header().Get("Content-Language")
	for key := range w.Header() {
		w.Header().Del(key)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	page := errorPage
	if lang == "zh-CN" {
		page = strings.NewReplacer("lang=\"en\"", "lang=\"zh-CN\"", "Request failed", "请求失败").Replace(page)
	}
	if lang != "" {
		w.Header().Set("Content-Language", lang)
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, page)
}

type publicResponse struct {
	http.ResponseWriter
	rejected bool
}

func (w *publicResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *publicResponse) WriteHeader(status int) {
	if status >= 400 {
		w.rejected = true
		rejectHTTP(w.ResponseWriter, status)
		return
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *publicResponse) Write(data []byte) (int, error) {
	if w.rejected {
		return len(data), nil
	}
	return w.ResponseWriter.Write(data)
}

func publicHTTP(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		_, pattern := mux.Handler(r)
		if pattern == "" || r.URL.IsAbs() || r.URL.Opaque != "" || strings.Contains(path, "\\") ||
			strings.Contains(r.URL.EscapedPath(), "%") || strings.Contains(path, "//") ||
			strings.Contains(path+"/", "/./") || strings.Contains(path+"/", "/../") {
			rejectHTTP(w, http.StatusNotFound)
			return
		}
		protocolSocket := strings.HasPrefix(path, "/relay/")
		if protocolSocket && (r.Method != http.MethodGet || r.Header.Get("Origin") != "" ||
			!strings.EqualFold(r.Header.Get("Upgrade"), "websocket")) {
			rejectHTTP(w, http.StatusBadRequest)
			return
		}
		if path == "/api/admin/stats" && (r.Method != http.MethodGet || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
			rejectHTTP(w, http.StatusForbidden)
			return
		}
		browserAPI := strings.HasPrefix(path, "/api/")
		if browserAPI && r.ContentLength != 0 && r.Method != http.MethodGet {
			kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || kind != "application/json" {
				rejectHTTP(w, http.StatusUnsupportedMediaType)
				return
			}
		}
		if protocolSocket || strings.HasPrefix(path, "/cloud/") ||
			path == "/api/admin/stats" || path == "/api/login" || !browserAPI {
			w = &publicResponse{ResponseWriter: w}
		}
		mux.ServeHTTP(w, r)
	})
}
