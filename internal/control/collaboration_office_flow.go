package control

import (
	"maps"
	"net/http"
	"slices"
	"strings"
)

func newFlowRoom(lang string, open bool) *officeState {
	return &officeState{PublicID: uuid(), Outsourcing: open, Language: lang, Members: []string{"coordinator"}}
}

// Keep the exchange roster separate from the workflow's role catalog. In
// particular, a planner must never infer consent to send data off-account.
func (run *collaborationRun) listing() *officeState {
	if run == nil {
		return nil
	}
	if run.Office != nil {
		return run.Office
	}
	return run.FlowRoom
}

func (run *collaborationRun) listedProfile(id string) roleProfile {
	if run.FlowRoom != nil && run.FlowRoom.Guests[id] {
		return run.FlowRoom.Contractors[id]
	}
	return run.RoleProfiles[id]
}

func (run *collaborationRun) copyWithRoster() *collaborationRun {
	copy := *run
	o := *run.listing()
	if run.Office != nil {
		copy.Office = &o
	} else {
		copy.FlowRoom = &o
	}
	copy.Tasks = slices.Clone(run.Tasks)
	return &copy
}

func (run *collaborationRun) admitGuest(id string, p roleProfile) {
	o := run.listing()
	if slices.ContainsFunc(o.Members, func(other string) bool { return strings.EqualFold(run.listedProfile(other).Name, p.Name) }) {
		p.Name += " · " + id[:6]
	}
	if run.Office != nil {
		run.RoleProfiles = maps.Clone(run.RoleProfiles)
		run.RoleProfiles[id] = p
	} else {
		o.Contractors = maps.Clone(o.Contractors)
		if o.Contractors == nil {
			o.Contractors = map[string]roleProfile{}
		}
		o.Contractors[id] = p
	}
	o.Guests = maps.Clone(o.Guests)
	if o.Guests == nil {
		o.Guests = map[string]bool{}
	}
	o.Guests[id] = true
	o.Members = append(slices.Clone(o.Members), id)
	o.EditRevision++
	run.officeEvent("joined", id)
}

func (task *collaborationTask) inheritContract(other *collaborationTask) {
	if other.GuestSeat != "" {
		task.OfficeGuest, task.GuestSeat, task.GuestBrief, task.GuestRequest = true, other.GuestSeat, other.GuestBrief, other.GuestRequest
	}
}

func (task *collaborationTask) clearContract() {
	task.OfficeGuest, task.GuestSeat, task.GuestBrief, task.GuestRequest = false, "", "", ""
}

func (run *collaborationRun) canDelegateTask(task *collaborationTask) bool {
	return len(run.Batch) == 0 && task.ChildTeam == "" && task.Reviewers == "" && task.Schedule == nil &&
		task.AssistantCLI == "" && !task.JoinChildren && !task.Blind &&
		!slices.ContainsFunc(run.Gates, func(g collaborationGate) bool {
			return task.ID == g.SourceTaskID || task.ID == g.RepairTaskID
		})
}

// Draft edits only carry public task specs. Do not let the editor or a new
// planner response silently drop a contract or reuse it for a changed task.
func (run *collaborationRun) keepFlowAssignments(previous, next []collaborationTask) error {
	if run.FlowRoom == nil {
		return nil
	}
	byID := collaborationTaskIndex(next)
	for i := range previous {
		old := &previous[i]
		if old.GuestSeat == "" {
			continue
		}
		task := byID[old.ID]
		if task == nil || !run.canDelegateTask(task) || !sameCollaborationSpec(old.collaborationTaskSpec, task.collaborationTaskSpec) {
			return collaborationValidationIssue{Field: "tasks", Message: "请先在外包任务中取消该任务的外包，再调整任务"}
		}
		task.inheritContract(old)
	}
	return nil
}

func (s *Server) delegateFlowTask(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		Revision int    `json:"revision"`
		Seat     string `json:"seat"`
		Brief    string `json:"brief"`
	}
	if !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group || run.FlowRoom == nil || run.Loan != nil {
		fail(w, 404, "协作不存在")
		return
	}
	copy := run.copyWithRoster()
	o := copy.FlowRoom
	task := collaborationTaskIndex(copy.Tasks)[r.PathValue("task")]
	if run.Revision != input.Revision || task == nil ||
		!(run.Status == "draft" || run.Status == "failed" && (task.Status == "failed" || task.Status == "blocked")) {
		fail(w, 409, "协作已更新，请刷新后重试")
		return
	}
	if input.Seat == "" {
		task.clearContract()
	} else {
		brief := strings.TrimSpace(input.Brief)
		if !o.Outsourcing || !o.Guests[input.Seat] || !slices.Contains(o.Members, input.Seat) || brief == "" || len(brief) > 8000 {
			fail(w, 400, "请选择在场的外包员工并填写 8000 字节内的外发说明")
			return
		}
		if !run.canDelegateTask(task) {
			fail(w, 400, "仅可外包独立的一次性流程任务")
			return
		}
		if slices.ContainsFunc(copy.Tasks, func(t collaborationTask) bool {
			return t.ID != task.ID && t.GuestSeat == input.Seat && t.Status != "completed"
		}) {
			fail(w, 409, "该外包员工本轮已有任务")
			return
		}
		task.OfficeGuest, task.GuestSeat, task.GuestBrief, task.GuestRequest = true, input.Seat, brief, uuid()
		task.ThreadID, task.ResolvedProjectID, task.ContinuedThreadID = "", "", ""
	}
	if run.Status == "draft" {
		task.Status, task.Error = "queued", ""
		if len(task.Dependencies)+len(task.GateDependencies) > 0 {
			task.Status = "waiting"
		}
	}
	s.saveOfficeLocked(w, copy)
}
