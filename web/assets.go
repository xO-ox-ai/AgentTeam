package web

import (
	"agentteam/internal/l10n"
	"embed"
	"encoding/json"
	"html"
	"net/http"
	"strings"
)

//go:embed brand index.html i18n.js browser.js app.js workbuddy.js workbuddy-return.js workbuddy.css clients.js launcher.js collaboration-json.js connection-library.js collaboration-catalog.js collaboration.js collaboration-office.js collaboration-review.js collaboration-desk.js collaboration-operations.js collaboration-board.js collaboration-scope.js collaboration-tags.js collaboration-uploads.js collaboration-desk.css collaboration-exchange.js collaboration-office.css collaboration-exchange.css collaboration-chat.js collaboration-pixels.js collaboration-workflow.js style.css collaboration.css *.ps1 Start-Hidden.js
var assets embed.FS

func Handler() http.Handler {
	mux := http.NewServeMux()
	registerInteractive(mux)
	for _, language := range []string{"en", "zh-CN"} {
		messages := l10n.Messages(language)
		scripts := make(map[string]string, 5)
		for key, file := range map[string]string{
			"bootstrap": "Start-Binding.ps1",
			"launcher":  "Start-Hidden.js",
			"setup":     "Bind-Codex.ps1",
			"worker":    "Reconnect-Worker.ps1",
			"desktop":   "Start-SharedDesktop.ps1",
		} {
			script, _ := assets.ReadFile(file)
			if key == "setup" || key == "worker" {
				request, _ := assets.ReadFile("Pairing-Request.ps1")
				script = []byte(strings.Replace(string(script), "# Include pairing request", string(request), 1))
			}
			scripts[key] = l10n.Render(string(script), messages, func(s string) string { return s })
		}
		bundle, _ := json.Marshal(scripts)
		mux.HandleFunc("GET /"+language+"/windows-bind.json", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(bundle)
		})
		mux.HandleFunc("GET /"+language+"/messages.json", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(messages)
		})
	}
	mux.HandleFunc("GET /windows-bind.json", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/" + l10n.Language(r) + "/windows-bind.json"
		mux.ServeHTTP(w, r)
	})
	page, _ := assets.ReadFile("index.html")
	for _, route := range []string{"/{$}", "/index.html"} {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			lang := l10n.Language(r)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Vary", "Cookie")
			_, _ = w.Write([]byte(l10n.Render(strings.ReplaceAll(string(page), "@@locale@@", lang), l10n.Messages(lang), html.EscapeString)))
		})
	}
	files := http.FileServerFS(assets)
	for _, path := range []string{"/browser.js", "/i18n.js", "/app.js", "/workbuddy.js", "/workbuddy-return.js", "/workbuddy.css", "/clients.js", "/launcher.js", "/style.css", "/collaboration-json.js", "/collaboration-catalog.js", "/connection-library.js", "/collaboration.js", "/collaboration-office.js", "/collaboration-review.js", "/collaboration-desk.js", "/collaboration-operations.js", "/collaboration-board.js", "/collaboration-scope.js", "/collaboration-tags.js", "/collaboration-uploads.js", "/collaboration-exchange.js", "/collaboration-office.css", "/collaboration-desk.css", "/collaboration-exchange.css", "/collaboration-chat.js", "/collaboration-pixels.js", "/collaboration-workflow.js", "/collaboration.css", "/brand/agentteam-mark.svg", "/brand/office-stop.gif"} {
		mux.Handle("GET "+path, files)
	}
	return mux
}
