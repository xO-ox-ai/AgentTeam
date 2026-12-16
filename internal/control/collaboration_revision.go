package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func (s *Server) reviseCollaboration(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		Revision    int                      `json:"revision"`
		RequestID   string                   `json:"request_id"`
		Instruction string                   `json:"instruction"`
		Draft       *collaborationDraftEdits `json:"draft,omitempty"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Instruction = strings.TrimSpace(input.Instruction)
	if input.Instruction == "" || len(input.Instruction) > 8000 ||
		len(input.RequestID) < 8 || !collaborationIDPattern.MatchString(input.RequestID) {
		fail(w, 400, "请输入有效的分工调整建议（最多 8000 字节）")
		return
	}
	payload, err := json.Marshal(input)
	if err != nil {
		fail(w, 400, "草案调整内容无效")
		return
	}
	hash := hashToken(string(payload))
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group {
		fail(w, 404, "协作不存在")
		return
	}
	if run.DraftRequestID == input.RequestID {
		sameRequest := run.DraftRequestHash == hash
		if run.DraftRequestHash == "" {
			sameRequest = input.Draft == nil && run.DraftInstruction == input.Instruction
		}
		if !sameRequest {
			fail(w, 409, "这条请求已用于另一项草案调整")
			return
		}
		writeJSON(w, 200, s.collaborationViewLocked(run))
		return
	}
	if run.Status != "draft" || run.Revision != input.Revision {
		fail(w, 409, "草案状态已更新，请刷新后确认当前分工")
		return
	}
	if s.activeCollaborationsLocked(session.Group) >= collaborationMaxActiveRuns {
		fail(w, 409, "同时运行的协作已达上限，请等待其他协作结束")
		return
	}
	copy := *run
	if input.Draft != nil {
		copy, err = s.prepareCollaborationDraftLocked(run, *input.Draft)
		if err != nil {
			failCollaborationValidation(w, err)
			return
		}
	}
	s.clearSettledCoordinatorLocked(&copy)
	if _, err := s.collaborationCoordinatorTargetLocked(&copy, false); err != nil {
		fail(w, 400, "无法使用协调会话。"+err.Error())
		return
	}
	copy.DraftRequestID, copy.DraftRequestHash = input.RequestID, hash
	copy.DraftInstruction, copy.DraftFeedback = input.Instruction, ""
	copy.Status, copy.Error, copy.CoordinatorStatus, copy.CoordinatorRequestID = "planning", "", "", ""
	if err := s.saveCollaborationLocked(&copy); err != nil {
		fail(w, 500, "无法保存草案调整，请重试原请求")
		return
	}
	s.wakeCollaborationScheduler()
	writeJSON(w, 202, s.collaborationViewLocked(&copy))
}

func (s *Server) clearSettledCoordinatorLocked(run *collaborationRun) {
	device := s.store.data.Devices[run.coordinatorScope().DeviceID]
	if run.ThreadID == "" || device == nil || device.Group != run.Group {
		return
	}
	thread := s.store.data.Threads[threadKey(run.coordinatorScope().DeviceID, run.ThreadID)]
	if thread == nil || thread.Group == run.Group && !thread.External && thread.ActiveTurnID == "" && collaborationThreadSettled(thread.Status) {
		run.ThreadID, run.AgentProjectID = "", ""
	}
}

func failCollaborationRevision(run *collaborationRun, message string) {
	run.Status, run.Error = "draft", ""
	run.DraftFeedback = message + "。已保留提交时的草案，可重新描述改动或手动编辑。"
}

func (s *Server) applyCollaborationRevisionLocked(run *collaborationRun, status, result, message string) {
	if status != "completed" {
		if message == "" {
			message = "协调者未完成这次调整"
		}
		failCollaborationRevision(run, message)
		return
	}
	plan, err := run.parseWorkflowPlan(result)
	if err == nil {
		s.applyTeamCLI(run, &plan)
	}
	copy := *run
	if err == nil {
		copy.Gates = newCollaborationGates(plan.Gates)
		err = s.validateCollaborationTasksLocked(&copy, plan.Tasks, false)
	}
	if err == nil {
		previous := collaborationTaskIndex(run.Tasks)
		copy.Tasks = copy.plannedTasks(plan.Tasks)
		for i := range copy.Tasks {
			task := &copy.Tasks[i]
			if old := previous[task.ID]; old != nil && task.DeviceID == old.DeviceID &&
				task.ProjectID == old.ProjectID && task.Role == old.Role && task.ProfileID == old.ProfileID {
				task.ModelSelection = old.ModelSelection
				task.Schedule = old.Schedule
				if old.ContinuedThreadID == "" || collaborationSameWorker(task.collaborationTaskSpec, old.collaborationTaskSpec) {
					task.ThreadID = old.ThreadID
					collaborationKeepWorkerSuggestion(task, old)
				}
			}
		}
		s.recheckCollaborationWorkerDraftLocked(&copy, copy.Tasks)
		err = s.validateCollaborationTasksLocked(&copy, collaborationTaskSpecs(copy.Tasks), true)
	}
	if err != nil {
		failCollaborationRevision(run, "协调者返回的分工草案无法应用")
		return
	}
	if err := copy.keepFlowAssignments(run.Tasks, copy.Tasks); err != nil {
		failCollaborationRevision(run, err.Error())
		return
	}
	run.Tasks = copy.Tasks
	run.Gates = copy.Gates
	run.DraftFeedback = fmt.Sprintf("已更新分工，共 %d 项任务。可以继续调整，或确认开始协作。", len(plan.Tasks))
}

func collaborationRevisionPrompt(run *collaborationRun) string {
	if run.DraftInstruction == "" {
		return ""
	}
	tasks := make([]collaborationTaskSpec, 0, len(run.Tasks))
	for _, task := range run.Tasks {
		spec := task.collaborationTaskSpec
		spec.ModelSelection, spec.ThreadID, spec.Schedule = nil, "", nil
		tasks = append(tasks, spec)
	}
	current, _ := json.Marshal(collaborationPlan{Tasks: tasks, Gates: collaborationGateSpecs(run.Gates)})
	return fmt.Sprintf("\n\n当前已保存的草案：\n%s\n\n用户对分工的最新调整：\n%s\n\n将这条消息视为对当前草案的补充，结合协调会话之前的讨论继续处理。按调整后的方案返回完整任务列表，保留未要求变更的分工及任务 ID，核对受影响的角色和依赖。相关任务的验收说明要反映新的交付物、检查和通过条件。对取消的产物同时删除失去用途的工位、依赖和判定，检查保留的工位仍能取得所需输入，按最新要求直接交付。", current, run.DraftInstruction)
}
