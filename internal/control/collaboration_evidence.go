package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

type projectDecision struct {
	ID           string    `json:"id"`
	Text         string    `json:"text"`
	Reason       string    `json:"reason,omitempty"`
	RunID        string    `json:"run_id"`
	Phase        int       `json:"phase"`
	TaskID       string    `json:"task_id,omitempty"`
	DeviceID     string    `json:"device_id,omitempty"`
	ThreadID     string    `json:"thread_id,omitempty"`
	Attempt      int       `json:"attempt,omitempty"`
	Source       string    `json:"source"`
	Replaces     string    `json:"replaces,omitempty"`
	SupersededBy string    `json:"superseded_by,omitempty"`
	Created      time.Time `json:"created"`
}

func decisionScope(run *collaborationRun) string {
	if run.ProjectID == "" {
		return "run/" + run.Group + "/" + run.ID
	}
	return "project/" + run.Group + "/" + run.DeviceID + "/" + run.ProjectID
}

func (s *Server) projectDecisionsPromptLocked(run *collaborationRun) string {
	var out strings.Builder
	for _, d := range s.store.data.ProjectDecisions[decisionScope(run)] {
		if d.SupersededBy == "" {
			fmt.Fprintf(&out, "\n- %s (%s)", d.Text, d.Reason)
		}
	}
	if out.Len() == 0 {
		return ""
	}
	return "\nConfirmed project decisions / 用户确认的项目决定：" + out.String()
}

func (s *Server) recordProjectDecision(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		ID       string `json:"id"`
		Text     string `json:"text"`
		Reason   string `json:"reason"`
		Attempt  int    `json:"attempt"`
		TaskID   string `json:"task_id"`
		Phase    int    `json:"phase"`
		Replaces string `json:"replaces"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Text = strings.TrimSpace(input.Text)
	if !collaborationIDPattern.MatchString(input.ID) || input.Text == "" || len(input.Text) > 2400 || len(input.Reason) > 2400 {
		fail(w, 400, "Invalid decision / 请填写有效的决定")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group {
		fail(w, 404, "协作不存在")
		return
	}
	scope := decisionScope(run)
	old := s.store.data.ProjectDecisions[scope]
	for _, d := range old {
		if d.ID == input.ID {
			if d.RunID != run.ID || d.Phase != input.Phase || d.TaskID != input.TaskID || d.Attempt != input.Attempt || d.Text != input.Text || d.Reason != input.Reason || d.Replaces != input.Replaces {
				fail(w, 409, "Decision changed / 决定内容已变更")
				return
			}
			writeJSON(w, 200, d)
			return
		}
	}
	tasks := run.Tasks
	source, thread := run.Goal, run.ThreadID
	if input.Attempt < 0 || (input.TaskID == "" && input.Attempt != 0) || input.Phase < 1 || input.Phase > len(run.History)+1 {
		fail(w, 409, "Invalid round / 协作轮次无效")
		return
	}
	if input.Phase <= len(run.History) {
		p := run.History[input.Phase-1]
		tasks, source, thread = p.Tasks, p.Goal, p.CoordinatorThreadID
	}
	d := projectDecision{ID: input.ID, Text: input.Text, Reason: input.Reason, RunID: run.ID, Phase: input.Phase, TaskID: input.TaskID, Attempt: input.Attempt, ThreadID: thread, DeviceID: run.DeviceID, Source: source, Replaces: input.Replaces, Created: time.Now().UTC()}
	if input.TaskID != "" {
		task := collaborationTaskIndex(tasks)[input.TaskID]
		if task == nil {
			fail(w, 404, "Task missing / 任务不存在")
			return
		}
		d.Source, d.ThreadID, d.DeviceID = task.Title, task.ThreadID, task.DeviceID
		if input.Attempt > len(task.Attempts)+1 {
			fail(w, 409, "Invalid attempt / 任务执行次数无效")
			return
		}
		if input.Attempt > 0 && input.Attempt <= len(task.Attempts) {
			attempt := task.Attempts[input.Attempt-1]
			d.ThreadID, d.DeviceID = attempt.ThreadID, attempt.DeviceID
		}
	}
	next := slices.Clone(old)
	if input.Replaces != "" {
		ix := slices.IndexFunc(next, func(x projectDecision) bool { return x.ID == input.Replaces && x.SupersededBy == "" })
		if ix < 0 {
			fail(w, 409, "Decision already replaced / 原决定已变更")
			return
		}
		next[ix].SupersededBy = d.ID
	}
	if s.store.data.ProjectDecisions == nil {
		s.store.data.ProjectDecisions = map[string][]projectDecision{}
	}
	s.store.data.ProjectDecisions[scope] = append(next, d)
	if err := s.store.saveLocked(); err != nil {
		if old == nil {
			delete(s.store.data.ProjectDecisions, scope)
		} else {
			s.store.data.ProjectDecisions[scope] = old
		}
		fail(w, 500, "Could not save decision / 保存决定失败")
		return
	}
	writeJSON(w, 201, d)
}

type reviewDelivery struct {
	Task    string        `json:"task"`
	TaskID  string        `json:"task_id"`
	Attempt int           `json:"attempt"`
	Device  string        `json:"device"`
	Thread  string        `json:"thread"`
	Result  string        `json:"result"`
	Status  string        `json:"status"`
	Checks  []reviewCheck `json:"checks,omitempty"`
	Files   []ChatFile    `json:"files,omitempty"`
}

type reviewCheck struct {
	Item     string `json:"item"`
	Status   string `json:"status"`
	Evidence string `json:"evidence,omitempty"`
}

func validReviewCriteria(criteria string) bool {
	return len(criteria) <= 1800 && len(strings.Split(criteria, "\n")) <= 12
}
func reviewEvidencePrompt(criteria string) string {
	if strings.TrimSpace(criteria) == "" {
		return ""
	}
	return "\nAcceptance criteria / 验收项（逐行编号，从1开始）:\n" + criteria + "\nFor each criterion include one line: [1 PASS] concrete version, command, observation or file; use FAIL or PENDING when appropriate. 在判定节点，将这些行放在 JSON 的 report 字符串中。缺少证据请用 PENDING。"
}
func reviewChecks(criteria, result string) []reviewCheck {
	if strings.TrimSpace(criteria) == "" {
		return nil
	}
	var wrapper struct {
		Report string `json:"report"`
	}
	if json.Unmarshal([]byte(result), &wrapper) == nil && wrapper.Report != "" {
		result = wrapper.Report
	}
	var checks []reviewCheck
	for _, item := range strings.Split(criteria, "\n") {
		if item = strings.TrimSpace(item); item != "" {
			checks = append(checks, reviewCheck{Item: item, Status: "PENDING"})
		}
	}
	for i := range checks {
		found := false
		for _, line := range strings.Split(result, "\n") {
			for _, status := range []string{"PASS", "FAIL", "PENDING"} {
				rest, ok := strings.CutPrefix(strings.TrimSpace(line), fmt.Sprintf("[%d %s]", i+1, status))
				if ok {
					if found || strings.TrimSpace(rest) == "" {
						checks[i].Status, checks[i].Evidence = "PENDING", ""
						goto nextItem
					}
					found = true
					checks[i].Status, checks[i].Evidence = status, strings.TrimSpace(rest)
				}
			}
		}
	nextItem:
	}
	return checks
}
func completeReviewEvidence(criteria, report string) bool {
	for _, c := range reviewChecks(criteria, report) {
		if c.Status != "PASS" {
			return false
		}
	}
	return true
}
func (s *Server) reviewHistoryLocked(group string, tasks []collaborationTask) []reviewDelivery {
	var out []reviewDelivery
	for _, t := range tasks {
		add := func(idx int, device, thread, status, result, issue string, files []ChatFile) {
			if result == "" && issue == "" && len(files) == 0 {
				return
			}
			d := s.store.data.Devices[device]
			if d == nil || d.Group != group || d.Revoked {
				return
			}
			if result == "" {
				result = issue
			}
			out = append(out, reviewDelivery{Task: t.Title, TaskID: t.ID, Attempt: idx + 1, Device: device, Thread: thread, Status: status, Result: result, Checks: reviewChecks(t.Criteria, result), Files: files})
		}
		for i, a := range t.Attempts {
			add(i, a.DeviceID, a.ThreadID, a.Status, a.Result, a.Error, a.ArtifactFiles)
		}
		add(len(t.Attempts), t.DeviceID, t.ThreadID, t.Status, t.Result, t.Error, t.ArtifactFiles)
	}
	return out
}
