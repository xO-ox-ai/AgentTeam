package l10n

import (
	"embed"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

//go:embed *.json
var resources embed.FS
var catalogs = load()
var marker = regexp.MustCompile("@@[a-zA-Z0-9_.-]+@@")

func load() map[string]map[string]string {
	result := map[string]map[string]string{}
	for _, lang := range []string{"en", "zh-CN"} {
		raw, err := resources.ReadFile(lang + ".json")
		if err != nil {
			panic(err)
		}
		var entries map[string]string
		if err = json.Unmarshal(raw, &entries); err != nil {
			panic(err)
		}
		result[lang] = entries
	}
	return result
}
func Messages(lang string) map[string]string { return catalogs[lang] }
func Language(r *http.Request) string {
	if cookie, err := r.Cookie("ui_language"); err == nil && cookie.Value == "zh-CN" {
		return "zh-CN"
	}
	return "en"
}
func Render(source string, entries map[string]string, escape func(string) string) string {
	return marker.ReplaceAllStringFunc(source, func(match string) string { return escape(entries[match[2:len(match)-2]]) })
}

// Error strings from clients may contain user content. Only known service errors are localized.
var errorKeys = func() map[string]string {
	keys := map[string]string{}
	for key, source := range catalogs["zh-CN"] {
		if strings.HasPrefix(key, "error.") {
			keys[source] = key
		}
	}
	return keys
}()

func ErrorMessage(language, message string) string {
	if key, ok := errorKeys[message]; ok && language == "en" {
		return catalogs["en"][key]
	}
	return message
}
