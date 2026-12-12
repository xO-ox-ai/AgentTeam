package control

import (
	"mime"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// Preserve the terminal's spelling in the ID so a relative link can be resolved
// against the producing thread's cwd when the file is actually opened.
var outputMention = regexp.MustCompile("(?m)(?:`([^`\\r\\n]+)`|(?:^|[[:space:]：:（(])((?:[A-Za-z]:[/\\\\]|/|\\./)[^\\r\\n<>|`]*?\\.[[:alnum:]]{1,16})(?:$|[[:space:]，。；;）)]))")

var relativeOutputMention = regexp.MustCompile(`(?:^|[[:space:]：:（(])([\pL\pN_+-][\pL\pN_./\\+-]*\.[[:alnum:]]{1,16})(?:$|[[:space:]，。；;）)])`)

func reportedPathRef(value string) (nativeMedia, bool) {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	if strings.HasPrefix(value, "/") && windowsVisualizationPath.MatchString(value[1:]) {
		value = value[1:]
	}
	value = strings.TrimPrefix(value, "./")
	if value == "" || len(value) > 4096 || strings.HasPrefix(value, "//") || path.Clean(value) != value || strings.ContainsAny(value, "\x00\r\n?#%*\"<>|") {
		return nativeMedia{}, false
	}
	rest := value
	if windowsVisualizationPath.MatchString(rest) {
		rest = rest[2:]
	}
	if strings.Contains(rest, ":") {
		return nativeMedia{}, false
	}
	for _, part := range strings.Split(rest, "/") {
		if strings.HasPrefix(part, ".") {
			return nativeMedia{}, false
		}
	}
	name := path.Base(value)
	if ext := path.Ext(name); len(ext) < 2 || len(ext) > 17 || strings.ContainsAny(ext, " /") {
		return nativeMedia{}, false
	}
	return nativeMedia{ChatFile: ChatFile{ID: hashToken("reported-output:" + value), Name: name, MIME: mime.TypeByExtension(strings.ToLower(path.Ext(name)))}, Path: value}, true
}

func reportedOutputRefs(text string) []nativeMedia {
	var files []nativeMedia
	seen := map[string]bool{}
	add := func(value string) {
		ref, ok := reportedPathRef(value)
		if ok && !seen[ref.Path] && len(files) < 8 {
			seen[ref.Path] = true
			files = append(files, ref)
		}
	}
	remaining := visualizationLink.ReplaceAllStringFunc(text, func(link string) string {
		m := visualizationLink.FindStringSubmatch(link)
		target := m[2]
		if target == "" {
			target = m[3]
		}
		if decoded, err := url.PathUnescape(target); err == nil {
			add(decoded)
		}
		return " "
	})
	for _, m := range outputMention.FindAllStringSubmatch(remaining, 32) {
		if m[1] != "" {
			add(m[1])
		} else {
			add(m[2])
		}
	}
	for _, m := range relativeOutputMention.FindAllStringSubmatch(remaining, 32) {
		add(m[1])
	}
	return files
}

// A normal reply may mix local deliverables, web links and prose. Keep the
// displayed labels and authorize the same references again when downloading.
func messageOutputRefs(text, cwd string) (string, []nativeMedia) {
	if !strings.Contains(text, ".") {
		return text, nil
	}
	var refs []nativeMedia
	seen := map[string]bool{}
	add := func(value string) bool {
		ref, ok := reportedPathRef(value)
		if !ok || cwd != "" && reportedOutputRoot(resolveReportedPath(ref.Path, cwd), cwd, nil) == "" {
			return false
		}
		if !seen[ref.ID] {
			if len(refs) >= 8 {
				return false
			}
			refs = append(refs, ref)
			seen[ref.ID] = true
		}
		return true
	}
	remaining := visualizationLink.ReplaceAllString(text, " ")
	visible := visualizationLink.ReplaceAllStringFunc(text, func(link string) string {
		match := visualizationLink.FindStringSubmatch(link)
		target := match[2]
		if target == "" {
			target = match[3]
		}
		decoded, err := url.PathUnescape(target)
		if err != nil || !add(decoded) {
			return link
		}
		if len(match[1]) == 2 {
			return path.Base(strings.ReplaceAll(decoded, `\`, "/"))
		}
		return match[1][1 : len(match[1])-1]
	})
	for _, match := range outputMention.FindAllStringSubmatch(remaining, 32) {
		if match[1] != "" {
			add(match[1])
		} else {
			add(match[2])
		}
	}
	for _, match := range relativeOutputMention.FindAllStringSubmatch(remaining, 32) {
		// Bare directory-relative references are useful, prose like a version number is not.
		if strings.ContainsAny(match[1], `/\`) {
			add(match[1])
		}
	}
	return visible, refs
}

func resolveReportedPath(value, cwd string) string {
	if strings.HasPrefix(value, "/") || windowsVisualizationPath.MatchString(value) {
		return value
	}
	return path.Join(strings.ReplaceAll(cwd, `\`, "/"), value)
}

func reportedOutputRoot(source, cwd string, changes map[string]bool) string {
	cwd = strings.TrimRight(strings.ReplaceAll(cwd, `\`, "/"), "/")
	if cwd != "" && path.Clean(cwd) == cwd && (len(cwd) > 3 && windowsVisualizationPath.MatchString(cwd) || len(cwd) > 1 && strings.HasPrefix(cwd, "/")) {
		prefix, file := cwd+"/", source
		if windowsVisualizationPath.MatchString(cwd) {
			prefix, file = strings.ToLower(prefix), strings.ToLower(file)
		}
		if strings.HasPrefix(file, prefix) {
			return cwd
		}
	}
	// Outside the project, use a successful runtime file change from this turn
	// as evidence that the assistant actually produced the reported path.
	if changes[source] {
		if windowsVisualizationPath.MatchString(source) {
			return source[:2]
		}
		if strings.HasPrefix(source, "/") {
			return "/"
		}
	}
	return ""
}
