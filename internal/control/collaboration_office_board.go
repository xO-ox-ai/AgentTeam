package control

import (
	"net/http"
	"slices"
	"strings"
	"time"
)

// Only the backlog is editable. Every column after dispatch is derived from
// the actual scheduler and the receipt, never from a client-provided status.
type officeCard struct {
	ID       string    `json:"id"`
	Text     string    `json:"text"`
	Due      string    `json:"due,omitempty"`
	Owner    string    `json:"owner,omitempty"`
	Archived bool      `json:"archived,omitempty"`
	Request  string    `json:"request,omitempty"`
	Created  time.Time `json:"created"`
	Revision int       `json:"revision"`
}

type officeAssignment struct {
	Card     string `json:"card,omitempty"`
	Revision int    `json:"revision,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Source   string `json:"source,omitempty"`
}

const (
	boardCollecting = "员工正在自荐，请等本次征集结束后再操作"
	boardChange     = "待办已更新或已派发，请重新打开项目看板"
	boardLimit      = "请填写待办内容和有效日期，最多保存 200 条未派发待办"
	boardOwner      = "请选择仍在岗的内部员工，或交给秘书分工"
	boardTransfer   = "请核对交接双方，先结束或核实原工作，再交给另一名在岗内部员工"
)

func (run *collaborationRun) internalSeat(id string) bool {
	return id != "" && id != "coordinator" && slices.Contains(run.Office.Members, id) && !run.Office.Guests[id]
}
func (o *officeState) cardIndex(id string) int {
	return slices.IndexFunc(o.Cards, func(c officeCard) bool { return c.ID == id })
}

// An invitation may be waiting behind other work. Lock its revision until
// the poll settles, including while the office is reconciling an unknown turn.
func (run *collaborationRun) collectingFor(card officeCard) bool {
	for i := len(run.History); i < len(run.Office.Messages); i++ {
		m := &run.Office.Messages[i]
		if m.Canceled || !m.FinishedAt.IsZero() || m.Meeting == nil || m.Meeting.Kind != "claim" {
			continue
		}
		if i == len(run.History) && (run.Status == "completed" || run.Status == "failed" || run.Status == "canceled") {
			continue
		}
		if a := m.Assignment; a != nil && a.Card == card.ID && a.Revision == card.Revision {
			return true
		}
	}
	return false
}

func (s *Server) saveOfficeCard(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		Text     string `json:"text"`
		Owner    string `json:"owner"`
		Due      string `json:"due"`
		Revision int    `json:"revision"`
		Archived bool   `json:"archived"`
	}
	if !decode(w, r, &input) {
		return
	}
	id := r.PathValue("card")
	text := strings.TrimSpace(input.Text)
	_, err := time.Parse("2006-01-02", input.Due)
	if len(id) < 8 || !collaborationIDPattern.MatchString(id) || text == "" || len(text) > 8000 || input.Due != "" && err != nil {
		fail(w, 400, boardLimit)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.officeLocked(w, r, session)
	if run == nil {
		return
	}
	o := run.Office
	i := o.cardIndex(id)
	next := officeCard{ID: id, Text: text, Due: input.Due, Owner: input.Owner, Archived: input.Archived, Revision: input.Revision + 1, Created: time.Now().UTC()}
	if i >= 0 {
		old := o.Cards[i]
		next.Created = old.Created
		if next == old {
			writeJSON(w, 200, s.collaborationViewLocked(run))
			return
		}
		if run.collectingFor(old) {
			fail(w, 409, boardCollecting)
			return
		}
		if old.Request != "" || input.Revision != old.Revision {
			fail(w, 409, boardChange)
			return
		}
	} else if input.Revision != 0 || input.Archived {
		fail(w, 409, boardChange)
		return
	}
	if !input.Archived && input.Owner != "" && !run.internalSeat(input.Owner) {
		fail(w, 409, boardOwner)
		return
	}
	if !next.Archived && (i < 0 || o.Cards[i].Archived) {
		count := 0
		for _, card := range o.Cards {
			if !card.Archived && card.Request == "" {
				count++
			}
		}
		if count >= 200 {
			fail(w, 409, boardLimit)
			return
		}
	}
	o.Cards = slices.Clone(o.Cards)
	if i < 0 {
		o.Cards = append(o.Cards, next)
	} else {
		o.Cards[i] = next
	}
	if s.persistCollaborationLocked(run) != nil {
		fail(w, 500, "无法保存协作")
		return
	}
	writeJSON(w, 200, s.collaborationViewLocked(run))
}

// A handoff sends the reviewed text only. It never resumes the departing
// employee's thread on another PC, replays tools, or silently transfers files.
func (run *collaborationRun) applyOfficeAssignment(m *officeMessage) string {
	a := m.Assignment
	if a == nil {
		if m.Meeting != nil && m.Meeting.Kind == "claim" {
			return boardChange
		}
		return ""
	}
	if m.Forward != nil || m.ReworkRevision != nil || len(m.ShareWith) != 0 || len(m.Attachments) > 0 {
		return officeMeetingConflict
	}
	if a.To != "" && (!run.internalSeat(a.To) || !slices.Contains(m.Members, a.To)) {
		return boardOwner
	}
	if a.Card != "" {
		i := run.Office.cardIndex(a.Card)
		if i < 0 || a.From != "" || a.Source != "" {
			return boardChange
		}
		card := run.Office.Cards[i]
		if card.Archived || card.Request != "" || a.Revision != card.Revision || m.Text != card.Text {
			return boardChange
		}
		if run.collectingFor(card) {
			return boardCollecting
		}
		if m.Meeting != nil {
			if m.Meeting.Kind != "claim" || a.To != "" || card.Owner != "" {
				return boardChange
			}
			return ""
		}
		if card.Owner != "" && a.To != card.Owner {
			return boardOwner
		}
		card.Request = m.RequestID
		card.Revision++
		run.Office.Cards = slices.Clone(run.Office.Cards)
		run.Office.Cards[i] = card
	} else {
		if m.Meeting != nil || a.From == "" || a.To == "" || a.From == a.To || a.From == "coordinator" || run.Office.Guests[a.From] || a.Revision != 0 || m.Scope == nil {
			return boardTransfer
		}
		if _, ok := run.RoleProfiles[a.From]; !ok {
			return boardTransfer
		}
		i := slices.IndexFunc(run.Office.Messages, func(x officeMessage) bool { return x.RequestID == a.Source })
		if i < 0 || i > len(run.History) || run.Office.Messages[i].Meeting != nil || run.Office.Messages[i].Canceled {
			return boardTransfer
		}
		tasks, status := run.Tasks, run.Status
		if i < len(run.History) {
			tasks, status = run.History[i].Tasks, run.History[i].Status
		}
		if status != "completed" && status != "failed" && status != "canceled" {
			return boardTransfer
		}
		if !slices.ContainsFunc(tasks, func(t collaborationTask) bool { return t.ProfileID == a.From && t.OfficeFrom == "" && !t.OfficeGuest }) {
			return boardTransfer
		}
		for _, other := range run.Office.Messages {
			if old := other.Assignment; old != nil && old.From == a.From && old.Source == a.Source && !other.Canceled {
				return boardChange
			}
		}
	}
	if a.To != "" {
		m.Mentions = []string{a.To}
	}
	return ""
}
