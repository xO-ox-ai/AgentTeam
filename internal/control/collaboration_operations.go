package control

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

type teamLimits struct {
	MaxDispatch int `json:"max_dispatch,omitempty"`
	MaxMinutes  int `json:"max_minutes,omitempty"`
}

func (l teamLimits) valid() bool {
	return l.MaxDispatch >= 0 && l.MaxDispatch <= 10000 && l.MaxMinutes >= 0 && l.MaxMinutes <= 43200
}

type taskQuestion struct {
	ID     string `json:"id"`
	Task   string `json:"task"`
	Text   string `json:"text"`
	Answer string `json:"answer,omitempty"`
}

func (run *collaborationRun) budgetReached(now time.Time) bool {
	return run.MaxDispatch > 0 && run.DispatchCount >= run.MaxDispatch || run.MaxMinutes > 0 && !run.WindowStart.IsZero() && !now.Before(run.WindowStart.Add(time.Duration(run.MaxMinutes)*time.Minute))
}
func (run *collaborationRun) answerContext(task *collaborationTask) string {
	var out strings.Builder
	for _, q := range run.Questions {
		if q.Answer != "" && (!task.Blind || q.Task == task.ID) {
			out.WriteString("\nQ: " + q.Text + "\nUser answer: " + q.Answer)
		}
	}
	return out.String()
}

func taskQuestionText(raw string) string {
	var response struct {
		Question string `json:"clarification_question"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &response) != nil {
		return ""
	}
	return trimCollaborationText(response.Question, 1200)
}

// Include all consumers, including branches selected by a gate and its repair loop.
func redoImpact(run *collaborationRun, root string) map[string]bool {
	affected := map[string]bool{root: true}
	for {
		before := len(affected)
		for _, g := range run.Gates {
			if affected[g.SourceTaskID] || affected[g.RepairTaskID] {
				affected[g.SourceTaskID] = true
				if g.RepairTaskID != "" {
					affected[g.RepairTaskID] = true
				}
				for _, task := range run.Tasks {
					for _, d := range task.GateDependencies {
						if d.GateID == g.ID {
							affected[task.ID] = true
						}
					}
				}
			}
		}
		for _, task := range run.Tasks {
			for _, dep := range task.Dependencies {
				if affected[dep] {
					affected[task.ID] = true
				}
			}
		}
		if before == len(affected) {
			return affected
		}
	}
}

func (s *Server) collaborationOperation(w http.ResponseWriter, r *http.Request, session browserSession) {
	var in struct {
		teamLimits
		Revision int    `json:"revision"`
		Task     string `json:"task"`
		ID       string `json:"id"`
		Text     string `json:"text"`
		Remember bool   `json:"remember"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group {
		fail(w, 404, "协作不存在")
		return
	}
	if run.Office != nil || in.Revision != run.Revision {
		fail(w, 409, "Run changed. Refresh and try again / 协作已更新，请刷新")
		return
	}
	copy := *run
	copy.Tasks = slices.Clone(run.Tasks)
	byID := collaborationTaskIndex(copy.Tasks)
	in.Text = strings.TrimSpace(in.Text)
	scope := decisionScope(run)
	oldDecisions := s.store.data.ProjectDecisions[scope]
	switch r.PathValue("operation") {
	case "limits":
		if !in.teamLimits.valid() {
			fail(w, 400, "Invalid run limits / 上限设置无效")
			return
		}
		copy.teamLimits = in.teamLimits
		copy.DispatchCount = 0
		copy.WindowStart = time.Now().UTC()
	case "cli-settled":
		t := byID[in.Task]
		if t == nil || t.AssistantCLI == "" || t.Status != "unknown" || run.Status != "unknown" {
			fail(w, 409, "CLI attempt unavailable / CLI 轮次不可用")
			return
		}
		t.Status, t.Error = "failed", "User confirmed CLI has stopped / 用户已确认 CLI 轮次结束"
		if run.CoordinatorRequestID == "" && !slices.ContainsFunc(copy.Tasks, func(t collaborationTask) bool { return t.Status == "unknown" || t.Status == "running" }) {
			copy.Status = "failed"
		}
	case "answer":
		idx := slices.IndexFunc(run.Questions, func(q taskQuestion) bool { return q.ID == in.ID && q.Answer == "" })
		if run.Status != "running" || idx < 0 || in.Text == "" || len(in.Text) > 2400 {
			fail(w, 409, "Question unavailable or answer too long / 问题无效或回复过长")
			return
		}
		q := run.Questions[idx]
		t := byID[q.Task]
		if t == nil || t.Status != "needs_answer" {
			fail(w, 409, "Question closed / 问题已结束")
			return
		}
		copy.Questions = slices.Clone(run.Questions)
		copy.Questions[idx].Answer = in.Text
		if in.Remember {
			if s.store.data.ProjectDecisions == nil {
				s.store.data.ProjectDecisions = map[string][]projectDecision{}
			}
			d := projectDecision{ID: uuid(), Text: in.Text, Reason: q.Text, RunID: run.ID, Phase: len(run.History) + 1, TaskID: t.ID, Attempt: len(t.Attempts) + 1, Source: t.Title, ThreadID: t.ThreadID, DeviceID: t.DeviceID, Created: time.Now().UTC()}
			s.store.data.ProjectDecisions[scope] = append(slices.Clone(oldDecisions), d)
		}
		queueCollaborationAttempt(t)
	case "redo-preview", "redo":
		if byID[in.Task] == nil || (run.Status != "completed" && run.Status != "failed") || collaborationScheduleRunning(run) || slices.ContainsFunc(run.Tasks, func(t collaborationTask) bool {
			return t.Status == "unknown" || t.ScheduleStatus == "unknown" || t.Status == "running"
		}) {
			fail(w, 409, "Wait for outstanding tasks to settle / 请先核对并结束在途任务")
			return
		}
		affected := redoImpact(run, in.Task)
		var redo, keep []string
		for _, t := range run.Tasks {
			if affected[t.ID] {
				redo = append(redo, t.Title)
			} else {
				keep = append(keep, t.Title)
			}
		}
		if r.PathValue("operation") == "redo-preview" {
			writeJSON(w, 200, map[string]any{"redo": redo, "keep": keep})
			return
		}
		if len(in.Text) > 2400 || s.activeCollaborationsLocked(run.Group) >= collaborationMaxActiveRuns {
			fail(w, 409, "Check instructions and available slots / 请核对补充说明和协作并发数")
			return
		}
		copy.History = append(slices.Clone(run.History), collaborationPhase{Goal: run.Goal, CompletedAt: run.UpdatedAt, Tasks: run.Tasks, Gates: run.Gates, Summary: run.Summary, CoordinatorThreadID: run.ThreadID, SummaryArtifactFiles: run.SummaryArtifactFiles})
		copy.Gates = slices.Clone(run.Gates)
		for i, g := range copy.Gates {
			if affected[g.SourceTaskID] {
				copy.Gates[i] = newCollaborationGates([]collaborationGateSpec{g.collaborationGateSpec})[0]
			}
		}
		for i := range copy.Tasks {
			t := &copy.Tasks[i]
			if affected[t.ID] {
				t.Status, t.Error, t.Result, t.RequestID = "queued", "", "", ""
				t.Signoff = nil
				t.ArtifactFiles, t.Attempts = nil, nil
				t.ThreadID, t.ContinuedThreadID, t.ResolvedProjectID = "", "", ""
				t.DispatchAccepted = false
				t.FailureRetriesUsed = 0
				t.InspectionPending, t.Inspections = false, nil
				t.PlanChange = nil
				if t.ID == in.Task && in.Text != "" {
					t.Detail += "\n" + in.Text
				}
			}
		}
		copy.Status, copy.Error, copy.Summary, copy.CoordinatorRequestID = "running", "", "", ""
		copy.SummaryArtifactFiles = nil
		copy.CancelRequested = false
	default:
		fail(w, 404, "Unknown action / 操作不存在")
		return
	}
	if err := s.saveCollaborationLocked(&copy); err != nil {
		if in.Remember && s.store.data.ProjectDecisions != nil {
			s.store.data.ProjectDecisions[scope] = oldDecisions
		}
		fail(w, 500, "Could not save collaboration / 无法保存协作")
		return
	}
	s.wakeCollaborationScheduler()
	writeJSON(w, 200, s.collaborationViewLocked(&copy))
}

// Apply the portable CLI preference to this draft's real devices. A missing
// terminal stays visible in the draft so the user can change the assignment.
func (s *Server) applyTeamCLI(run *collaborationRun, plan *collaborationPlan) {
	team := run.FixedTeam
	if team == nil {
		team = s.store.fixedTeamByID(plan.BasedOnTeamID)
	}
	if team == nil {
		return
	}
	for i := range plan.Tasks {
		t := &plan.Tasks[i]
		profile := t.ProfileID
		if profile == "" {
			profile = t.Role
		}
		for _, member := range team.Members {
			if member.Profile.ID != profile || member.AssistantCLI == "" {
				continue
			}
			t.AssistantCLI = member.AssistantCLI
			t.ExecutionMode = "response"
			t.ThreadID = ""
			target := s.store.data.Devices[t.DeviceID]
			if target != nil && target.Group == run.Group && target.AssistantCLI == t.AssistantCLI && !target.Revoked {
				continue
			}
			for _, entry := range s.visiblePoolLocked(run.Group) {
				d := s.store.data.Devices[entry.DeviceID]
				if d.AssistantCLI == t.AssistantCLI {
					t.DeviceID = d.ID
					t.ProjectID = ""
					break
				}
			}
		}
	}
}

func (s *Server) executeTeamCLI(ctx context.Context, job collaborationJob) {
	device, ok := s.device(job.Principal.Group, job.Turn.DeviceID)
	if !ok || device.AssistantCLI != job.AssistantCLI || len(device.Projects) == 0 || len(job.Inputs) > 0 {
		s.finishCollaborationJob(job, collaborationTurnResult{}, "CLI requires a bound project and text-only handoff / CLI 需要已绑定的项目和纯文字交接")
		return
	}
	if job.Turn.ProjectID != "" {
		i := slices.IndexFunc(device.Projects, func(p Project) bool { return p.ID == job.Turn.ProjectID })
		if i < 0 {
			s.finishCollaborationJob(job, collaborationTurnResult{}, "Project unavailable / 项目不可用")
			return
		}
		device.Projects = []Project{device.Projects[i]}
	}
	peer := s.runtime(device.ID).currentPeer()
	if peer == nil {
		s.finishCollaborationJob(job, collaborationTurnResult{}, "Device offline / 终端离线")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if len(job.Turn.Input) > 30000 {
		s.finishCollaborationJob(job, collaborationTurnResult{}, "CLI input too long / CLI 交接文字过长")
		return
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.store.mu.Lock()
				run := s.store.data.Collaborations[job.RunID]
				stop := run == nil || run.CancelRequested
				s.store.mu.Unlock()
				if stop {
					cancel()
					return
				}
			}
		}
	}()
	reply, err := runTerminalCLI(ctx, peer.Call, device, job.Turn.Input)
	result := collaborationTurnResult{Text: reply}
	if err != nil {
		var exited cliExitError
		result.Unknown = !errors.As(err, &exited)
		s.finishCollaborationJob(job, result, err.Error())
		return
	}
	s.finishCollaborationJob(job, result, "")
}

// Template trials use private snapshots until the user chooses to save a template.
func (s *Store) trialTemplate(in collaborationCreate, session browserSession, profiles map[string]roleProfile) (*fixedTeam, error) {
	source := s.data.Collaborations[in.TrialOf]
	if source == nil || source.Group != session.Group || source.Goal != in.Goal || (in.TrialRole == nil) == (in.TrialTeam == nil) {
		return nil, errors.New("Choose a historical task / 请选择历史任务")
	}
	if p := in.TrialRole; p != nil {
		if _, ok := builtinRoles[p.Role]; !ok || !collaborationIDPattern.MatchString(p.ID) || strings.TrimSpace(p.Name) == "" || len(p.Name) > 240 || strings.TrimSpace(p.Prompt) == "" || len(p.Prompt) > 16000 {
			return nil, errors.New("Invalid trial role / 试跑角色无效")
		}
		p.Author = session.Email
		profiles[p.ID] = *p
		if p.Role == "coordinator" {
			profiles["coordinator"] = *p
		}
		return nil, nil
	}
	t := in.TrialTeam
	if strings.TrimSpace(t.Name) == "" || len(t.Name) > 360 || t.FailureRetries < 0 || t.FailureRetries > 5 || t.TaskTimeoutMinutes < 0 || t.TaskTimeoutMinutes > 1440 {
		return nil, errors.New("Invalid trial team / 试跑小队无效")
	}
	if err := s.resolveTeamMembers(t.Members, session, true); err != nil {
		return nil, err
	}
	if t.Workflow != nil {
		graph, err := t.importWorkflow(t.Workflow)
		if err != nil {
			return nil, err
		}
		t.Workflow = graph
	}
	t.ID, t.Author, t.Builtin, t.CanEdit = "trial-"+uuid(), session.Email, false, false
	return t, nil
}

func (r *collaborationRun) trialPrompt() string {
	if r.TrialProfile == "" {
		return ""
	}
	return "\nTemplate trial: assign the matching work to profile_id " + r.TrialProfile + " and evaluate its output against the goal."
}
