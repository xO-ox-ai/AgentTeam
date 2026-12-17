package control

import (
	"fmt"
	"slices"
	"strings"
)

// Keep the procedure in the versioned profile. Only the two explicit
// selection lines may appear together in a planning prompt.
func roleBrief(prompt string) string {
	first, rest, _ := strings.Cut(strings.TrimSpace(prompt), "\n")
	first = strings.TrimSpace(first)
	second, _, _ := strings.Cut(rest, "\n")
	second = strings.TrimSpace(second)
	field := func(line, zh, en string) bool {
		key, value, found := strings.Cut(strings.Replace(line, "：", ":", 1), ":")
		key = strings.TrimSpace(key)
		return found && strings.TrimSpace(value) != "" && (key == zh || strings.EqualFold(key, en))
	}
	if field(first, "适用", "Use when") && field(second, "不适用", "Avoid when") {
		return trimCollaborationText(first, 140) + " / " + trimCollaborationText(second, 97)
	}
	return trimCollaborationText(first, 180)
}

// System profiles start with a short description of their specialty.
// Preserve the first line of edited, imported and older profiles as written.
func (p roleProfile) routingBrief() string {
	if p.Author == "系统" && p.Version == 1 && p.CreatedAt.IsZero() {
		line, _, _ := strings.Cut(strings.TrimSpace(p.Prompt), "\n")
		for _, stop := range []string{"。", ". "} {
			if sentence, _, ok := strings.Cut(line, stop); ok && len(sentence) >= 30 {
				return trimCollaborationText(sentence+strings.TrimSpace(stop), 180)
			}
		}
	}
	return roleBrief(p.Prompt)
}

// The coordinator owns the ordinary thread in its scope. Other workspaces
// reuse their own most recent thread. Blind reviews,
// private materials and loans retain their original isolation rules.
func (run *collaborationRun) sharedRoles() bool {
	if !run.SingleAgent || run.Loan != nil {
		return false
	}
	if run.Office == nil {
		return true
	}
	i := len(run.History)
	return i < len(run.Office.Messages) && !run.Office.Messages[i].Private
}

func sharedRoleTask(t *collaborationTask) bool {
	return !t.Blind && !t.OfficeGuest && t.AssistantCLI == ""
}

func (run *collaborationRun) primaryRole(t *collaborationTask) bool {
	return run.sharedRoles() && sharedRoleTask(t) && run.coordinatorScope() == (officeScope{DeviceID: t.DeviceID, ProjectID: t.ProjectID})
}

func (s *Server) roleTargetLocked(run *collaborationRun, t *collaborationTask, idle bool) (*Device, error) {
	if run.primaryRole(t) && t.ThreadID == run.ThreadID {
		// Apply the coordinator's existing CWD/project reconciliation if a
		// history refresh discovered the default directory as a named project.
		return s.collaborationCoordinatorTargetLocked(run, idle)
	}
	return s.collaborationTargetLocked(run.Group, t.DeviceID, t.ProjectID, t.ThreadID, idle)
}

func (run *collaborationRun) roleThread(t *collaborationTask) (string, string) {
	if run.primaryRole(t) {
		return run.ThreadID, run.AgentProjectID
	}
	if t.InspectionPending && t.ThreadID != "" {
		return t.ThreadID, t.ResolvedProjectID
	}
	find := func(tasks []collaborationTask) (string, string) {
		for _, other := range slices.Backward(tasks) {
			if sharedRoleTask(&other) && other.DeviceID == t.DeviceID && other.ProjectID == t.ProjectID &&
				other.ThreadID != "" && (other.Status == "completed" || other.Status == "waiting" && other.RequestID == "") {
				return other.ThreadID, other.ResolvedProjectID
			}
		}
		return "", ""
	}
	if id, project := find(run.Tasks); id != "" {
		return id, project
	}
	for i, phase := range slices.Backward(run.History) {
		if run.Office != nil {
			if !run.sameOfficeMemory(i, len(run.History)) {
				continue
			}
			if phase.CoordinatorThreadID != "" && run.scopeAt(i) == (officeScope{DeviceID: t.DeviceID, ProjectID: t.ProjectID}) {
				return phase.CoordinatorThreadID, phase.AgentProjectID
			}
		}
		if id, project := find(phase.Tasks); id != "" {
			return id, project
		}
	}
	return "", ""
}

// Serial admission also protects the gap before the first thread ID arrives.
// Unknown submissions must reconcile before another role can take over.
func (run *collaborationRun) reserveSharedRole(t *collaborationTask) bool {
	if !run.sharedRoles() || !sharedRoleTask(t) {
		return true
	}
	for _, other := range run.Tasks {
		if other.Status == "running" || other.ScheduleStatus == "running" ||
			other.Status == "unknown" || other.ScheduleStatus == "unknown" {
			return false
		}
	}
	t.ThreadID, t.ResolvedProjectID = run.roleThread(t)
	t.ContinuedThreadID = ""
	return true
}

// A direct office mention skips planning. Its first worker must therefore
// bind the same thread that the coordinator will use on a later message.
func (run *collaborationRun) rememberRoleThread(index int, thread, project string) {
	if !run.SingleAgent || thread == "" || index >= 0 && !run.primaryRole(&run.Tasks[index]) {
		return
	}
	if run.ThreadID != thread {
		run.AgentProjectID = ""
	}
	run.ThreadID = thread
	if project != "" {
		run.AgentProjectID = project
	}
}

func (run *collaborationRun) applyRoleSwitch(turn *collaborationTurn, kind, taskID string) {
	if !run.sharedRoles() {
		return
	}
	role := "coordinator"
	if taskID != "" {
		t := collaborationTaskIndex(run.Tasks)[taskID]
		if t == nil || !sharedRoleTask(t) {
			return
		}
		if kind == "task" {
			turn.Input += run.roleCheckHint(t)
		}
		role = t.ProfileID
		if role == "" {
			role = t.Role
		}
	} else {
		turn.ExpectedProjectID = run.AgentProjectID
	}
	if turn.OfficeTitle != "" {
		turn.OfficeTitle = trimCollaborationText(run.Title, 100)
	}
	header := fmt.Sprintf("[Single agent · %s · %s]\nSwitch to the role defined for this turn. Keep prior facts, decisions and verified work as context. Previous roles, output formats and permissions do not carry over. Use the role procedure only where it fits the user's goal and this turn's scope, access limits and required output. Keep explicit user constraints. Do not spawn other agents or repeat completed actions.\n", role, kind)
	if kind == "plan" && run.Office == nil {
		header += "Keep roles distinct. Assign tasks to the coordinator device and project unless another workspace is necessary. The scheduler runs roles sequentially. Omit thread_id.\n"
	}
	turn.Input = header + turn.Input
}
