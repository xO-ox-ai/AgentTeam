package control

import (
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Support both reference forms emitted by Codex. Only an assistant's
// standalone directive is a file reference. Code samples stay as text.
const (
	chartContentPrefix = "\ue200visualize\ue202"
	chartContentSuffix = "\ue201"
	chartLegacyPrefix  = "::codex-inline-vis{"
)

var chartThreadID = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-7[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

func chartSource(line string) (string, bool) {
	if len(line) > 8192 {
		return "", false
	}
	var value string
	legacy := strings.HasPrefix(line, chartLegacyPrefix) && strings.HasSuffix(line, "}")
	switch {
	case legacy:
		attrs := strings.TrimSpace(line[len(chartLegacyPrefix) : len(line)-1])
		if !strings.HasPrefix(attrs, "file=\"") || !strings.HasSuffix(attrs, "\"") || len(attrs) <= 7 {
			return "", false
		}
		value = attrs[6 : len(attrs)-1]
	case strings.HasPrefix(line, chartContentPrefix) && strings.HasSuffix(line, chartContentSuffix):
		var ref struct {
			Path string `json:"path"`
		}
		if json.Unmarshal([]byte(line[len(chartContentPrefix):len(line)-len(chartContentSuffix)]), &ref) != nil {
			return "", false
		}
		value = ref.Path
	default:
		return "", false
	}
	value = strings.ReplaceAll(value, "\\", "/")
	if strings.HasPrefix(value, "/") && windowsVisualizationPath.MatchString(value[1:]) {
		value = value[1:]
	}
	if len(value) > 4096 || len(path.Base(value)) > 255 || strings.HasPrefix(path.Base(value), ".") ||
		!strings.EqualFold(path.Ext(value), ".html") || path.Clean(value) != value ||
		strings.ContainsAny(value, "?#%<>*\"|") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", false
	}
	if legacy && path.Base(value) == value && !strings.Contains(value, ":") {
		return value, true
	}
	if !strings.HasPrefix(value, "/") && !windowsVisualizationPath.MatchString(value) {
		return "", false
	}
	if strings.Contains(value[2:], ":") {
		return "", false
	}
	return value, visualizationPath.MatchString(value) || strings.Contains(value, "/outputs/")
}

func inlineChartRefs(text string) (string, []nativeMedia) {
	if !strings.Contains(text, chartContentPrefix) && !strings.Contains(text, chartLegacyPrefix) {
		return text, nil
	}
	var refs []nativeMedia
	lines := strings.Split(text, "\n")
	var fence string
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if fence != "" {
			if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			continue
		}
		if strings.HasPrefix(raw, "    ") || strings.HasPrefix(raw, "\t") {
			continue
		}
		if !strings.HasPrefix(line, chartContentPrefix) && !strings.HasPrefix(line, chartLegacyPrefix) {
			continue
		}
		source, ok := chartSource(line)
		if !ok {
			continue
		}
		name := path.Base(source)
		duplicate := false
		for _, ref := range refs {
			if ref.Path == source {
				duplicate = true
				break
			}
		}
		if !duplicate {
			if len(refs) >= 8 {
				continue
			}
			refs = append(refs, nativeMedia{ChatFile: ChatFile{ID: hashToken("pc-chart:" + source), Name: name, MIME: "text/html"}, Path: source, InlineChart: true})
		}
		lines[i] = name
	}
	return strings.Join(lines, "\n"), refs
}

// The legacy relative form is a single filename under the UUIDv7 thread's UTC
// creation date. Do not search other dates or threads. Absolute outputs still
// pass through the normal project-root and symlink checks in readMedia.
func chartPathForThread(source, thread, home string) string {
	if path.Base(source) != source {
		if visualizationPath.MatchString(source) && !strings.EqualFold(path.Base(path.Dir(source)), thread) {
			return ""
		}
		return source
	}
	if !chartThreadID.MatchString(thread) {
		return ""
	}
	ms, err := strconv.ParseInt(thread[:8]+thread[9:13], 16, 64)
	if err != nil || home == "" {
		return ""
	}
	root := strings.TrimRight(strings.ReplaceAll(home, "\\", "/"), "/")
	return root + "/visualizations/" + time.UnixMilli(ms).UTC().Format("2006/01/02") + "/" + thread + "/" + source
}
