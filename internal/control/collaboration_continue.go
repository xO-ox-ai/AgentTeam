package control

import (
	"encoding/json"

	"net/http"
	"strings"
	"time"
)

type collaborationPhase struct {
	AgentProjectID       string                     `json:"agent_project_id,omitempty"`
	Status               string                     `json:"status,omitempty"`
	Error                string                     `json:"error,omitempty"`
	ReviewHistory        []reviewDelivery           `json:"review_history,omitempty"`
	Goal                 string                     `json:"goal"`
	CompletedAt          time.Time                  `json:"completed_at"`
	Tasks                []collaborationTask        `json:"tasks"`
	Gates                []collaborationGate        `json:"gates,omitempty"`
	Summary              string                     `json:"summary,omitempty"`
	CoordinatorThreadID  string                     `json:"coordinator_thread_id,omitempty"`
	SummaryArtifactFiles []ChatFile                 `json:"summary_artifact_files,omitempty"`
	Deliverables         []collaborationDeliverable `json:"deliverables,omitempty"`
	RequestID            string                     `json:"request_id,omitempty"`
	RequestHash          string                     `json:"request_hash,omitempty"`
}

func collaborationHistoryView(history []collaborationPhase) []collaborationPhase {
	if len(history) == 0 {
		return nil
	}
	view := append([]collaborationPhase{}, history...)
	for i := range view {
		phase := &view[i]
		phase.Summary, _ = inlineChartRefs(phase.Summary)
		phase.RequestID, phase.RequestHash, phase.AgentProjectID = "", "", ""
		phase.SummaryArtifactFiles = nil
		phase.Tasks = append([]collaborationTask{}, phase.Tasks...)
		for j := range phase.Tasks {
			task := &phase.Tasks[j]
			task.Result, _ = inlineChartRefs(task.Result)
			task.RequestID = ""
			task.ArtifactFiles = nil
			task.ContinuedThreadID = ""
			task.ResolvedProjectID = ""
			task.ScheduledRequestID, task.ScheduledProjectID = "", ""
			if task.NextScheduledAt != nil {
				task.NextScheduledAt, task.ScheduleStatus = nil, "stopped"
			}
			task.Attempts = append([]collaborationTaskAttempt(nil), task.Attempts...)
			for k := range task.Attempts {
				task.Attempts[k].Result, _ = inlineChartRefs(task.Attempts[k].Result)
				task.Attempts[k].RequestID = ""
				task.Attempts[k].ArtifactFiles = nil
			}
		}
	}
	return view
}

func (s *Server) continueCollaboration(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		RequestID string `json:"request_id"`
		Goal      string `json:"goal"`
		Context   string `json:"context"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Goal = strings.TrimSpace(input.Goal)
	input.Context = strings.TrimSpace(input.Context)
	if input.Goal == "" || len(input.Goal) > 8000 || len(input.Context) > 8000 ||
		len(input.RequestID) < 8 || !collaborationIDPattern.MatchString(input.RequestID) {
		fail(w, 400, "请先在协调会话中发送要继续处理的目标")
		return
	}
	id := r.PathValue("id")
	payload, _ := json.Marshal(input)
	hash := hashToken(id + "\x00" + string(payload))
	s.store.mu.Lock()
	run := s.store.data.Collaborations[id]
	if run == nil || run.Group != session.Group {
		s.store.mu.Unlock()
		fail(w, 404, "协作不存在")
		return
	}
	if s.replayedCollaborationContinuationLocked(w, run, input.RequestID, hash) {
		s.store.mu.Unlock()
		return
	}
	if run.Office != nil || run.Status != "completed" || run.ThreadID == "" {
		s.store.mu.Unlock()
		fail(w, 409, "本阶段完成且原协调会话可用时，可以继续协作")
		return
	}
	if collaborationSchedulesBusy(run) {
		s.store.mu.Unlock()
		fail(w, http.StatusConflict, "请等待定时任务结束或核对轮次状态，再继续新的协作阶段")
		return
	}
	snapshot := *run
	_, err := s.collaborationCoordinatorTargetLocked(run, true)
	s.store.mu.Unlock()
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	if !s.runtime(snapshot.DeviceID).online() {
		fail(w, 409, "协调终端离线，请等它恢复连接后重试")
		return
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run = s.store.data.Collaborations[id]
	if run == nil || run.Group != session.Group {
		fail(w, 404, "协作不存在")
		return
	}
	if s.replayedCollaborationContinuationLocked(w, run, input.RequestID, hash) {
		return
	}
	if run.Revision != snapshot.Revision {
		fail(w, 409, "协作已变更，请刷新后重试")
		return
	}
	if _, err := s.collaborationCoordinatorTargetLocked(run, true); err != nil {
		fail(w, 409, err.Error())
		return
	}
	if s.activeCollaborationsLocked(session.Group) >= collaborationMaxActiveRuns {
		fail(w, 409, "同时运行的协作已达上限，请等待其他协作结束")
		return
	}

	copy := *run
	copy.History = append(append([]collaborationPhase{}, run.History...), collaborationPhase{
		Goal: run.Goal, CompletedAt: run.UpdatedAt, Tasks: run.Tasks, Gates: run.Gates, Summary: run.Summary,
		RequestID: run.ContinuationRequestID, RequestHash: run.ContinuationHash,
		CoordinatorThreadID: run.ThreadID, AgentProjectID: run.AgentProjectID, SummaryArtifactFiles: run.SummaryArtifactFiles,
	})
	copy.TaskProfiles = nil
	copy.Goal, copy.FollowUpContext = input.Goal, input.Context
	copy.ContinuationRequestID, copy.ContinuationHash = input.RequestID, hash
	copy.Status, copy.Error, copy.Summary = "planning", "", ""
	copy.SummaryArtifactFiles = nil
	copy.CoordinatorPhase, copy.CoordinatorStatus, copy.CoordinatorRequestID = "", "", ""
	copy.DraftRequestID, copy.DraftRequestHash, copy.DraftInstruction, copy.DraftFeedback = "", "", "", ""
	copy.Started, copy.CancelRequested = false, false
	copy.ScheduleStopRequested = false
	copy.Questions = nil
	copy.WindowStart = time.Now().UTC()
	copy.DispatchCount = 0
	copy.BasedOnTeamID, copy.BasedOnTeamName = "", ""
	copy.Tasks, copy.Gates = []collaborationTask{}, nil
	if err := s.saveCollaborationLocked(&copy); err != nil {
		fail(w, 500, "无法保存续作，请重试原请求")
		return
	}
	s.wakeCollaborationScheduler()
	writeJSON(w, 202, s.collaborationViewLocked(&copy))
}

func (s *Server) replayedCollaborationContinuationLocked(w http.ResponseWriter, run *collaborationRun, requestID, hash string) bool {
	previousHash := ""
	if run.ContinuationRequestID == requestID {
		previousHash = run.ContinuationHash
	} else {
		for _, phase := range run.History {
			if phase.RequestID == requestID {
				previousHash = phase.RequestHash
				break
			}
		}
	}
	if previousHash == "" {
		return false
	}
	if previousHash != hash {
		fail(w, 409, "请求 ID 已用于其他续作内容")
	} else {
		writeJSON(w, 200, s.collaborationViewLocked(run))
	}
	return true
}
