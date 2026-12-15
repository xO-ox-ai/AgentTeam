package control

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"agentteam/internal/l10n"
)

// A loan is a private, task-scoped collaboration owned by the lender. The
// borrower has only a guest seat and published deliveries, never a reference
// to the lender's device, project, thread, approval, receipt, or credentials.
type officeLoan struct {
	RoomID    string `json:"room_id"`
	ListingID string `json:"listing_id"`
	MemberID  string `json:"member_id"`
	RoleID    string `json:"role_id"`
	Closed    bool   `json:"closed,omitempty"`
}

type officePool struct {
	Capacity    int  `json:"capacity"`
	IdleMinutes int  `json:"idle_minutes"`
	Automatic   bool `json:"automatic"`
}

type officeListing struct {
	Mode      string `json:"mode"`
	VisitID   string `json:"visit_id,omitempty"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Active    bool   `json:"active"`
	Open      bool   `json:"open"`
	Employees int    `json:"employees"`
	Guests    int    `json:"guests"`
	// Set only on the viewer's own rooms.
	OwnID     string `json:"own_id,omitempty"`
	Revision  int    `json:"revision,omitempty"`
	CanDelete bool   `json:"can_delete,omitempty"`
}

type officeLeaseView struct {
	ID        string `json:"id"`
	ListingID string `json:"listing_id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Title     string `json:"title"`
	// The fields below are for the lender only.
	DeviceID   string                     `json:"device_id,omitempty"`
	PrivateID  string                     `json:"private_id,omitempty"`
	ThreadID   string                     `json:"thread_id,omitempty"`
	SessionID  string                     `json:"session_id,omitempty"`
	Revision   int                        `json:"revision,omitempty"`
	RecallAt   *time.Time                 `json:"recall_at,omitempty"`
	CanRecall  bool                       `json:"can_recall,omitempty"`
	WorkID     string                     `json:"work_id,omitempty"`
	Assignment string                     `json:"assignment,omitempty"`
	Preview    string                     `json:"preview,omitempty"`
	Files      []collaborationDeliverable `json:"files,omitempty"`
	Busy       bool                       `json:"busy,omitempty"`
	Unknown    bool                       `json:"unknown,omitempty"`
}

type officeExchangeView struct {
	Enabled    bool              `json:"enabled"`
	Available  int               `json:"available"`
	Online     int               `json:"online"`
	Free       map[string]int    `json:"free"`
	Pool       officePool        `json:"pool"`
	Total      int               `json:"total"`
	Reserved   int               `json:"reserved"`
	Rooms      []officeListing   `json:"rooms"`
	Incoming   []officeLeaseView `json:"incoming"`
	Outgoing   []officeLeaseView `json:"outgoing"`
	ServerTime time.Time         `json:"server_time"`
}

func (s *Server) hasOfficeLocked(group string) bool {
	for _, run := range s.store.data.Collaborations {
		if run.Group == group && run.listing() != nil && run.Loan == nil {
			return true
		}
	}
	return false
}

// This runs in the same store transaction as deleting the last real office.
// Private lending sessions can never keep the exchange enabled. Return every
// grant before removing access, including grants in other owners' rooms.
func (s *Server) closeOfficeLoansLocked(group string) map[string]*collaborationRun {
	runs := s.store.data.Collaborations
	before := make(map[string]*collaborationRun)
	stage := func(next *collaborationRun) {
		if before[next.ID] == nil {
			before[next.ID] = runs[next.ID]
		}
		next.UpdatedAt = time.Now().UTC()
		next.Revision++
		runs[next.ID] = next
	}
	for _, run := range runs {
		if run.Group != group || run.Loan == nil || run.Loan.Closed {
			continue
		}
		if s.loanStateLocked(run) == "joined" {
			room := runs[run.Loan.RoomID]
			c := room.copyWithRoster()
			c.removeOfficeMember(slices.Index(c.listing().Members, run.Loan.MemberID))
			stage(c)
		}
		c, l := *run, *run.Loan
		l.Closed = true
		c.Loan = &l
		if collaborationActive(run) || run.Status == "unknown" {
			stopOffice(&c, false)
		}
		stage(&c)
	}
	return before
}

func (s *Server) officePoolLocked(group string) (officePool, int) {
	total := 0
	for _, p := range s.visiblePoolLocked(group) {
		total += p.Capacity
	}
	pool, set := s.store.data.OfficePools[group]
	if !set {
		pool = officePool{IdleMinutes: 5, Automatic: true}
	}
	if pool.Automatic {
		pool.Capacity = (total + 1) / 2
	}
	return pool, total
}

func (s *Server) loanStateLocked(run *collaborationRun) string {
	l := run.Loan
	room := s.store.data.Collaborations[l.RoomID]
	if l.Closed || room == nil || room.listing() == nil || !room.listing().Outsourcing || room.listing().PublicID != l.ListingID || room.Group == run.Group {
		return "closed"
	}
	if !room.listing().Guests[l.MemberID] {
		return "offered"
	}
	if !slices.Contains(room.listing().Members, l.MemberID) {
		return "closed"
	}
	return "joined"
}

// Bind both admission and publication to one immutable message and recipient.
// A second message, stopped round or recalled seat invalidates this grant.
func (room *collaborationRun) guestWork(id string) (string, int) {
	if room == nil || room.listing() == nil || !room.listing().Outsourcing || !room.listing().Guests[id] || room.Status != "running" ||
		room.CancelRequested || room.listing().expired(time.Now()) ||
		!slices.Contains(room.listing().Members, id) {
		return "", -1
	}
	if room.FlowRoom != nil {
		for i, t := range room.Tasks {
			if t.OfficeGuest && t.GuestSeat == id && t.Status == "queued" && t.GuestRequest != "" {
				// Validate readiness even between start/retry and the first
				// scheduler tick, before sharing a conditional branch's brief.
				if applyCollaborationTaskWait(room, &t, collaborationTaskIndex(room.Tasks)) {
					continue
				}
				return t.GuestRequest, i
			}
		}
		return "", -1
	}
	if len(room.Office.Messages) <= len(room.History) {
		return "", -1
	}
	m := room.Office.Messages[len(room.History)]
	if !slices.Contains(m.ShareWith, id) {
		return "", -1
	}
	for i, t := range room.Tasks {
		if t.OfficeGuest && t.ProfileID == id && t.Status == "queued" {
			return hashToken(room.ID + "/" + m.RequestID + "/" + id), i
		}
	}
	return "", -1
}

func (s *Server) loanAuthorizedLocked(run *collaborationRun) bool {
	work, _ := s.store.data.Collaborations[run.Loan.RoomID].guestWork(run.Loan.MemberID)
	return work != "" && work == run.Office.SessionID && s.loanStateLocked(run) == "joined"
}

func (s *Server) loanBySeatLocked(id string) *collaborationRun {
	for _, run := range s.store.data.Collaborations {
		if run.Loan != nil && run.Loan.MemberID == id {
			return run
		}
	}
	return nil
}

func (s *Server) guestStatusLocked(room *collaborationRun, task *collaborationTask) string {
	id := task.ProfileID
	if task.GuestSeat != "" {
		id = task.GuestSeat
	}
	run := s.loanBySeatLocked(id)
	if run == nil || run.Loan.RoomID != room.ID || !s.loanAuthorizedLocked(run) {
		return "guest_pending"
	}
	if collaborationActive(run) {
		return "guest_working"
	}
	return "guest_review"
}

func (s *Server) loanReservedLocked(run *collaborationRun) bool {
	return s.loanStateLocked(run) != "closed" || collaborationActive(run) || run.Status == "unknown"
}

func (s *Server) loanCountLocked(group, device string) int {
	n := 0
	for _, run := range s.store.data.Collaborations {
		if run.Loan != nil && run.Group == group && (device == "" || run.DeviceID == device) && s.loanReservedLocked(run) {
			n++
		}
	}
	return n
}

func (s *Server) leaseViewLocked(run *collaborationRun, group string, pool officePool, now time.Time) officeLeaseView {
	l := run.Loan
	room := s.store.data.Collaborations[l.RoomID]
	v := officeLeaseView{ID: l.MemberID, Title: run.Title, ListingID: l.ListingID, Name: run.RoleProfiles[l.RoleID].Name, Status: s.loanStateLocked(run)}
	if v.Status != "closed" && room != nil {
		v.Title = room.Title
		if v.Status == "joined" {
			v.Name = room.listedProfile(l.MemberID).Name
		} else {
			if p, err := s.store.roleVersion("", l.RoleID, roleReference{l.RoleID, 1}); err == nil {
				v.Name = p.localizedDefault(room.listing().Language).Name
			}
		}
	}
	if group != run.Group {
		return v
	}
	v.PrivateID, v.DeviceID, v.SessionID, v.Revision = run.ID, run.DeviceID, run.Office.SessionID, run.Revision
	v.Busy, v.Unknown = collaborationActive(run), run.Status == "unknown"
	if len(run.Tasks) > 0 {
		v.ThreadID = run.Tasks[0].ThreadID
	}
	if v.Status != "joined" {
		return v
	}
	last := run.UpdatedAt
	for _, event := range slices.Backward(room.listing().Events) {
		if event.Member == l.MemberID && event.Kind == "joined" {
			if event.At.After(last) {
				last = event.At
			}
			break
		}
	}
	until := last.Add(time.Duration(pool.IdleMinutes) * time.Minute)
	v.RecallAt = &until
	v.CanRecall = !v.Busy && !v.Unknown && !now.Before(until)
	work, index := room.guestWork(l.MemberID)
	switch {
	case v.Unknown:
		v.Status = "unknown"
	case v.Busy:
		v.Status = "working"
	case work == "":
		v.Status = "idle"
	case work != run.Office.SessionID:
		v.Status = "requested"
	case run.Status == "completed" && len(run.Tasks) == 1 && run.Tasks[0].Status == "completed":
		v.Status = "review"
		v.Preview = run.Tasks[0].Result
		for _, d := range s.collaborationDeliverablesLocked(group, run.DeviceID, "", "", nil, run.Tasks, nil, run.UpdatedAt) {
			if d.Archive != "" {
				v.Files = append(v.Files, d)
			}
		}
	default:
		v.Status = "failed"
	}
	if work != "" {
		v.WorkID, v.Assignment = work, room.Goal
		if room.FlowRoom != nil {
			v.Assignment = room.Tasks[index].GuestBrief
		}
	}
	return v
}

// A reservation consumes one lending slot even while pending or offline. An
// executing loan already occupies a scheduler slot, so do not count it twice.
func (s *Server) officeAvailabilityLocked(group string, online map[string]bool, limit int) (map[string]int, int, int) {
	free := make(map[string]int)
	slots := s.collaborationSlotsLocked()
	connected := 0
	for _, device := range s.visiblePoolLocked(group) {
		if !online[device.DeviceID] {
			continue
		}
		connected += device.Capacity
		free[device.DeviceID] = max(0, device.Capacity-len(slots[device.DeviceID]))
	}
	for _, run := range s.store.data.Collaborations {
		if run.Group != group || run.Loan == nil || !s.loanReservedLocked(run) {
			continue
		}
		limit--
		if free[run.DeviceID] > 0 && !slices.ContainsFunc(run.Tasks, func(t collaborationTask) bool { return t.Status == "running" || t.Status == "unknown" }) {
			free[run.DeviceID]--
		}
	}
	n := 0
	for _, count := range free {
		n += count
	}
	return free, connected, max(0, min(n, limit))
}

// The toolbar only needs a number. Avoid polling the room directory or
// transferring private assignments and preview data to display a badge.
func (s *Server) pendingOfficeWorkLocked(group string) int {
	if !s.hasOfficeLocked(group) {
		return 0
	}
	count := 0
	for _, run := range s.store.data.Collaborations {
		if run.Loan == nil {
			continue
		}
		room := s.store.data.Collaborations[run.Loan.RoomID]
		if room == nil {
			continue
		}
		switch {
		case room.Group == group && s.loanStateLocked(run) == "offered":
			count++
		case run.Group == group && !collaborationActive(run):
			work, _ := room.guestWork(run.Loan.MemberID)
			if run.Status == "unknown" || work != "" && s.loanStateLocked(run) == "joined" {
				count++
			}
		}
	}
	return count
}

func (s *Server) officeExchange(w http.ResponseWriter, r *http.Request, session browserSession) {
	if r.URL.Query().Get("pending") == "1" {
		s.store.mu.Lock()
		n := s.pendingOfficeWorkLocked(session.Group)
		s.store.mu.Unlock()
		writeJSON(w, 200, map[string]int{"pending": n})
		return
	}
	online := s.onlineCollaborationDevices()
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	group := session.Group
	pool, total := s.officePoolLocked(group)
	v := officeExchangeView{Pool: pool, Total: total, ServerTime: time.Now().UTC(), Rooms: []officeListing{}, Incoming: []officeLeaseView{}, Outgoing: []officeLeaseView{}}
	v.Enabled = s.hasOfficeLocked(group)
	if !v.Enabled {
		writeJSON(w, 200, v)
		return
	}
	v.Free, v.Online, v.Available = s.officeAvailabilityLocked(group, online, pool.Capacity)
	for _, run := range s.store.data.Collaborations {
		if run.Loan != nil {
			if run.Group == group && s.loanReservedLocked(run) {
				v.Reserved++
				v.Outgoing = append(v.Outgoing, s.leaseViewLocked(run, group, pool, v.ServerTime))
			} else if room := s.store.data.Collaborations[run.Loan.RoomID]; room != nil && room.Group == group && s.loanStateLocked(run) != "closed" {
				v.Incoming = append(v.Incoming, s.leaseViewLocked(run, group, pool, v.ServerTime))
			}
			continue
		}
		o := run.listing()
		if o == nil || run.Group != group && (!o.Outsourcing || o.PublicID == "") {
			continue
		}
		card := officeListing{Mode: effectiveCollaborationTemplateID(run.TemplateID), ID: o.PublicID, Title: run.Title, Active: collaborationActive(run), Open: o.Outsourcing, Employees: len(o.Members) - 1}
		if run.FlowRoom != nil {
			card.Employees += len(run.Tasks)
		}
		if o.Outsourcing {
			card.VisitID = o.VisitID
		}
		for _, id := range o.Members {
			if o.Guests[id] {
				card.Guests++
			}
		}
		if run.Group == group {
			card.OwnID, card.Revision, card.CanDelete = run.ID, run.Revision, collaborationDeletionConflict(run) == ""
		}
		v.Rooms = append(v.Rooms, card)
	}
	slices.SortFunc(v.Rooms, func(a, b officeListing) int {
		if (a.OwnID == "") != (b.OwnID == "") {
			if a.OwnID != "" {
				return -1
			}
			return 1
		}
		if a.Active != b.Active {
			if a.Active {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
	})
	for _, list := range [][]officeLeaseView{v.Incoming, v.Outgoing} {
		slices.SortFunc(list, func(a, b officeLeaseView) int { return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID)) })
	}
	writeJSON(w, 200, v)
}

func (s *Server) saveOfficePool(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input officePool
	if !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	group := session.Group
	if !s.hasOfficeLocked(group) {
		fail(w, 409, "请先创建自己的办公室，再启用外包")
		return
	}
	_, total := s.officePoolLocked(group)
	if input.Automatic {
		input.Capacity = (total + 1) / 2
	}
	if input.Capacity < 0 || input.Capacity > total || input.IdleMinutes < 1 || input.IdleMinutes > 120 {
		fail(w, 400, "外包名额不能超过协作池容量，空闲时间应为 1 到 120 分钟")
		return
	}
	if input.Capacity < s.loanCountLocked(group, "") {
		fail(w, 409, "请先收回超出新上限的外包会话")
		return
	}
	if s.store.data.OfficePools == nil {
		s.store.data.OfficePools = make(map[string]officePool)
	}
	old, ok := s.store.data.OfficePools[group]
	s.store.data.OfficePools[group] = input
	if s.store.saveLocked() != nil {
		if ok {
			s.store.data.OfficePools[group] = old
		} else {
			delete(s.store.data.OfficePools, group)
		}
		fail(w, 500, "无法保存协作")
		return
	}
	writeJSON(w, 200, input)
}

func (s *Server) setOfficeVisibility(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		AllowVisits *bool `json:"allow_visits"`
		Open        *bool `json:"open"`
		Revision    int   `json:"revision"`
	}
	if !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	original := s.store.data.Collaborations[r.PathValue("id")]
	if original == nil || original.Group != session.Group || original.Loan != nil {
		fail(w, 404, "协作不存在")
		return
	}
	var room *collaborationRun
	if original.listing() == nil {
		c := *original
		c.FlowRoom = newFlowRoom(l10n.Language(r), false)
		room = &c
	} else {
		room = original.copyWithRoster()
	}
	if input.Open == nil && input.AllowVisits == nil || input.Revision != room.Revision {
		fail(w, 409, "协作已更新，请刷新后重试")
		return
	}
	o := room.listing()
	if input.Open != nil && o.Outsourcing != *input.Open {
		o.Outsourcing = *input.Open
		// A fresh public ID prevents withdrawn offers from coming back when reopened.
		o.PublicID = uuid()
		if !o.Outsourcing {
			for i := len(o.Members) - 1; i > 0; i-- {
				if o.Guests[o.Members[i]] {
					room.removeOfficeMember(i)
				}
			}
		}
	}
	if !o.Outsourcing || input.AllowVisits != nil && !*input.AllowVisits {
		o.VisitID = ""
	} else if input.AllowVisits != nil && *input.AllowVisits && o.VisitID == "" {
		o.VisitID = uuid()
	}
	s.saveOfficeLocked(w, room)
}

func (s *Server) offerOfficeSession(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		RequestID string `json:"request_id"`
		ListingID string `json:"listing_id"`
		DeviceID  string `json:"device_id"`
		ProjectID string `json:"project_id"`
		RoleID    string `json:"role_id"`
	}
	if !decode(w, r, &input) {
		return
	}
	if len(input.RequestID) < 8 || !collaborationIDPattern.MatchString(input.RequestID) || input.ListingID == "" {
		fail(w, 400, "请选择开放的办公室和工作角色")
		return
	}
	payload, _ := json.Marshal(input)
	fingerprint := hashToken(string(payload))
	online := s.onlineCollaborationDevices()
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	group := session.Group
	if !s.hasOfficeLocked(group) {
		fail(w, 409, "请先创建自己的办公室，再启用外包")
		return
	}
	var room *collaborationRun
	for _, run := range s.store.data.Collaborations {
		if run.Group == group && run.CreateRequestID == input.RequestID {
			if run.Loan == nil || run.CreateHash != fingerprint {
				fail(w, 409, "请求 ID 已用于不同的协作")
				return
			}
			writeJSON(w, 200, map[string]string{"id": run.Loan.MemberID})
			return
		}
		if run.Group != group && run.Loan == nil && run.listing() != nil && run.listing().Outsourcing && run.listing().PublicID == input.ListingID {
			room = run
		}
	}
	if s.store.data.DeletedCollaborationCreates[collaborationCreateKey(group, input.RequestID)] {
		fail(w, 409, "协作已更新，请刷新后重试")
		return
	}
	p, err := s.store.roleVersion("", input.RoleID, roleReference{input.RoleID, 1})
	if room == nil || err != nil || p.Role == "coordinator" || !s.store.data.RoleTemplates[input.RoleID].Builtin || len(room.listing().Members) > collaborationMaxTasks {
		fail(w, 400, "请选择开放的办公室和工作角色")
		return
	}
	if _, err = s.collaborationTargetLocked(group, input.DeviceID, input.ProjectID, "", true); err != nil {
		fail(w, 400, err.Error())
		return
	}
	pool, _ := s.officePoolLocked(group)
	free, _, available := s.officeAvailabilityLocked(group, online, pool.Capacity)
	if available == 0 || free[input.DeviceID] == 0 {
		fail(w, 409, "外包池或所选终端的可借名额不足")
		return
	}
	for _, run := range s.store.data.Collaborations {
		if run.Group == group && run.Loan != nil && run.Loan.RoomID == room.ID && run.Loan.RoleID == input.RoleID && s.loanStateLocked(run) != "closed" {
			fail(w, 409, "已向该办公室提供这个角色")
			return
		}
	}
	lang := l10n.Language(r)
	now := time.Now().UTC()
	id := uuid()
	run := &collaborationRun{ID: id, Group: group, AccountID: session.AccountID, Email: session.Email,
		Title: room.Title, TemplateID: officeTemplateID, DeviceID: input.DeviceID, ProjectID: input.ProjectID, AccessMode: collaborationTaskScoped,
		CreateRequestID: input.RequestID, CreateHash: fingerprint, CreatedAt: now, WindowStart: now, Status: "idle",
		RoleProfiles: map[string]roleProfile{p.ID: p.localizedDefault(lang)},
		Office:       &officeState{Language: lang, Minutes: 30, Members: []string{p.ID}, Messages: []officeMessage{}},
		Loan:         &officeLoan{RoomID: room.ID, ListingID: input.ListingID, MemberID: uuid(), RoleID: p.ID}}
	if err := s.saveCollaborationLocked(run); err != nil {
		delete(s.store.data.Collaborations, id)
		fail(w, 500, "无法保存协作")
		return
	}
	writeJSON(w, 202, map[string]string{"id": run.Loan.MemberID})
}
