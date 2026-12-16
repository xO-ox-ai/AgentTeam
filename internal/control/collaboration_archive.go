package control

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Reuse the authenticated attachment reader, including its bounded range
// transfers, without buffering a second copy of the file in server memory.
type artifactSink struct {
	file   *os.File
	header http.Header
	status int
	size   int64
	err    error
}

func (w *artifactSink) Header() http.Header    { return w.header }
func (w *artifactSink) WriteHeader(status int) { w.status = status }
func (w *artifactSink) Write(data []byte) (int, error) {
	if w.status != http.StatusOK {
		return len(data), nil
	}
	if w.size+int64(len(data)) > mediaDownloadLimit {
		return 0, errors.New("artifact too large")
	}
	n, err := w.file.Write(data)
	w.size += int64(n)
	w.err = err
	return n, err
}

func (s *Server) archiveDirectory(group, id string) string {
	return filepath.Join(s.store.root, "collaboration-artifacts", hashToken(group), hashToken(id))
}

func (s *Server) storeOutput(ctx context.Context, job collaborationJob, result collaborationTurnResult, file ChatFile) (archive string) {
	dir := s.archiveDirectory(job.Principal.Group, job.RunID)
	if os.MkdirAll(dir, 0700) != nil {
		return ""
	}
	temp, err := os.CreateTemp(dir, ".partial-")
	if err != nil {
		return ""
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	// ServeContent aborts its HTTP response on a truncated remote range.
	defer func() {
		if problem := recover(); problem != nil {
			if problem != http.ErrAbortHandler {
				panic(problem)
			}
			archive = ""
		}
	}()
	req, err := http.NewRequestWithContext(ctx, "GET", "/artifact?download=1", nil)
	if err != nil {
		return ""
	}
	req.SetPathValue("device", job.Turn.DeviceID)
	req.SetPathValue("thread", result.ThreadID)
	req.SetPathValue("file", file.ID)
	sink := artifactSink{file: temp, header: make(http.Header)}
	s.readMedia(&sink, req, job.Principal, result.TurnID)
	expected, err := strconv.ParseInt(sink.header.Get("Content-Length"), 10, 64)
	if sink.status != http.StatusOK || sink.err != nil || err != nil || sink.size != expected || ctx.Err() != nil {
		return ""
	}
	if temp.Sync() != nil || temp.Close() != nil {
		return ""
	}
	key := hashToken(job.Turn.RequestID + "/" + job.Turn.DeviceID + "/" + result.ThreadID + "/" + file.ID)
	if os.Rename(temp.Name(), filepath.Join(dir, key)) != nil {
		return ""
	}
	return job.RunID + "/artifacts/" + key
}

func (s *Server) archiveCollaborationOutput(ctx context.Context, job collaborationJob, result *collaborationTurnResult) {
	if result.ThreadID == "" {
		return
	}
	d, ok := s.device(job.Principal.Group, job.Turn.DeviceID)
	if !ok {
		return
	}
	files := result.ArtifactFiles
	_, linked := collaborationArtifactRefs(result.Text)
	files = append(files, linked...)
	known := map[string]bool{}
	for _, f := range files {
		known[f.ID] = true
	}
	if result.TurnID != "" {
		// Preserve old attachment IDs for files already supported by the client.
		_, legacy := assistantArtifactRefs(result.Text)
		paths := map[string]bool{}
		for _, f := range legacy {
			paths[f.Path] = true
		}
		for _, f := range reportedOutputRefs(result.Text) {
			if !paths[f.Path] {
				files = append(files, f.ChatFile)
			}
		}
	}
	paths := map[string]string{}
	_, refs := assistantArtifactRefs(result.Text)
	for _, ref := range append(refs, reportedOutputRefs(result.Text)...) {
		source := ref.Path
		if ref.InlineChart && path.Base(source) == source {
			// A bare chart filename belongs to the thread directory, never to the project cwd.
			continue
		}
		if !strings.HasPrefix(source, "/") && !windowsVisualizationPath.MatchString(source) {
			if thread, ok := s.thread(job.Principal.Group, d.ID, result.ThreadID); ok && thread.CWD != "" {
				source = resolveReportedPath(source, thread.CWD)
			} else {
				continue
			}
		}
		paths[ref.ID] = source
	}
	result.ArtifactFiles = nil
	seen := map[string]bool{}
	for _, file := range files {
		if seen[file.ID] {
			continue
		}
		seen[file.ID] = true
		file.Archive = s.storeOutput(ctx, job, *result, file)
		file.SourcePath = paths[file.ID]
		if file.Archive != "" || known[file.ID] {
			result.ArtifactFiles = append(result.ArtifactFiles, file)
		}
	}
}

func (s *Server) collaborationArchiveDownload(w http.ResponseWriter, r *http.Request, session browserSession) {
	id, key := r.PathValue("id"), r.PathValue("key")
	if !validImageID(key) {
		fail(w, 404, "产出文件不存在")
		return
	}
	s.store.mu.Lock()
	run := s.store.data.Collaborations[id]
	var name string
	if run != nil && run.Group == session.Group {
		view := s.collaborationViewLocked(run)
		target := id + "/artifacts/" + key
		find := func(files []collaborationDeliverable) {
			for _, f := range files {
				if f.Archive == target {
					name = f.Name
					return
				}
			}
		}
		findReview := func(rows []reviewDelivery) {
			for _, row := range rows {
				for _, f := range row.Files {
					if f.Archive == target {
						name = f.Name
						return
					}
				}
			}
		}
		findReview(view.ReviewHistory)
		find(view.Deliverables)
		if run.Office != nil && run.Loan == nil {
			for _, message := range run.Office.Messages {
				for _, file := range message.Attachments {
					if file.ID == key {
						name = file.Name
						break
					}
				}
				if name != "" {
					break
				}
			}
		}
		for _, phase := range view.History {
			if name != "" {
				break
			}
			findReview(phase.ReviewHistory)
			find(phase.Deliverables)
		}
	}
	s.store.mu.Unlock()
	if name == "" {
		fail(w, 404, "产出文件不存在")
		return
	}
	s.serveCollaborationArchive(w, r, session.Group, id, key, name)
}
func (s *Server) serveCollaborationArchive(w http.ResponseWriter, r *http.Request, group, id, key, name string) {
	f, err := os.Open(filepath.Join(s.archiveDirectory(group, id), key))
	if err != nil {
		fail(w, 404, "归档文件不存在")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		fail(w, 500, "归档文件暂时无法读取")
		return
	}
	prefix := make([]byte, min(512, info.Size()))
	if _, err = io.ReadFull(f, prefix); err != nil {
		fail(w, 500, "归档文件暂时无法读取")
		return
	}
	if _, err = f.Seek(0, 0); err != nil {
		fail(w, 500, "归档文件暂时无法读取")
		return
	}
	setMediaHeaders(w, r, name, prefix)
	w.Header().Set("ETag", strconv.Quote(key))
	http.ServeContent(w, r, strings.TrimSpace(name), info.ModTime(), f)
}
