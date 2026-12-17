package control

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

func collaborationActions(run *collaborationRun) []string {
	switch run.Status {
	case "planning", "running", "summarizing":
		return []string{"cancel"}
	case "draft":
		if len(run.Tasks) == 0 && run.Error != "" {
			return []string{"retry", "cancel"}
		}
		return []string{"cancel"}
	case "failed":
		if run.Office != nil {
			return nil
		}
		for _, task := range run.Tasks {
			if task.Status != "completed" && task.Status != "skipped" {
				return []string{"edit", "retry"}
			}
		}
		return []string{"retry"}
	case "unknown":
		return []string{"reconcile"}
	case "completed":
		var actions []string
		if !run.ScheduleStopRequested && collaborationSchedulesArmed(run) {
			actions = append(actions, "stop_schedules")
		}
		if slices.ContainsFunc(run.Tasks, func(task collaborationTask) bool { return task.ScheduleStatus == "unknown" }) {
			actions = append(actions, "reconcile")
		}
		return actions
	default:
		return nil
	}
}

func collaborationCreateKey(group, requestID string) string {
	return hashToken(group + "/" + requestID)
}

func (s *Server) deleteCollaboration(w http.ResponseWriter, r *http.Request, session browserSession) {
	id := r.PathValue("id")
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[id]
	if run == nil || run.Group != session.Group {
		fail(w, http.StatusNotFound, "协作不存在")
		return
	}
	if run.Loan != nil && s.loanStateLocked(run) != "closed" {
		fail(w, 409, "请先收回外包会话")
		return
	}
	if reason := collaborationDeletionConflict(run); reason != "" {
		fail(w, http.StatusConflict, reason)
		return
	}
	delete(s.store.data.Collaborations, id)
	var linked map[string]*collaborationRun
	if run.listing() != nil && run.Loan == nil && !s.hasOfficeLocked(run.Group) {
		linked = s.closeOfficeLoansLocked(run.Group)
	}
	var createKey string
	if run.CreateRequestID != "" {
		createKey = collaborationCreateKey(run.Group, run.CreateRequestID)
		if s.store.data.DeletedCollaborationCreates == nil {
			s.store.data.DeletedCollaborationCreates = make(map[string]bool)
		}
		s.store.data.DeletedCollaborationCreates[createKey] = true
	}
	if err := s.store.saveLocked(); err != nil {
		s.store.data.Collaborations[id] = run
		for key, previous := range linked {
			s.store.data.Collaborations[key] = previous
		}
		delete(s.store.data.DeletedCollaborationCreates, createKey)
		fail(w, http.StatusInternalServerError, "删除协作记录失败，请刷新后重试")
		return
	}
	if run.listing() != nil {
		s.wakeCollaborationScheduler()
	}
	if err := os.RemoveAll(s.archiveDirectory(run.Group, run.ID)); err != nil {
		fail(w, 500, "记录已删除，但归档清理失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func collaborationDeletionConflict(run *collaborationRun) string {
	const running = "协作仍在进行。请等待完成，或停止协作后再删除记录。"
	const uncertain = "有执行状态待确认。请先核对执行状态，再删除协作记录。"
	switch run.Status {
	case "unknown":
		return uncertain
	case "canceling":
		return "协作正在停止，请等终端确认后再删除记录。"
	case "planning", "running", "summarizing":
		return running
	}
	if run.CoordinatorRequestID != "" {
		return uncertain
	}
	for _, task := range run.Tasks {
		switch task.ScheduleStatus {
		case "unknown":
			return uncertain
		case "running":
			return "有定时任务仍在执行。请等待完成，或先停止定时任务。"
		}
		switch task.Status {
		case "unknown":
			return uncertain
		case "running", "approval":
			return running
		}
	}
	return ""
}

func (s *Server) collaborationAction(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		Action         string          `json:"action"`
		OfficeSession  string          `json:"office_session,omitempty"`
		Revision       int             `json:"revision"`
		DeviceID       string          `json:"device_id,omitempty"`
		ProjectID      string          `json:"project_id,omitempty"`
		ThreadID       string          `json:"thread_id,omitempty"`
		ModelSelection json.RawMessage `json:"model_selection,omitempty"`
	}
	if !decode(w, r, &input) {
		return
	}
	id := r.PathValue("id")
	s.store.mu.Lock()
	run := s.store.data.Collaborations[id]
	if run == nil || run.Group != session.Group {
		s.store.mu.Unlock()
		fail(w, 404, "协作不存在")
		return
	}
	if input.Action == "cancel" && run.CancelRequested {
		view := s.collaborationViewLocked(run)
		s.store.mu.Unlock()
		writeJSON(w, 200, view)
		return
	}
	if !slices.Contains(collaborationActions(run), input.Action) || input.Action == "edit" ||
		input.Action != "cancel" && input.Revision != run.Revision ||
		input.Action == "cancel" && run.Office != nil && input.OfficeSession != run.Office.SessionID {
		s.store.mu.Unlock()
		fail(w, 409, "协作状态已更新，请刷新后查看当前可用操作")
		return
	}
	copy := *run
	copy.Tasks = append([]collaborationTask{}, run.Tasks...)
	if input.Action == "reconcile" {
		s.store.mu.Unlock()
		s.reconcileCollaboration(w, r, session, &copy)
		return
	}
	switch input.Action {
	case "stop_schedules":
		stopCollaborationSchedules(&copy)
	case "cancel":
		if copy.Office != nil {
			stopOffice(&copy, false)
			break
		}
		copy.CancelRequested = true
		stopCollaborationSchedules(&copy)
		for i := range copy.Tasks {
			task := &copy.Tasks[i]
			switch task.Status {
			case "queued", "waiting", "blocked", "needs_answer", "awaiting_signature":
				task.Status, task.Error = "canceled", ""
			}
		}
		settleCollaborationCancel(&copy)
	case "retry":
		if input.DeviceID != "" {
			if _, err := s.collaborationTargetLocked(run.Group, input.DeviceID, input.ProjectID, input.ThreadID, true); err != nil {
				s.store.mu.Unlock()
				fail(w, 409, err.Error())
				return
			}
			for _, task := range run.Tasks {
				if !run.SingleAgent && input.ThreadID != "" && task.DeviceID == input.DeviceID && task.ThreadID == input.ThreadID {
					s.store.mu.Unlock()
					fail(w, 409, "协调与执行须使用不同的会话，请为协调选择新会话")
					return
				}
			}
			copy.DeviceID, copy.ProjectID, copy.ThreadID = input.DeviceID, input.ProjectID, input.ThreadID
			copy.AgentProjectID = ""
		}
		if input.DeviceID != "" || len(input.ModelSelection) != 0 {
			copy.ModelSelection = nil
			if len(input.ModelSelection) != 0 && json.Unmarshal(input.ModelSelection, &copy.ModelSelection) != nil {
				s.store.mu.Unlock()
				fail(w, 400, "模型选择格式无效")
				return
			}
		}
		if copy.FixedTeam != nil {
			copy.ModelSelection = copy.ModelConfig.forRole("coordinator")
		}
		if d := s.store.data.Devices[copy.DeviceID]; d != nil {
			if err := validateCollaborationModel(d, copy.ModelSelection); err != nil {
				s.store.mu.Unlock()
				fail(w, 400, err.Error())
				return
			}
		}
		if err := s.prepareCollaborationRetryLocked(&copy); err != nil {
			s.store.mu.Unlock()
			fail(w, 409, err.Error())
			return
		}
	}
	err := s.saveCollaborationLocked(&copy)
	view := s.collaborationViewLocked(&copy)
	s.store.mu.Unlock()
	if err != nil {
		fail(w, 500, "无法保存协作操作，请刷新查看当前状态后再试")
		return
	}
	writeJSON(w, 200, view)
}

func settleCollaborationCancel(run *collaborationRun) {
	pending := run.CoordinatorRequestID != "" && run.CoordinatorStatus != "unknown"
	unknown := run.CoordinatorRequestID != "" && run.CoordinatorStatus == "unknown"
	for _, task := range run.Tasks {
		pending = pending || task.Status == "running"
		unknown = unknown || task.Status == "unknown"
	}
	switch {
	case pending:
		run.Status, run.Error = "canceling", ""
	case unknown:
		run.Status, run.Error = "unknown", "已停止派发，仍有轮次待确认。终端恢复后，点击核对进度"
	default:
		run.Status, run.Error = "canceled", ""
	}
}

func collaborationThreadSettled(status string) bool {
	return status == "failed" || status == "interrupted"
}

func (s *Server) collaborationRetryThreadLocked(deviceID, id string) string {
	t := s.store.data.Threads[threadKey(deviceID, id)]
	if t == nil || t.External || t.Status != "idle" || t.ActiveTurnID != "" {
		return ""
	}
	return id
}

func (s *Server) prepareCollaborationRetryLocked(run *collaborationRun) error {
	if s.activeCollaborationsLocked(run.Group) >= collaborationMaxActiveRuns {
		return errors.New("同时运行的协作已达上限，请等待其他协作结束")
	}
	run.ThreadID = s.collaborationRetryThreadLocked(run.DeviceID, run.ThreadID)
	if run.ThreadID == "" {
		run.AgentProjectID = ""
	}
	if _, err := s.collaborationCoordinatorTargetLocked(run, false); err != nil {
		return err
	}
	for i := range run.Tasks {
		task := &run.Tasks[i]
		if task.Status == "completed" || task.Status == "skipped" {
			continue
		}
		if task.Status == "unknown" || task.Status == "running" {
			return errors.New("尚有轮次待确认，请先核对进度")
		}
		if task.GuestSeat != "" && (run.FlowRoom == nil || !slices.Contains(run.FlowRoom.Members, task.GuestSeat)) {
			return errors.New("请在外包区重新分配未完成的外包任务")
		}
		task.ThreadID = s.collaborationRetryThreadLocked(task.DeviceID, task.ThreadID)
		if _, err := s.collaborationTargetLocked(run.Group, task.DeviceID, task.ProjectID, task.ThreadID, false); err != nil {
			return err
		}
		archiveCollaborationAttempt(task)
		attempts := task.Attempts
		old := *task
		*task = newCollaborationTasks([]collaborationTaskSpec{task.collaborationTaskSpec})[0]
		if old.GuestSeat != "" {
			task.inheritContract(&old)
			task.GuestRequest = uuid()
		}
		task.BatchIndex, task.Blind, task.JoinChildren = old.BatchIndex, old.Blind, old.JoinChildren
		task.Attempts = attempts
		if run.Started && !run.ScheduleStopRequested {
			if err := armCollaborationSchedules(run.Tasks[i:i+1], time.Now().UTC()); err != nil {
				return err
			}
		}
	}
	run.Error, run.CoordinatorStatus, run.CoordinatorRequestID = "", "", ""
	run.Status = "running"
	if len(run.Tasks) == 0 {
		run.Status = "planning"
	}
	return nil
}

func (s *Server) reconcileCollaboration(w http.ResponseWriter, r *http.Request, session browserSession, run *collaborationRun) {
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	s.reconcileCollaborationSchedules(ctx, run)
	var unresolved bool
	for i := range run.Tasks {
		task := &run.Tasks[i]
		if task.Status != "unknown" {
			continue
		}
		if task.AssistantCLI != "" {
			unresolved = true
			continue
		}
		status, result := s.readCollaborationAttempt(ctx, session.Group, task.DeviceID, task.ThreadID, task.RequestID)
		if status == "unknown" {
			unresolved = true
			continue
		}
		task.Status, task.Error, task.Result = status, "", trimCollaborationText(result, run.resultLimit())
		s.store.mu.Lock()
		thread := s.store.data.Threads[threadKey(task.DeviceID, task.ThreadID)]
		change, resume := run.completeRoleActions(task, thread, nil)
		s.store.mu.Unlock()
		if resume {
			continue
		}
		s.applyDeliveryStatus(run, task)
		if task.Status == "completed" && change != nil {
			task.PlanChange = change
		}
		if run.Office != nil {
			s.store.mu.Lock()
			s.finishOfficeTaskLocked(run, i)
			s.store.mu.Unlock()
		}
		if status == "failed" {
			task.Error = "已确认原轮次结束。点击重试继续未完成任务"
		}
	}
	if run.CoordinatorRequestID != "" {
		status, result := s.readCollaborationAttempt(ctx, session.Group, run.coordinatorScope().DeviceID, run.ThreadID, run.CoordinatorRequestID)
		if status == "unknown" {
			unresolved = true
		} else {
			run.CoordinatorRequestID = ""
			run.CoordinatorStatus = status
			if !run.CancelRequested {
				phase := run.CoordinatorPhase
				if phase == "" {
					phase = "plan"
					if len(run.Tasks) > 0 {
						phase = "summary"
					}
				}
				s.store.mu.Lock()
				s.applyCollaborationCoordinatorResultLocked(run, phase, status, result, "已确认协调会话轮次结束，点击重试")
				s.store.mu.Unlock()
			}
		}
	}
	if unresolved {
		run.Status = "unknown"
		run.Error = "仍有终端轮次待确认。请打开相关会话核对是否正在执行，终端恢复后再核对进度"
	} else if run.CancelRequested {
		settleCollaborationCancel(run)
	} else if run.Status == "unknown" && run.Office != nil {
		if len(run.Tasks) == 0 {
			run.Status, run.Error = "failed", "协调终端有上一次执行的状态待确认"
		} else {
			run.Status, run.Error = "running", ""
		}
	} else if run.Status == "unknown" {
		run.Status, run.Error = "failed", "已结束核对。点击重试继续未完成任务"
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	current := s.store.data.Collaborations[run.ID]
	if current == nil || current.Group != session.Group || current.Revision != run.Revision {
		fail(w, 409, "协作状态已更新，请刷新后再核对")
		return
	}
	if err := s.saveCollaborationLocked(run); err != nil {
		fail(w, 500, "无法保存核对结果，请稍后再试")
		return
	}
	if run.Status == "completed" || run.Office != nil {
		s.wakeCollaborationScheduler()
	}
	writeJSON(w, 200, s.collaborationViewLocked(run))
}

// Only an exact turn result resolves an uncertain submission. A missing receipt
// proves no submission because the receipt is stored before the executor call.
func (s *Server) readCollaborationAttempt(ctx context.Context, group, deviceID, threadID, requestID string) (string, string) {
	s.store.mu.Lock()
	req, exists := s.store.data.Requests[group+"/"+requestID]
	s.store.mu.Unlock()
	if !exists {
		return "failed", ""
	}
	if req.ThreadID != threadKey(deviceID, threadID) {
		return "unknown", ""
	}
	if req.Status == "rejected" || req.TurnStatus == "failed" || req.TurnStatus == "interrupted" {
		return "failed", ""
	}
	turn := collaborationTurn{Group: group, DeviceID: deviceID, RequestID: requestID}
	cached, _, answer := s.observeCollaborationTurn(turn, threadID)
	if cached.TurnStatus == "completed" && answer != "" {
		return "completed", answer
	}
	if req.TurnID == "" {
		return "unknown", ""
	}
	d, ok := s.device(group, deviceID)
	if !ok || !collaborationDeviceSupported(&d) {
		return "unknown", ""
	}
	if _, ok := s.thread(group, deviceID, threadID); !ok {
		return "unknown", ""
	}
	native, err := s.readNative(ctx, d, threadID)
	if err != nil {
		return "unknown", ""
	}
	for _, candidate := range native.Turns {
		if candidate.ID != req.TurnID {
			continue
		}
		switch candidate.Status {
		case "failed", "interrupted":
			return "failed", ""
		case "completed":
			for i := len(candidate.Items) - 1; i >= 0; i-- {
				item := candidate.Items[i]
				if item.Type == "agentMessage" && strings.TrimSpace(item.Text) != "" {
					return "completed", strings.TrimSpace(item.Text)
				}
			}
			return "failed", ""
		}
	}
	return "unknown", ""
}
