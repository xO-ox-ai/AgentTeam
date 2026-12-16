package control

import (
	"encoding/json"
	"mime"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

type collaborationDeliverable struct {
	ChatFile
	DeviceID    string     `json:"device_id"`
	ThreadID    string     `json:"thread_id"`
	TaskID      string     `json:"task_id,omitempty"`
	TaskTitle   string     `json:"task_title,omitempty"`
	Text        string     `json:"text,omitempty"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
	PreviewURL  string     `json:"preview_url,omitempty"`
	DownloadURL string     `json:"download_url,omitempty"`
}

var collaborationArtifactID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func collaborationArtifactRefs(text string) (string, []ChatFile) {
	visible, refs := assistantArtifactRefs(text)
	files := make([]ChatFile, 0, len(refs))
	for _, ref := range refs {
		files = append(files, ref.ChatFile)
	}
	if len(files) == 0 {
		return text, nil
	}
	return visible, files
}

func atScheduledTime(task collaborationTask, updated time.Time) time.Time {
	if task.LastScheduledAt != nil {
		return *task.LastScheduledAt
	}
	return updated
}

func collaborationSummaryArtifactRefs(summary string) []ChatFile {
	// Summarizers may embed links inside the structured result instead of
	// writing the report as Markdown.
	_, files := collaborationArtifactRefs(summary)
	var report struct {
		Result struct {
			Completed []string `json:"completed"`
			Verified  []string `json:"verified"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(summary), &report) == nil {
		for _, item := range append(report.Result.Completed, report.Result.Verified...) {
			_, refs := collaborationArtifactRefs(item)
			files = append(files, refs...)
		}
	}
	return files
}

func (s *Server) collaborationDeliverablesLocked(group, coordinatorDevice, coordinatorThread, summary string,
	summaryFiles []ChatFile, tasks []collaborationTask, gates []collaborationGate, updated time.Time,
) []collaborationDeliverable {
	var out []collaborationDeliverable
	files := make(map[string]int)
	// Filename-only references are rooted in the native thread. Two workers
	// on one device can legitimately produce different copies of chart.html.
	fileKey := func(device, thread string, file ChatFile) string {
		if strings.EqualFold(path.Ext(file.Name), ".html") && file.ID == hashToken("pc-chart:"+file.Name) {
			if thread == "" {
				thread = file.Archive
			}
			return device + "/" + thread + "/" + file.ID
		}
		return device + "/" + file.ID
	}
	addFile := func(device, thread, taskID, title string, file ChatFile, at time.Time) {
		if (file.Archive == "" && (!collaborationIDPattern.MatchString(device) || !collaborationIDPattern.MatchString(thread))) ||
			!collaborationArtifactID.MatchString(file.ID) || file.Name == "" {
			return
		}
		if file.MIME == "" {
			file.MIME = mime.TypeByExtension(strings.ToLower(path.Ext(file.Name)))
		}
		if file.MIME == "" {
			file.MIME = "application/octet-stream"
		}
		file.Name = attachmentNameOnPC(file.Name)
		base := "/api/threads/" + url.PathEscape(device) + "/" + url.PathEscape(thread) + "/files/" + url.PathEscape(file.ID)
		if file.Archive != "" {
			base = "/api/collaborations/" + file.Archive
		}
		version := url.QueryEscape(at.UTC().Format(time.RFC3339Nano))
		item := collaborationDeliverable{ChatFile: file, DeviceID: device, ThreadID: thread, TaskID: taskID,
			TaskTitle: title, UpdatedAt: &at, DownloadURL: base + "?download=1&v=" + version}
		switch strings.SplitN(file.MIME, ";", 2)[0] {
		case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp",
			"video/mp4", "video/webm", "video/ogg":
			item.PreviewURL = base + "?v=" + version
		}
		key := fileKey(device, thread, file)
		if index, exists := files[key]; exists {
			if out[index].UpdatedAt.Before(at) {
				out[index] = item
			}
		} else if len(out) < 128 {
			files[key] = len(out)
			out = append(out, item)
		}
	}
	rejected := make(map[string]bool)
	rejectedFiles := make(map[string]bool)
	activeRepair := make(map[string]bool)
	checks := make(map[string]bool)
	byID := collaborationTaskIndex(tasks)
	for _, gate := range gates {
		if gate.Kind != "decision" {
			checks[gate.SourceTaskID] = true
		}
		failed := gate.Outcome == "fail" || gate.Status == "repairing" || gate.Status == "rechecking"
		if failed {
			rejected[gate.SourceTaskID] = true
		}
		if gate.Outcome == "fail" && gate.RepairTaskID != "" {
			rejected[gate.RepairTaskID] = true
		}
		if gate.Status == "repairing" && gate.RepairTaskID != "" {
			activeRepair[gate.RepairTaskID] = true
		}
		source := byID[gate.SourceTaskID]
		if source == nil || (source.Role != "reviewer" && source.Role != "tester") ||
			len(source.Dependencies) != 1 || len(source.GateDependencies) != 0 {
			continue
		}
		replaced := false
		if gate.Kind == "loop" && gate.Outcome == "pass" && gate.Attempt > 0 {
			if repair := byID[gate.RepairTaskID]; repair != nil && repair.Status == "completed" {

				_, refs := collaborationArtifactRefs(repair.Result)
				replaced = len(repair.ArtifactFiles) > 0 || len(refs) > 0 || (repair.Result != "" &&
					(repair.ExecutionMode == collaborationModeResponse || repair.Role == "writer"))
			}
		}
		if failed || replaced {
			rejected[source.Dependencies[0]] = true
		}
	}
	for _, task := range tasks {
		if task.OfficeGuest {
			if task.Status == "completed" && task.OfficeFinishedAt != nil {
				for _, f := range task.ArtifactFiles {
					if f.Archive != "" {
						addFile("", "", task.ID, task.Title, f, *task.OfficeFinishedAt)
					}
				}
			}
			continue
		}
		device := s.store.data.Devices[task.DeviceID]
		if device == nil || device.Group != group || device.Revoked {
			continue
		}
		if rejected[task.ID] {
			_, refs := collaborationArtifactRefs(task.Result)
			for _, file := range append(refs, task.ArtifactFiles...) {
				rejectedFiles[task.DeviceID+"/"+file.ID] = true
			}
			for _, attempt := range task.Attempts {
				_, refs := collaborationArtifactRefs(attempt.Result)
				for _, file := range append(refs, attempt.ArtifactFiles...) {
					rejectedFiles[attempt.DeviceID+"/"+file.ID] = true
				}
			}
			continue
		}
		for _, file := range task.ScheduledFiles {
			addFile(task.DeviceID, task.ScheduledThreadID, task.ID, task.Title, file, atScheduledTime(task, updated))
		}
		thread, requestID, result, refs := task.ThreadID, task.RequestID, task.Result, task.ArtifactFiles
		if result == "" && len(refs) == 0 && task.Status != "running" && !activeRepair[task.ID] {
			for i := len(task.Attempts) - 1; i >= 0; i-- {
				attempt := task.Attempts[i]
				if attempt.DeviceID == task.DeviceID && (attempt.Result != "" || len(attempt.ArtifactFiles) > 0) {
					thread, requestID, result, refs = attempt.ThreadID, attempt.RequestID, attempt.Result, attempt.ArtifactFiles
					break
				}
			}
		}
		var at = updated
		if task.OfficeFinishedAt != nil {
			at = *task.OfficeFinishedAt
		}
		req := s.store.data.Requests[group+"/"+requestID]
		if req.ThreadID == threadKey(task.DeviceID, thread) && !req.CompletedAt.IsZero() {
			at = req.CompletedAt
		}
		if checks[task.ID] {
			if _, report := parseCollaborationVerdict(result); report != "" {
				result = report
			}
		}
		visible, reported := collaborationArtifactRefs(result)
		for _, file := range refs {
			addFile(task.DeviceID, thread, task.ID, task.Title, file, at)
		}
		for _, file := range reported {
			addFile(task.DeviceID, thread, task.ID, task.Title, file, at)
		}
		// On a native session the cache can also hold file links emitted before
		// the task finished, or metadata preserved by the history reader.
		if req.TurnID != "" && req.ThreadID == threadKey(task.DeviceID, thread) {
			if output := s.store.data.Threads[req.ThreadID]; output != nil && output.Group == group {
				for _, message := range output.Messages {
					if message.Role != "assistant" || message.TurnID != req.TurnID {
						continue
					}
					_, linked := collaborationArtifactRefs(message.Text)
					observedAt := message.UpdatedAt
					if observedAt.IsZero() {
						observedAt = message.CreatedAt
					}
					if observedAt.IsZero() || !req.CompletedAt.IsZero() && req.CompletedAt.After(observedAt) {
						observedAt = at
					}
					for _, file := range linked {
						addFile(task.DeviceID, thread, task.ID, task.Title, file, observedAt)
					}
				}
			}
		}
		if (task.ExecutionMode == collaborationModeResponse || task.Role == "writer") && strings.TrimSpace(visible) != "" {
			out = append(out, collaborationDeliverable{
				ChatFile: ChatFile{ID: "text-" + task.ID, Name: task.Title, MIME: "text/plain"},
				DeviceID: task.DeviceID, ThreadID: thread, TaskID: task.ID, TaskTitle: task.Title,
				Text: trimCollaborationText(visible, collaborationResultLimit), UpdatedAt: &at,
			})
		}
	}
	// Reports often quote worker deliverables. A coordinator URL is usable only
	// for artifacts associated with the coordinator session, and never needs
	// to replace a link to the producing worker on the same terminal.
	if device := s.store.data.Devices[coordinatorDevice]; device != nil && device.Group == group && !device.Revoked {
		for _, file := range append(collaborationSummaryArtifactRefs(summary), summaryFiles...) {
			key := fileKey(coordinatorDevice, coordinatorThread, file)
			if _, found := files[key]; !found && !rejectedFiles[coordinatorDevice+"/"+file.ID] {
				addFile(coordinatorDevice, coordinatorThread, "", "协调汇总", file, updated)
			}
		}
	}
	return out
}
