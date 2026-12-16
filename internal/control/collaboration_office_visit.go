package control

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A visitor receives only the chat surface. Construct a fresh allowlisted
// projection: the ordinary owner view carries private thread and device IDs,
// prompts, approvals, attachment paths and model choices.
func (s *Server) visitRoomLocked(session browserSession, visit string) *collaborationRun {
	if visit == "" || !s.hasOfficeLocked(session.Group) {
		return nil
	}
	for _, room := range s.store.data.Collaborations {
		if room.Loan == nil && room.Group != session.Group && room.listing() != nil && room.listing().Outsourcing && room.listing().VisitID == visit {
			return room
		}
	}
	return nil
}

func visitKey(visit, id string) string {
	if id == "" || id == "coordinator" {
		return id
	}
	return hashToken(visit + "/" + id)
}

// Redact both chat and the corresponding media route. Preserve the phase
// positions so public results cannot become associated with a private goal.
func (s *Server) officeVisitViewLocked(room *collaborationRun) collaborationRun {
	// A later answer can refer to data read earlier in the same session.
	// Removing a grant cannot make that history safe for other accounts.
	if room.ConnectionContext || len(room.ConnectionIDs) > 0 {
		src := room.listing()
		view := collaborationRun{Status: room.Status, RoleProfiles: room.RoleProfiles}
		if src == nil {
			return view
		}
		o := &officeState{Minutes: src.Minutes, TimerDisabled: src.TimerDisabled, Deadline: src.Deadline,
			TimedOut: src.TimedOut, Guests: src.Guests, Members: src.Members, Contractors: src.Contractors}
		if room.Office != nil {
			view.Office = o
		} else {
			view.FlowRoom = o
		}
		return view
	}
	view := s.collaborationViewLocked(room)
	if view.Office == nil {
		return view
	}
	for i, m := range view.Office.Messages {
		if !m.Private {
			continue
		}
		view.Office.Messages[i] = officeMessage{
			officeInput: officeInput{Text: "🔒"}, SentAt: m.SentAt, FinishedAt: m.FinishedAt, TimedOut: m.TimedOut, Canceled: m.Canceled,
		}
		if i < len(view.History) {
			history := &view.History[i]
			history.Goal, history.Summary, history.Tasks, history.Deliverables = "", "", nil, nil
		} else if i == len(view.History) {
			view.Goal, view.Summary, view.Tasks, view.Deliverables = "", "", nil, nil
		}
	}
	return view
}

func (s *Server) visitOffice(w http.ResponseWriter, r *http.Request, session browserSession) {
	visit := r.PathValue("visit")
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	room := s.visitRoomLocked(session, visit)
	if room == nil {
		fail(w, 404, "该办公室已关闭参观或不再可用")
		return
	}
	current := s.officeVisitViewLocked(room)
	src := current.listing()
	o := &officeState{Minutes: src.Minutes, TimerDisabled: src.TimerDisabled, Deadline: src.Deadline, TimedOut: src.TimedOut, ServerTime: time.Now().UTC(), Guests: map[string]bool{}, Messages: []officeMessage{}}
	view := collaborationRun{ID: visit, Title: room.Title, Status: room.Status, TemplateID: officeTemplateID, Office: o,
		RoleProfiles: map[string]roleProfile{}, UpdatedAt: room.UpdatedAt, Summary: current.Summary}
	mask := func(id string) string { return visitKey(visit, id) }
	for id, p := range current.RoleProfiles {
		if room.FlowRoom != nil && id != "coordinator" && !slices.ContainsFunc(current.Tasks, func(t collaborationTask) bool { return t.ProfileID == id || t.Role == id }) {
			continue
		}
		style := p.Role
		if entry, ok := s.store.data.RoleTemplates[p.ID]; ok && entry.Builtin {
			style = p.ID
		}
		view.RoleProfiles[mask(id)] = roleProfile{roleReference: roleReference{ID: style}, Role: p.Role, Name: p.Name}
		if src.Guests[id] {
			o.Guests[mask(id)] = true
		}
	}
	for _, id := range src.Members {
		o.Members = append(o.Members, mask(id))
	}
	for i, m := range src.Messages {
		visible := officeInput{RequestID: "msg-" + strconv.Itoa(i), Text: m.Text}
		if m.Meeting != nil {
			visible.Meeting = &officeMeeting{Kind: m.Meeting.Kind}
			for _, seat := range m.Meeting.Participants {
				visible.Meeting.Participants = append(visible.Meeting.Participants, mask(seat))
			}
		}
		o.Messages = append(o.Messages, officeMessage{officeInput: visible,
			SentAt: m.SentAt, FinishedAt: m.FinishedAt, TimedOut: m.TimedOut, Canceled: m.Canceled})
	}
	for _, event := range src.Events {
		o.Events = append(o.Events, officeEvent{Member: mask(event.Member), Name: event.Name, Kind: event.Kind, At: event.At, Recipient: event.Recipient})
	}
	tasks := func(in []collaborationTask) []collaborationTask {
		var out []collaborationTask
		for _, task := range in {
			text, _ := collaborationArtifactRefs(task.Result)
			entry := collaborationTask{
				collaborationTaskSpec: collaborationTaskSpec{ID: mask(task.ID), ProfileID: mask(task.ProfileID), Title: task.Title, Detail: task.Detail, Role: task.Role},
				Status:                task.Status, Result: text, OfficeAskedAt: task.OfficeAskedAt, OfficeFinishedAt: task.OfficeFinishedAt,
				OfficeFrom: mask(task.OfficeFrom), OfficeProgress: task.OfficeProgress,
				OfficeResponse: task.OfficeResponse, OfficeChoice: task.OfficeChoice,
			}
			if room.FlowRoom != nil {
				entry.Detail = ""
				entry.GuestSeat = mask(task.GuestSeat)
				entry.OfficeGuest = task.OfficeGuest
				entry.Dependencies = []string{}
				for _, id := range task.Dependencies {
					entry.Dependencies = append(entry.Dependencies, mask(id))
				}
				for _, dep := range task.GateDependencies {
					entry.GateDependencies = append(entry.GateDependencies, collaborationGateDependency{GateID: mask(dep.GateID), Outcome: dep.Outcome})
				}
			}
			out = append(out, entry)
		}
		return out
	}
	media := func(in []collaborationDeliverable) []collaborationDeliverable {
		var out []collaborationDeliverable
		for _, d := range in {
			if !visitableMedia(d) {
				continue
			}
			id := mask(d.Archive)
			out = append(out, collaborationDeliverable{
				ChatFile: ChatFile{ID: id, Name: d.Name, MIME: d.MIME}, TaskID: mask(d.TaskID), TaskTitle: d.TaskTitle, UpdatedAt: d.UpdatedAt,
				PreviewURL: "/api/office-exchange/visits/" + visit + "/media/" + id,
			})
		}
		return out
	}
	view.Tasks, view.Deliverables = tasks(current.Tasks), media(current.Deliverables)
	if room.FlowRoom != nil {
		view.Office, view.FlowRoom = nil, o
		view.Goal, view.TemplateID, view.DraftPhase, view.CoordinatorStatus = current.Goal, defaultCollaborationTemplateID, current.DraftPhase, current.CoordinatorStatus
		o.Contractors = map[string]roleProfile{}
		for id, p := range src.Contractors {
			o.Contractors[mask(id)] = roleProfile{Role: p.Role, Name: p.Name}
		}
		for _, g := range current.Gates {
			view.Gates = append(view.Gates, collaborationGate{collaborationGateSpec: collaborationGateSpec{ID: mask(g.ID), Title: g.Title, Kind: g.Kind, SourceTaskID: mask(g.SourceTaskID), RepairTaskID: mask(g.RepairTaskID), MaxAttempts: g.MaxAttempts}, Status: g.Status, Outcome: g.Outcome})
		}
	}
	for _, phase := range current.History {
		view.History = append(view.History, collaborationPhase{Tasks: tasks(phase.Tasks), Deliverables: media(phase.Deliverables), Summary: phase.Summary, Status: phase.Status, CompletedAt: phase.CompletedAt})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, view)
}

func visitableMedia(d collaborationDeliverable) bool {
	return d.TaskID != "" && d.Archive != "" && d.PreviewURL != "" && (strings.HasPrefix(d.MIME, "image/") || strings.HasPrefix(d.MIME, "video/"))
}

func (s *Server) visitOfficeMedia(w http.ResponseWriter, r *http.Request, session browserSession) {
	visit, key := r.PathValue("visit"), r.PathValue("key")
	s.store.mu.Lock()
	room := s.visitRoomLocked(session, visit)
	var archive, name string
	if room != nil {
		find := func(files []collaborationDeliverable) {
			for _, d := range files {
				if visitableMedia(d) && visitKey(visit, d.Archive) == key {
					if id, ok := strings.CutPrefix(d.Archive, room.ID+"/artifacts/"); ok && validImageID(id) {
						archive, name = id, d.Name
					}
					return
				}
			}
		}
		view := s.officeVisitViewLocked(room)
		find(view.Deliverables)
		for _, phase := range view.History {
			if archive != "" {
				break
			}
			find(phase.Deliverables)
		}
	}
	s.store.mu.Unlock()
	if archive == "" || r.URL.Query().Has("download") {
		fail(w, 404, "产出文件不存在")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	s.serveCollaborationArchive(w, r, room.Group, room.ID, archive, name)
}
