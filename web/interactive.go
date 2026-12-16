package web

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed interactive.css interactive.js skill-picker.js chart-frame.html third_party/codex/*
var interactiveAssets embed.FS

// The application itself and all attachment responses keep their original
// restrictive policies. Only this fixed, data-free viewer can run chart scripts.
// The browser gives both viewer frames opaque origins, including on plain HTTP.
const chartFrameCSP = "default-src 'none'; sandbox allow-scripts; frame-ancestors 'self'; frame-src 'self'; " +
	"script-src 'unsafe-inline' https://persistent.oaistatic.com/plugins/visualize/; " +
	"style-src 'unsafe-inline'; img-src data: blob:; font-src data:; media-src blob: data:; " +
	"connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"

func registerInteractive(mux *http.ServeMux) {
	read := func(name string) string {
		b, err := interactiveAssets.ReadFile(name)
		if err != nil {
			panic(err)
		}
		return string(b)
	}
	frame := strings.NewReplacer(
		"@@CHART_STYLES@@", read("third_party/codex/visualize.css"),
		"@@CHART_CONTROLS@@", read("third_party/codex/controls.html"),
	).Replace(read("chart-frame.html"))
	mux.HandleFunc("GET /chart-frame.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", chartFrameCSP)
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), display-capture=(), clipboard-read=(), clipboard-write=()")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(frame))
	})
	mux.HandleFunc("GET /codex-viewer-notice.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(read("third_party/codex/NOTICE.txt")))
	})
	for _, name := range []string{"interactive.js", "interactive.css", "skill-picker.js"} {
		mux.Handle("GET /"+name, http.FileServerFS(interactiveAssets))
	}
}
