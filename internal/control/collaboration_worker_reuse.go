package control

import (
	"encoding/json"
	"fmt"
	"strings"
)

func collaborationSameWorker(a, b collaborationTaskSpec) bool {
	return a.DeviceID == b.DeviceID && a.ProjectID == b.ProjectID && a.Role == b.Role && a.ProfileID == b.ProfileID &&
		strings.EqualFold(strings.Join(strings.Fields(a.Title), " "), strings.Join(strings.Fields(b.Title), " "))
}

func collaborationTaskSpecs(tasks []collaborationTask) []collaborationTaskSpec {
	specs := make([]collaborationTaskSpec, 0, len(tasks))
	for _, task := range tasks {
		specs = append(specs, task.collaborationTaskSpec)
	}
	return specs
}

func collaborationPreviousWorkers(run *collaborationRun) []collaborationTask {
	if len(run.History) == 0 || run.ContinuationRequestID == "" {
		return nil
	}
	return run.History[len(run.History)-1].Tasks
}

func collaborationPreviousWorkersPrompt(run *collaborationRun) string {
	type previousWorker struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		Role      string `json:"role"`
		DeviceID  string `json:"device_id"`
		ProjectID string `json:"project_id"`
	}
	var workers []previousWorker
	for _, task := range collaborationPreviousWorkers(run) {
		if task.Status == "completed" && task.ThreadID != "" {
			workers = append(workers, previousWorker{task.ID, task.Title, task.Role, task.DeviceID, task.ProjectID})
		}
	}
	if len(workers) == 0 {
		return ""
	}
	descriptions, _ := json.Marshal(workers)
	return fmt.Sprintf("\n\n上一阶段的工位（参考资料）：\n%s\n若同一分工确实延续到本阶段，在用户要求和项目配置允许时沿用其任务 ID、名称、角色、终端和项目。AgentTeam 会核对后尝试复用原会话。新分工使用独立任务 ID。", descriptions)
}

func previousCollaborationWorker(run *collaborationRun, task collaborationTaskSpec) (*collaborationTask, bool) {
	workers := collaborationPreviousWorkers(run)
	var candidate *collaborationTask
	ambiguous := false
	for i := range workers {
		previous := &workers[i]
		if previous.Status != "completed" || !collaborationSameWorker(task, previous.collaborationTaskSpec) {
			continue
		}
		if previous.ID == task.ID {
			return previous, true
		}
		ambiguous = ambiguous || candidate != nil
		candidate = previous
	}
	if ambiguous {
		return nil, false
	}
	return candidate, false
}

func (s *Server) suggestCollaborationWorkerThreadsLocked(run *collaborationRun, proposed []collaborationTask) {
	if run.SingleAgent || len(collaborationPreviousWorkers(run)) == 0 {
		return
	}
	used := map[string]bool{threadKey(run.coordinatorScope().DeviceID, run.ThreadID): true}
	for _, task := range proposed {
		if task.ThreadID != "" {
			used[threadKey(task.DeviceID, task.ThreadID)] = true
		}
	}
	type claim struct {
		index            int
		previous         *collaborationTask
		exact, ambiguous bool
	}
	claims := make(map[string]claim)
	for i := range proposed {
		task := &proposed[i]
		if task.AssistantCLI != "" || task.ThreadID != "" {
			continue
		}
		candidate, exact := previousCollaborationWorker(run, task.collaborationTaskSpec)
		if candidate == nil || candidate.ThreadID == "" {
			continue
		}
		key := threadKey(task.DeviceID, candidate.ThreadID)
		if used[key] {
			continue
		}
		winner, claimed := claims[key]
		switch {
		case !claimed || exact && !winner.exact:
			claims[key] = claim{index: i, previous: candidate, exact: exact}
		case exact == winner.exact:
			winner.ambiguous = true
			claims[key] = winner
		}
	}
	for _, winner := range claims {
		task := &proposed[winner.index]
		previous := winner.previous
		if !winner.ambiguous && s.collaborationWorkerThreadAvailableLocked(run, task.collaborationTaskSpec, previous.ThreadID, previous.ResolvedProjectID) {
			task.ThreadID, task.ContinuedThreadID, task.ResolvedProjectID = previous.ThreadID, previous.ThreadID, previous.ResolvedProjectID
		}
	}
}

func collaborationPreviousWorkerResult(run *collaborationRun, task *collaborationTask) string {
	if task.ThreadID != "" {
		return ""
	}
	previous, exact := previousCollaborationWorker(run, task.collaborationTaskSpec)
	if previous == nil {
		return ""
	}
	if !exact {
		for _, other := range run.Tasks {
			if other.ID != task.ID && collaborationSameWorker(other.collaborationTaskSpec, task.collaborationTaskSpec) {
				return ""
			}
		}
	}
	return trimCollaborationText(previous.Result, 2000)
}

func (s *Server) collaborationWorkerThreadAvailableLocked(run *collaborationRun, task collaborationTaskSpec, threadID, resolvedProjectID string) bool {
	if threadID == "" || (task.DeviceID == run.coordinatorScope().DeviceID && threadID == run.ThreadID) {
		return false
	}
	device, err := s.collaborationTargetLocked(run.Group, task.DeviceID, task.ProjectID, threadID, true)
	if err != nil || validateCollaborationAccess(run.AccessMode, device) != nil {
		return false
	}
	thread := s.store.data.Threads[threadKey(task.DeviceID, threadID)]
	if thread == nil || thread.ActiveTurnID != "" {
		return false
	}
	for _, other := range s.store.data.Collaborations {
		if other.ID == run.ID || other.Group != run.Group {
			continue
		}
		switch other.Status {
		case "planning", "draft", "running", "summarizing", "canceling", "unknown":
		default:
			continue
		}
		if other.coordinatorScope().DeviceID == task.DeviceID && other.ThreadID == threadID {
			return false
		}
		for _, worker := range other.Tasks {
			if worker.DeviceID == task.DeviceID && worker.ThreadID == threadID {
				switch worker.Status {
				case "completed", "skipped", "canceled", "failed":
				default:
					return false
				}
			}
		}
	}
	return true
}

func (s *Server) recheckCollaborationWorkerDraftLocked(run *collaborationRun, tasks []collaborationTask) {
	references := make(map[string]int, len(tasks))
	for _, task := range tasks {
		if task.ThreadID != "" {
			references[threadKey(task.DeviceID, task.ThreadID)]++
		}
	}
	for i := range tasks {
		task := &tasks[i]
		if task.ContinuedThreadID == "" {
			continue
		}
		if references[threadKey(task.DeviceID, task.ThreadID)] > 1 ||
			!s.collaborationWorkerThreadAvailableLocked(run, task.collaborationTaskSpec, task.ContinuedThreadID, task.ResolvedProjectID) {
			task.ThreadID, task.ContinuedThreadID, task.ResolvedProjectID = "", "", ""
		}
	}
}

func collaborationKeepWorkerSuggestion(task, previous *collaborationTask) {
	if previous.ContinuedThreadID == "" || previous.ContinuedThreadID != task.ThreadID {
		return
	}
	if collaborationSameWorker(task.collaborationTaskSpec, previous.collaborationTaskSpec) {
		task.ContinuedThreadID = previous.ContinuedThreadID
		task.ResolvedProjectID = previous.ResolvedProjectID
	} else {
		task.ThreadID = ""
	}
}
