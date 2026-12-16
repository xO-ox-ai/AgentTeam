package control

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A review belongs to the owner's entire request. Worker turns (including
// peer consultations) finish independently of this human decision.
type officeReview struct {
	Revision int       `json:"revision"`
	Status   string    `json:"status"`
	At       time.Time `json:"at"`
	NextID   string    `json:"next_id,omitempty"`
}

const (
	officeCriteriaError    = "验收清单最多 5 条，每条限 240 字，不能留空或重复"
	officeCriteriaPrivate  = "验收清单仅供内部使用，向外包员工发送前请先移除清单"
	officeReviewStale      = "该交付已变更，请重新打开验收单"
	officeReviewIncomplete = "请逐项确认验收要求后再通过"
	officeReworkTarget     = "请选择原任务的一名在职内部员工接收修改要求"
)

func normalizeOfficeCriteria(checks []string) bool {
	if len(checks) > 5 {
		return false
	}
	for i, raw := range checks {
		checks[i] = strings.TrimSpace(raw)
		if checks[i] == "" || strings.ContainsAny(checks[i], "\r\n") || utf8.RuneCountInString(checks[i]) > 240 || slices.Contains(checks[:i], checks[i]) {
			return false
		}
	}
	return true
}

// Message IDs are room-local. Never accept a client-provided history index,
// task state, room identifier from a visit, or an unfinished delivery.
func (run *collaborationRun) officeDelivery(id string) int {
	for i, m := range run.Office.Messages {
		if m.RequestID != id || m.Meeting != nil || m.Canceled || i > len(run.History) {
			continue
		}
		tasks, status := run.Tasks, run.Status
		if i < len(run.History) {
			tasks, status = run.History[i].Tasks, run.History[i].Status
		}
		if status == "completed" && slices.ContainsFunc(tasks, func(t collaborationTask) bool {
			return t.OfficeFrom == "" && t.Status == "completed" && (t.Result != "" || len(t.ArtifactFiles) != 0)
		}) {
			return i
		}
	}
	return -1
}

func (m officeMessage) reviewState() officeReview {
	if m.Review == nil {
		return officeReview{Status: "pending"}
	}
	return *m.Review
}

func (s *Server) reviewOfficeDelivery(w http.ResponseWriter, r *http.Request, session browserSession) {
	var in struct {
		MessageID string   `json:"message_id"`
		Revision  int      `json:"revision"`
		Status    string   `json:"status"`
		Checked   []string `json:"checked"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.officeLocked(w, r, session)
	if run == nil {
		return
	}
	i := run.officeDelivery(in.MessageID)
	if i < 0 {
		fail(w, 409, officeReviewStale)
		return
	}
	m := run.Office.Messages[i]
	prev := m.reviewState()
	if in.Revision < 0 || in.Status != "accepted" && in.Status != "pending" {
		fail(w, 400, officeReviewStale)
		return
	}
	if in.Status == "accepted" && !slices.Equal(m.Criteria, in.Checked) {
		fail(w, 400, officeReviewIncomplete)
		return
	}
	// A lost response can be retried, but a second browser cannot overwrite
	// a newer decision or undo a revision request that has already been sent.
	if in.Status == prev.Status && (in.Revision == prev.Revision || in.Revision == prev.Revision-1) {
		writeJSON(w, 200, s.collaborationViewLocked(run))
		return
	}
	if in.Revision != prev.Revision || (prev.Status == "returned" && in.Status != "pending") {
		fail(w, 409, officeReviewStale)
		return
	}
	run.Office.Messages = slices.Clone(run.Office.Messages)
	run.Office.Messages[i].Review = &officeReview{Revision: prev.Revision + 1, Status: in.Status, At: time.Now().UTC()}
	// This is a receipt only. It must never enqueue work or reset a timer.
	if err := s.persistCollaborationLocked(run); err != nil {
		fail(w, 500, "无法保存协作")
		return
	}
	writeJSON(w, 200, s.collaborationViewLocked(run))
}

// Mark a delivery as returned atomically with the ordinary idempotent send.
// Typing or abandoning a draft has no effect on the previous delivery.
func (run *collaborationRun) returnOfficeDelivery(m officeMessage) string {
	if m.Forward == nil || len(m.Mentions) != 1 {
		return officeReworkTarget
	}
	i := run.officeDelivery(m.Forward.MessageID)
	if i < 0 {
		return officeReviewStale
	}
	prev := run.Office.Messages[i].reviewState()
	if prev.Status != "pending" || *m.ReworkRevision != prev.Revision {
		return officeReviewStale
	}
	task := run.officeSourceAt(i, m.Forward.TaskID)
	if task == nil || task.OfficeFrom != "" || task.OfficeGuest || m.Mentions[0] != task.ProfileID || !slices.Contains(run.Office.Members, task.ProfileID) {
		return officeReworkTarget
	}
	run.Office.Messages[i].Review = &officeReview{Revision: prev.Revision + 1, Status: "returned", At: m.SentAt, NextID: m.RequestID}
	return ""
}
