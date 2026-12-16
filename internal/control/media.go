package control

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

type nativeMedia struct {
	ChatFile
	Path        string
	InlineChart bool
}

var stagedFilePattern = regexp.MustCompile(`(?m)^- ([^\r\n]+?) · ([^\r\n]+)`)
var nativeFilePattern = regexp.MustCompile(`(?m)^## ([^\r\n:]+): ([^\r\n]+)`)
var visualizationLink = regexp.MustCompile(`!?(\[[^\]\r\n]*\])\((?:<([^<>\r\n]+)>|([^\r\n)]+))\)`)
var visualizationPath = regexp.MustCompile(`(?i)/visualizations/(\d{4}/\d{2}/\d{2}/[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}/[^/:*?"<>|]+\.[a-z0-9]+)$`)
var windowsVisualizationPath = regexp.MustCompile(`(?i)^[a-z]:/`)

var visualizationExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true,
	".mp4": true, ".webm": true, ".html": true,
	".pdf": true, ".txt": true, ".md": true, ".csv": true, ".json": true, ".zip": true,
	".docx": true, ".xlsx": true, ".pptx": true,
}

func visualizationRefs(text string) (string, []nativeMedia) {
	if !strings.Contains(text, "/visualizations/") && !strings.Contains(text, `\visualizations\`) {
		return text, nil
	}
	refs := []nativeMedia{}
	seen := map[string]bool{}
	text = visualizationLink.ReplaceAllStringFunc(text, func(link string) string {
		match := visualizationLink.FindStringSubmatch(link)
		source := match[2]
		if source == "" {
			source = match[3]
		}
		source = strings.ReplaceAll(strings.TrimSpace(source), `\`, "/")
		if strings.HasPrefix(source, "/") && windowsVisualizationPath.MatchString(source[1:]) {
			source = source[1:]
		}
		if len(source) > 4096 || strings.ContainsAny(source, "\x00%?#") || path.Clean(source) != source ||
			(!strings.HasPrefix(source, "/") && !windowsVisualizationPath.MatchString(source)) ||
			!visualizationPath.MatchString(source) || !visualizationExtensions[strings.ToLower(path.Ext(source))] {
			return link
		}
		id := hashToken("pc-visualization:" + source)
		if !seen[id] {
			if len(refs) >= 8 {
				return link
			}
			seen[id] = true
			name := path.Base(source)
			refs = append(refs, nativeMedia{ChatFile: ChatFile{
				ID: id, Name: name, MIME: mime.TypeByExtension(strings.ToLower(path.Ext(name))),
			}, Path: source})
		}
		label := strings.TrimSpace(match[1][1 : len(match[1])-1])
		if label == "" {
			label = path.Base(source)
		}
		return label
	})
	return text, refs
}

func visualizationWithinHome(source, codexHome string) bool {
	root := strings.TrimRight(strings.ReplaceAll(codexHome, `\`, "/"), "/")
	if root == "" || path.Clean(root) != root {
		return false
	}
	prefix := root + "/visualizations/"
	if windowsVisualizationPath.MatchString(root) {
		return strings.HasPrefix(strings.ToLower(source), strings.ToLower(prefix))
	}
	return strings.HasPrefix(root, "/") && strings.HasPrefix(source, prefix)
}

// Downloads links must be document files directly in the producing user's
// Downloads folder. getMedia verifies the profile against the live executor.
func downloadDocument(source string) bool {
	if !strings.EqualFold(path.Base(path.Dir(source)), "Downloads") {
		return false
	}
	switch strings.ToLower(path.Ext(source)) {
	case ".pdf", ".docx", ".xlsx", ".pptx", ".csv", ".txt", ".md":
		return true
	}
	return false
}

func downloadDocumentRoot(source, codexHome string) string {
	home := strings.TrimRight(strings.ReplaceAll(codexHome, `\`, "/"), "/")
	if path.Base(home) != ".codex" || path.Clean(home) != home || !downloadDocument(source) {
		return ""
	}
	profile := path.Dir(home)
	if len(profile) <= 3 {
		return ""
	}
	dir := path.Dir(source)
	expected := profile + "/Downloads"
	if dir == expected || windowsVisualizationPath.MatchString(source) && strings.EqualFold(dir, expected) {
		return profile
	}
	return ""
}

func outputArtifactRefs(text string) (string, []nativeMedia) {
	var files []nativeMedia
	seen := map[string]bool{}
	visible := visualizationLink.ReplaceAllStringFunc(text, func(link string) string {
		match := visualizationLink.FindStringSubmatch(link)
		source := match[2]
		if source == "" {
			source = match[3]
		}
		source = strings.ReplaceAll(strings.TrimSpace(source), `\`, "/")
		if strings.HasPrefix(source, "/") && windowsVisualizationPath.MatchString(source[1:]) {
			source = source[1:]
		}
		if len(source) > 4096 || strings.ContainsAny(source, "\x00%?#") || path.Clean(source) != source ||
			(!strings.HasPrefix(source, "/") && !windowsVisualizationPath.MatchString(source)) ||
			(!strings.Contains(source, "/outputs/") && !downloadDocument(source)) || !visualizationExtensions[strings.ToLower(path.Ext(source))] ||
			strings.ContainsAny(source[2:], ":*\"<>|") {
			return link
		}
		id := hashToken("pc-output:" + source)
		if !seen[id] {
			if len(files) >= 8 {
				return link
			}
			seen[id] = true
			name := path.Base(source)
			files = append(files, nativeMedia{ChatFile: ChatFile{ID: id, Name: name,
				MIME: mime.TypeByExtension(strings.ToLower(path.Ext(name)))}, Path: source})
		}
		label := strings.TrimSpace(match[1][1 : len(match[1])-1])
		if label == "" {
			label = path.Base(source)
		}
		return label
	})
	return visible, files
}

func assistantArtifactRefs(text string) (string, []nativeMedia) {
	text, charts := inlineChartRefs(text)
	visible, files := visualizationRefs(text)
	visible, outputs := outputArtifactRefs(visible)
	files = append(files, outputs...)
	// A normal download link often accompanies the inline chart. Keep the
	// stable download ID and apply the chart's thread checks to both.
	for _, chart := range charts {
		duplicate := false
		for i := range files {
			if files[i].Path == chart.Path {
				files[i].InlineChart = true
				duplicate = true
				break
			}
		}
		if !duplicate {
			files = append(files, chart)
		}
	}
	return visible, files
}

func outputArtifactWithinProject(source, cwd string) bool {
	root := strings.TrimRight(strings.ReplaceAll(cwd, `\`, "/"), "/")
	if root == "" || path.Clean(root) != root || root == "/" || len(root) <= 3 ||
		(!strings.HasPrefix(root, "/") && !windowsVisualizationPath.MatchString(root)) {
		return false
	}
	prefix := root + "/"
	if windowsVisualizationPath.MatchString(root) {
		source, prefix = strings.ToLower(source), strings.ToLower(prefix)
	}
	return strings.HasPrefix(source, prefix) && strings.Contains("/"+strings.TrimPrefix(source, prefix), "/outputs/")
}

func nativeMediaRefs(content []nativeContent) []nativeMedia {
	out := []nativeMedia{}
	seen := map[string]bool{}
	add := func(name, source string) {
		if source == "" || len(source) > 4096 || strings.ContainsAny(source, "\r\n\x00") || seen[source] || len(out) >= 8 {
			return
		}
		if !strings.HasPrefix(source, "/") && !windowsHome.MatchString(source) {
			return
		}
		seen[source] = true
		if name == "" {
			name = path.Base(strings.ReplaceAll(source, "\\", "/"))
		}
		kind := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
		out = append(out, nativeMedia{ChatFile: ChatFile{ID: hashToken("pc-file:" + source), Name: name, MIME: kind}, Path: source})
	}
	for _, c := range content {
		if c.Type == "text" && strings.HasPrefix(strings.TrimSpace(c.Text), "# Files mentioned by the user:") {
			prefix := strings.SplitN(c.Text, "## My request:", 2)[0]
			for _, m := range nativeFilePattern.FindAllStringSubmatch(prefix, -1) {
				add(m[1], m[2])
			}
		}
		if c.Type == "text" && strings.Contains(c.Text, "AgentTeam 文件附件（目标电脑上的本地文件，按用户请求作为参考资料读取）") {
			for _, m := range stagedFilePattern.FindAllStringSubmatch(c.Text, -1) {
				add(m[1], m[2])
			}
		}
		source := c.FilePath
		if source == "" {
			source = c.Path
		}
		add(c.Name, source)
	}
	return out
}
func nativeFileRefs(content []nativeContent) []ChatFile {
	out := []ChatFile{}
	for _, file := range nativeMediaRefs(content) {
		out = append(out, file.ChatFile)
	}
	return out
}
func safeMediaType(name string, data []byte) (string, bool) {
	kind := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
	detected := http.DetectContentType(data)
	if strings.HasPrefix(detected, "image/") && detected != "image/svg+xml" {
		return detected, true
	}
	switch kind {
	case "video/mp4", "video/webm", "video/ogg", "audio/mpeg", "audio/ogg", "audio/wav":
		return kind, true
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".txt", ".md", ".json", ".csv", ".log", ".go", ".py", ".js", ".yaml", ".yml":
		return "text/plain; charset=utf-8", true
	}
	return "application/octet-stream", false
}
func (s *Server) getMedia(w http.ResponseWriter, r *http.Request, session browserSession) {
	s.readMedia(w, r, session, r.URL.Query().Get("turn"))
}

func (s *Server) readMedia(w http.ResponseWriter, r *http.Request, session browserSession, producingTurn string) {
	device, thread, id := r.PathValue("device"), r.PathValue("thread"), r.PathValue("file")
	d, ok := s.device(session.Group, device)
	if !ok || len(thread) > 128 || len(id) > 256 {
		fail(w, 404, "附件不存在")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), mediaReadTimeout)
	defer cancel()
	var data []byte
	var name string
	{
		if _, ok := s.thread(session.Group, device, thread); !ok || !validImageID(id) {
			fail(w, 404, "附件不存在")
			return
		}
		a, err := s.getApp(ctx, d)
		if err != nil {
			s.executionFail(w, device, err)
			return
		}
		raw, err := a.call(ctx, "thread/read", map[string]any{"threadId": thread, "includeTurns": true, "agentteamKnown": map[string]string{}})
		if err != nil {
			fail(w, 502, "无法读取附件所属会话")
			return
		}
		var result struct {
			Thread nativeThread `json:"thread"`
		}
		if json.Unmarshal(raw, &result) != nil || result.Thread.ID != thread {
			fail(w, 502, "附件所属会话无效")
			return
		}
		var source string
		var reportedRoot string
		var visualization bool
		for _, turn := range result.Thread.Turns {
			if producingTurn != "" && turn.ID != producingTurn {
				continue
			}
			if producingTurn != "" {
				changes := make(map[string]bool)
				for _, item := range turn.Items {
					if item.Type == "fileChange" && item.Status == "completed" {
						for _, change := range item.Changes {
							ref, ok := reportedPathRef(change.Path)
							if !ok || change.Kind.Type == "delete" {
								continue
							}
							target := resolveReportedPath(ref.Path, result.Thread.CWD)
							changes[target] = true
							if change.Kind.Type == "add" && ref.ID == id {
								if root := reportedOutputRoot(target, result.Thread.CWD, changes); root != "" {
									source, name, reportedRoot, visualization = target, ref.Name, root, true
								}
							}
						}
					}
				}
				for _, item := range turn.Items {
					if item.Type != "agentMessage" {
						continue
					}
					var refs []nativeMedia
					if r.URL.Query().Has("turn") {
						visible, _ := assistantArtifactRefs(item.Text)
						_, refs = messageOutputRefs(visible, result.Thread.CWD)
					} else {
						refs = reportedOutputRefs(item.Text)
					}
					for _, file := range refs {
						if file.ID != id {
							continue
						}
						target := resolveReportedPath(file.Path, result.Thread.CWD)
						root := reportedOutputRoot(target, result.Thread.CWD, changes)
						if root != "" {
							source, name, reportedRoot, visualization = target, file.Name, root, true
						}
					}
				}
			}
			for _, item := range turn.Items {
				var refs []nativeMedia
				switch item.Type {
				case "userMessage":
					refs = nativeMediaRefs(item.Content)
				case "agentMessage":
					_, refs = assistantArtifactRefs(item.Text)
				}
				for _, file := range refs {
					if file.ID == id {
						source = file.Path
						if file.InlineChart {
							source = chartPathForThread(file.Path, thread, a.codexHome)
						}
						name = file.Name
						visualization = item.Type == "agentMessage"
					}
				}
			}
		}
		artifactRoot := strings.TrimRight(strings.ReplaceAll(a.codexHome, `\`, "/"), "/")
		if reportedRoot != "" {
			artifactRoot = reportedRoot
		} else if visualization && outputArtifactWithinProject(source, result.Thread.CWD) {
			artifactRoot = strings.TrimRight(strings.ReplaceAll(result.Thread.CWD, `\`, "/"), "/")
		} else if root := downloadDocumentRoot(source, a.codexHome); visualization && root != "" {
			artifactRoot = root
		} else if visualization && !visualizationWithinHome(source, a.codexHome) {
			source = ""
		}
		if source == "" {
			fail(w, 404, "附件未关联到此会话")
			return
		}
		if visualization {
			for parent := path.Dir(source); ; parent = path.Dir(parent) {
				checkPath := parent
				if len(parent) == 2 && parent[1] == ':' {
					checkPath += "/"
				}
				raw, err := a.call(ctx, "fs/getMetadata", map[string]string{"path": checkPath})
				var directory struct {
					IsDirectory bool  `json:"isDirectory"`
					IsSymlink   *bool `json:"isSymlink"`
				}
				if err != nil || json.Unmarshal(raw, &directory) != nil || !directory.IsDirectory || directory.IsSymlink == nil || *directory.IsSymlink {
					fail(w, 404, "目标电脑上的可视化文件已不可用")
					return
				}
				if strings.EqualFold(parent, artifactRoot) {
					break
				}
			}
		}
		meta, err := a.call(ctx, "fs/getMetadata", map[string]string{"path": source})
		var info struct {
			IsFile    bool   `json:"isFile"`
			SizeBytes *int64 `json:"sizeBytes"`
			IsSymlink *bool  `json:"isSymlink"`
		}
		if err != nil || json.Unmarshal(meta, &info) != nil || !info.IsFile || (visualization && (info.IsSymlink == nil || *info.IsSymlink)) {
			fail(w, 404, "目标电脑上的附件已不存在")
			return
		}
		if info.SizeBytes == nil && a.peer != nil {
			// Older app servers omit sizeBytes. Their executor metadata RPC
			// reports the size without reading the original file into memory.
			if peer := a.peer(); peer != nil {
				var metadata struct {
					IsFile    bool   `json:"isFile"`
					IsSymlink *bool  `json:"isSymlink"`
					Size      *int64 `json:"size"`
				}
				if err := peer.Call(ctx, "fs/getMetadata", map[string]string{"path": fileURI(source)}, &metadata); err == nil {
					if !metadata.IsFile || visualization && (metadata.IsSymlink == nil || *metadata.IsSymlink) {
						fail(w, 404, "目标电脑上的附件已不存在")
						return
					}
					info.SizeBytes = metadata.Size
				}
			}
		}
		if info.SizeBytes != nil && (*info.SizeBytes < 0 || *info.SizeBytes > mediaDownloadLimit) {
			fail(w, 413, "附件超过 1 GiB")
			return
		}
		if info.SizeBytes != nil && *info.SizeBytes > attachmentLimit {
			release, allowed := s.acquireMediaTransfer(w, r)
			if !allowed {
				return
			}
			defer release()
			cancel()
			readBlock, closeFile, err := openCodexMedia(r.Context(), a, source, *info.SizeBytes, visualization && visualizationWithinHome(source, a.codexHome))
			if err != nil {
				if errors.Is(err, errCodexMediaUnsupported) {
					fail(w, 413, "此终端暂不支持大附件分段传输，当前上限为 8 MiB")
				} else if r.Context().Err() == nil {
					fail(w, 502, "无法打开附件，请确认终端在线且文件未被移动或修改")
				}
				return
			}
			defer closeFile()
			read := func(ctx context.Context, offset int64, length int) ([]byte, error) {
				if _, ok := s.thread(session.Group, device, thread); !ok {
					return nil, errors.New("attachment conversation was removed")
				}
				data, err := readBlock(ctx, offset, length)
				if _, ok := s.thread(session.Group, device, thread); !ok {
					return nil, errors.New("attachment conversation was removed")
				}
				return data, err
			}
			serveMediaStream(w, r, id, name, "", *info.SizeBytes, read)
			return
		}
		raw, err = a.call(ctx, "fs/readFile", map[string]string{"path": source})
		var file struct {
			Data string `json:"dataBase64"`
		}
		if err != nil || json.Unmarshal(raw, &file) != nil || len(file.Data) > base64.StdEncoding.EncodedLen(attachmentLimit) {
			fail(w, 502, "无法读取附件或文件过大")
			return
		}
		data, err = base64.StdEncoding.Strict().DecodeString(file.Data)
		if err != nil {
			fail(w, 502, "附件编码无效")
			return
		}
		if _, ok := s.thread(session.Group, device, thread); !ok {
			fail(w, 404, "会话已移除")
			return
		}
	}
	if len(data) > attachmentLimit {
		fail(w, 413, "附件超过 8 MiB")
		return
	}
	if _, ok := s.device(session.Group, device); !ok {
		fail(w, 404, "终端已移除")
		return
	}
	setMediaHeaders(w, r, name, data)
	http.ServeContent(w, r, fmt.Sprint(id), time.Time{}, bytes.NewReader(data))
}

func setMediaHeaders(w http.ResponseWriter, r *http.Request, name string, data []byte) {
	kind, inline := safeMediaType(name, data)
	disposition := "attachment"
	if inline && r.URL.Query().Get("download") != "1" {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": attachmentNameOnPC(name)}))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}
