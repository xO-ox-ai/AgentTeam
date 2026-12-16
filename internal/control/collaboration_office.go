package control

import (
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"agentteam/internal/l10n"
)

// Messages and their recipient snapshots are append-only. History[i] records
// the work for Messages[i]. The first unarchived message owns the live tasks.
type officeState struct {
	Pins          []officeFolio          `json:"pins,omitempty"`
	Cards         []officeCard           `json:"cards,omitempty"`
	WorkScopes    map[string]officeScope `json:"work_scopes,omitempty"`
	Contractors   map[string]roleProfile `json:"contractors,omitempty"`
	VisitID       string                 `json:"visit_id,omitempty"`
	PublicID      string                 `json:"public_id,omitempty"`
	Outsourcing   bool                   `json:"outsourcing"`
	Guests        map[string]bool        `json:"guests,omitempty"`
	Events        []officeEvent          `json:"events,omitempty"`
	ServerTime    time.Time              `json:"server_time,omitzero"`
	EditRevision  int                    `json:"edit_revision"`
	Language      string                 `json:"language"`
	Members       []string               `json:"members"`
	Messages      []officeMessage        `json:"messages"`
	Minutes       int                    `json:"minutes"`
	SessionID     string                 `json:"session_id,omitempty"`
	TimerRevision int                    `json:"timer_revision"`
	TimerDisabled bool                   `json:"timer_disabled,omitempty"`
	Deadline      *time.Time             `json:"deadline,omitempty"`
	TimedOut      bool                   `json:"timed_out,omitempty"`
}

type officeInput struct {
	Assignment     *officeAssignment `json:"assignment,omitempty"`
	Meeting        *officeMeeting    `json:"meeting,omitempty"`
	ScopeTags      []string          `json:"scope_tags,omitempty"`
	Scope          *officeScope      `json:"scope,omitempty"`
	Focus          string            `json:"focus,omitempty"`
	Criteria       []string          `json:"criteria,omitempty"`
	ReworkRevision *int              `json:"rework_revision,omitempty"`
	RequestID      string            `json:"request_id"`
	Text           string            `json:"text"`
	Forward        *officeForward    `json:"forward,omitempty"`
	ShareWith      []string          `json:"share_with,omitempty"`
}

// Preserve the name used at the time of a notice, even after a rename or rehire.
type officeEvent struct {
	Kind      string          `json:"kind"`
	Member    string          `json:"member"`
	Name      string          `json:"name"`
	At        time.Time       `json:"at"`
	Recipient string          `json:"recipient,omitempty"`
	Handoffs  []officeForward `json:"handoffs,omitempty"`
}

func (run *collaborationRun) officeEvent(kind, member string) {
	o := run.listing()
	event := officeEvent{Kind: kind, Member: member, Name: run.listedProfile(member).Name, At: time.Now().UTC()}
	if kind == "handoff" {
		event.Recipient = run.RoleProfiles["coordinator"].Name
		for i, m := range o.Messages {
			if i > len(run.History) {
				break
			}
			if run.officeSourceAt(i, member) != nil {
				event.Handoffs = append(event.Handoffs, officeForward{MessageID: m.RequestID, TaskID: member})
			}
		}
	}
	o.Events = append(slices.Clone(o.Events), event)
}

type officeForward struct {
	MessageID string `json:"message_id"`
	TaskID    string `json:"task_id"`
	FileID    string `json:"file_id"`
}

type officeMessage struct {
	Meters           []officeMeter          `json:"meters,omitempty"`
	Private          bool                   `json:"private,omitempty"`
	References       []officeFolio          `json:"references,omitempty"`
	Attachments      []officeAttachment     `json:"attachments,omitempty"`
	Review           *officeReview          `json:"review,omitempty"`
	TeamReference    string                 `json:"team_reference,omitempty"`
	Suggestions      []officeHireSuggestion `json:"suggestions,omitempty"`
	OriginalProfiles map[string]roleProfile `json:"original_profiles,omitempty"`
	officeInput
	SentAt     time.Time `json:"sent_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
	TimedOut   bool      `json:"timed_out,omitempty"`
	Members    []string  `json:"members"`
	Mentions   []string  `json:"mentions,omitempty"`
	FileName   string    `json:"file_name,omitempty"`
	Canceled   bool      `json:"canceled,omitempty"`
}

func (s *Server) officeLocked(w http.ResponseWriter, r *http.Request, session browserSession) *collaborationRun {
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group || run.Office == nil || run.Loan != nil {
		fail(w, 404, "协作不存在")
		return nil
	}
	copy := *run
	office := *run.Office
	copy.Office = &office
	return &copy
}

func (s *Server) saveOfficeLocked(w http.ResponseWriter, run *collaborationRun) bool {
	if err := s.saveCollaborationLocked(run); err != nil {
		fail(w, 500, "无法保存协作")
		return false
	}
	s.wakeCollaborationScheduler()
	writeJSON(w, 202, s.collaborationViewLocked(run))
	return true
}

func (s *Server) addOfficeMember(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		roleReference
		Tags  []string     `json:"tags,omitempty"`
		Scope *officeScope `json:"scope,omitempty"`
	}
	if !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.officeLocked(w, r, session)
	if run == nil {
		return
	}
	if !normalizeWorkTags(input.Tags) || !s.matchesWorkTagsLocked(run.Group, input.Scope, input.Tags) {
		fail(w, 409, workTagMismatch)
		return
	}
	loc := run.defaultScope()
	if input.Scope != nil {
		loc = *input.Scope
		if !s.validOfficeScopeLocked(run, loc) {
			fail(w, 409, officeScopeUnavailable)
			return
		}
	}
	if slices.ContainsFunc(run.Office.Members[1:], func(id string) bool {
		return run.memberScope(id) == loc && run.RoleProfiles[id].roleReference == input.roleReference
	}) {
		writeJSON(w, 200, s.collaborationViewLocked(run))
		return
	}
	p, err := s.store.roleVersion(session.Group, input.ID, input.roleReference)
	if err != nil || p.Role == "coordinator" || len(run.Office.Members)-1 >= collaborationMaxTasks {
		fail(w, 400, "请选择现有工作角色，每间办公室最多 12 名工作成员")
		return
	}
	p = p.localizedDefault(run.Office.Language)
	p.Name = run.scopeSeatName(p.Name, p, loc)
	if invalidOfficeName(p.Name) || slices.ContainsFunc(run.Office.Members, func(id string) bool {
		return run.memberScope(id) == loc && run.RoleProfiles[id].ID == p.ID || strings.EqualFold(run.RoleProfiles[id].Name, p.Name)
	}) {
		fail(w, 409, "角色名称重复或包含无效字符，请选择其他角色")
		return
	}
	run.RoleProfiles = maps.Clone(run.RoleProfiles)
	id := p.ID
	if _, used := run.RoleProfiles[id]; used {
		id = uuid()
	}
	run.RoleProfiles[id] = p
	if loc != run.defaultScope() {
		run.Office.WorkScopes = maps.Clone(run.Office.WorkScopes)
		if run.Office.WorkScopes == nil {
			run.Office.WorkScopes = map[string]officeScope{}
		}
		run.Office.WorkScopes[id] = loc
	}
	run.Office.Members = append(slices.Clone(run.Office.Members), id)
	run.Office.EditRevision++
	run.officeEvent("joined", id)
	s.saveOfficeLocked(w, run)
}

func (s *Server) dismissOfficeMember(w http.ResponseWriter, r *http.Request, session browserSession) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.officeLocked(w, r, session)
	if run == nil {
		return
	}
	id := r.PathValue("member")
	o := run.Office
	index := slices.Index(o.Members, id)
	if index <= 0 {
		fail(w, 409, "请选择在场的工作成员，不能开除总经理秘书")
		return
	}
	run.removeOfficeMember(index)
	s.saveOfficeLocked(w, run)
}

func (run *collaborationRun) removeOfficeMember(index int) {
	o := run.listing()
	id := o.Members[index]
	if o.Guests[id] {
		run.officeEvent("handoff", id)
	}
	run.officeEvent("left", id)
	o.Members = slices.Delete(slices.Clone(o.Members), index, index+1)
	o.EditRevision++
	if run.FlowRoom != nil {
		run.Tasks = slices.Clone(run.Tasks)
		for i := range run.Tasks {
			t := &run.Tasks[i]
			if t.GuestSeat != id {
				continue
			}
			if t.Status == "queued" || t.Status == "waiting" {
				t.Status, t.Error = "blocked", "外包员工已离开，请重新分配任务"
			}
		}
		return
	}
	o.Messages = slices.Clone(o.Messages)
	for i := len(run.History); i < len(o.Messages); i++ {
		m := &o.Messages[i]
		m.Members = slices.DeleteFunc(slices.Clone(m.Members), func(member string) bool { return member == id })
		if i > len(run.History) && slices.Contains(m.Mentions, id) {
			// Keep the other original recipients, never a new hire. ShareWith
			// stays immutable for idempotent retries of the original request.
			m.Mentions = slices.DeleteFunc(slices.Clone(m.Mentions), func(member string) bool { return member == id })
			if m.Meeting != nil || len(m.Mentions) == 0 || len(m.Mentions) == 1 && m.Mentions[0] == "coordinator" {
				m.Canceled, m.OriginalProfiles = true, nil
			}
		}
	}
	run.Tasks = slices.Clone(run.Tasks)
	for i := range run.Tasks {
		task := &run.Tasks[i]
		if task.ProfileID == id && (task.Status == "queued" || task.Status == "waiting") {
			task.Status, task.Error = "canceled", ""
		}
	}
}

func (run *collaborationRun) officeProfile(id string) roleProfile {
	if len(run.History) < len(run.Office.Messages) {
		if p, ok := run.Office.Messages[len(run.History)].OriginalProfiles[id]; ok {
			return p
		}
	}
	return run.RoleProfiles[id]
}

func (s *Server) editOfficeMember(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		EditRevision int    `json:"edit_revision"`
		Name         string `json:"name"`
		Prompt       string `json:"prompt"`
		Version      int    `json:"version"`
	}
	if !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.officeLocked(w, r, session)
	if run == nil {
		return
	}
	id := r.PathValue("member")
	o := run.Office
	if !slices.Contains(o.Members, id) || o.EditRevision != input.EditRevision || o.Guests[id] && (input.Version != 0 || input.Prompt != run.RoleProfiles[id].Prompt) {
		fail(w, 409, "协作已更新，请刷新后重试")
		return
	}
	old := run.RoleProfiles[id]
	p := roleProfile{roleReference: roleReference{ID: old.ID}, Role: old.Role, Name: strings.TrimSpace(input.Name), Prompt: strings.TrimSpace(input.Prompt)}
	if input.Version != 0 {
		profile, err := s.store.roleVersion(session.Group, old.ID, roleReference{ID: old.ID, Version: input.Version})
		if err != nil || profile.Role != old.Role {
			fail(w, 400, "请选择此工位可用的模板版本")
			return
		}
		p = profile.localizedDefault(o.Language)
		if id == "coordinator" && p.Version == 1 && p.CreatedAt.IsZero() {
			p.Name = l10n.Messages(o.Language)["office.coordinator"]
			p.Prompt = l10n.Messages(o.Language)["office.secretaryPrompt"]
		}
	}
	if p.Name == "" || len(p.Name) > 240 || p.Prompt == "" || len(p.Prompt) > 16000 {
		fail(w, 400, "请填写角色名称和提示词，名称最多 240 字节，提示词最多 16000 字节")
		return
	}
	if invalidOfficeName(p.Name) || slices.ContainsFunc(o.Members, func(other string) bool {
		return other != id && strings.EqualFold(run.RoleProfiles[other].Name, p.Name)
	}) {
		fail(w, 409, "角色名称重复或包含无效字符，请选择其他角色")
		return
	}
	// Freeze only changed profiles for messages already submitted, including
	// queued work and replies. Catalog versions and other offices stay intact.
	o.Messages = slices.Clone(o.Messages)
	for i := len(run.History); i < len(o.Messages); i++ {
		m := &o.Messages[i]
		if m.Canceled || !m.FinishedAt.IsZero() {
			continue
		}
		if _, pinned := m.OriginalProfiles[id]; !pinned {
			m.OriginalProfiles = maps.Clone(m.OriginalProfiles)
			if m.OriginalProfiles == nil {
				m.OriginalProfiles = map[string]roleProfile{}
			}
			m.OriginalProfiles[id] = old
		}
	}
	run.RoleProfiles = maps.Clone(run.RoleProfiles)
	run.RoleProfiles[id] = p
	o.EditRevision++
	s.saveOfficeLocked(w, run)
}

func invalidOfficeName(name string) bool {
	return name == "" || strings.ContainsAny(name, "@\r\n") || strings.EqualFold(name, "all") || name == "全体"
}

// Resolve typed names on the server as well as picker insertions. Prefer the
// longest match for names such as "Web" and "Web 前端". Ignore email addresses.
func (run *collaborationRun) officeMentions(text string) ([]string, bool) {
	return run.officeMentionsInScope(text, nil)
}

func (run *collaborationRun) officeMentionsInScope(text string, scope *officeScope) ([]string, bool) {
	var ids []string
	all := false
	for {
		before, rest, found := strings.Cut(text, "@")
		if !found {
			if all {
				for _, id := range ids {
					if !run.inOfficeScope(id, scope) {
						return ids, true
					}
				}
				recipients := slices.DeleteFunc(slices.Clone(run.Office.Members[1:]), func(id string) bool { return !run.inOfficeScope(id, scope) })
				return recipients, len(recipients) > 0
			}
			return ids, true
		}
		text = rest
		if last, _ := utf8.DecodeLastRuneInString(before); last < 128 && (unicode.IsLetter(last) || unicode.IsDigit(last) || strings.ContainsRune("._+-", last)) {
			continue
		}
		best, size := "", 0
		for _, name := range []string{"全体", "all"} {
			if len(text) >= len(name) && strings.EqualFold(text[:len(name)], name) {
				best, size = "*", len(name)
			}
		}
		for _, id := range run.Office.Members {
			name := run.RoleProfiles[id].Name
			if len(name) > size && len(text) >= len(name) && strings.EqualFold(text[:len(name)], name) {
				best, size = id, len(name)
			}
		}
		if best == "" || officeNameContinues(text[size:]) {
			return nil, false
		}
		if best == "*" {
			all = true
		} else if !slices.Contains(ids, best) {
			ids = append(ids, best)
		}
		text = text[size:]
	}
}

// Keep in sync with the composer's audience preview. A package scope or
// domain like @all/tools or @all.example must never trigger a broadcast.
func officeNameContinues(suffix string) bool {
	if len(suffix) > 1 && strings.ContainsRune("./+-", rune(suffix[0])) {
		suffix = suffix[1:]
	}
	next, _ := utf8.DecodeRuneInString(suffix)
	return next < 128 && (unicode.IsLetter(next) || unicode.IsDigit(next) || next == '_')
}

func (run *collaborationRun) officeSource(ref *officeForward) *collaborationTask {
	if ref == nil {
		return nil
	}
	for i, m := range run.Office.Messages {
		if i > len(run.History) {
			break
		}
		if m.RequestID == ref.MessageID {
			return run.officeSourceAt(i, ref.TaskID)
		}
	}
	return nil
}

func (run *collaborationRun) officeSourceAt(index int, taskID string) *collaborationTask {
	tasks := run.Tasks
	if index < len(run.History) {
		tasks = run.History[index].Tasks
	}
	for i := range tasks {
		if tasks[i].ID == taskID && tasks[i].Status == "completed" {
			return &tasks[i]
		}
	}
	return nil
}

func (run *collaborationRun) officeForwardFile(ref *officeForward) (collaborationInputFile, bool) {
	if task := run.officeSource(ref); task != nil && ref.FileID != "" {
		for _, file := range task.ArtifactFiles {
			if file.ID == ref.FileID && (file.Archive != "" || run.AccessMode == collaborationFullAccess && file.SourcePath != "") {
				// Prefer the immutable archive over a path which may have changed.
				if file.Archive != "" {
					file.SourcePath = ""
				}
				return collaborationInputFile{task.DeviceID, file}, true
			}
		}
	}
	return collaborationInputFile{}, false
}

func (s *Server) sendOfficeMessage(w http.ResponseWriter, r *http.Request, session browserSession) {
	var post officePost
	if !decode(w, r, &post) {
		return
	}
	attachments, uploads, valid := post.decodeFiles()
	if !valid {
		fail(w, 400, officeFilesInvalid)
		return
	}
	input := post.officeInput
	input.Text = strings.TrimSpace(input.Text)
	input.Focus = strings.TrimSpace(input.Focus)
	if !normalizeWorkTags(input.ScopeTags) {
		fail(w, 400, workTagError)
		return
	}
	if input.Focus != "" && (input.Scope == nil || utf8.RuneCountInString(input.Focus) > 300 || strings.ContainsAny(input.Focus, "\r\n\x00")) {
		fail(w, 400, officeFocusInvalid)
		return
	}
	if !normalizeOfficeCriteria(input.Criteria) {
		fail(w, 400, officeCriteriaError)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.officeLocked(w, r, session)
	if run == nil {
		return
	}
	o := run.Office
	if post.AttachmentSource != "" {
		attachments = run.priorAttachments(post.AttachmentSource, input.Scope)
		if len(attachments) == 0 {
			fail(w, 409, officeFilesSource)
			return
		}
	}
	for _, m := range o.Messages {
		if m.RequestID != input.RequestID {
			continue
		}
		sameFile := m.Forward == input.Forward || m.Forward != nil && input.Forward != nil && *m.Forward == *input.Forward
		sameRework := m.ReworkRevision == input.ReworkRevision || m.ReworkRevision != nil && input.ReworkRevision != nil && *m.ReworkRevision == *input.ReworkRevision
		if !reflect.DeepEqual(input.Assignment, m.Assignment) || !reflect.DeepEqual(input.Meeting, m.Meeting) || m.Text != input.Text || !slices.Equal(m.Attachments, attachments) || m.Focus != input.Focus || !slices.Equal(m.ScopeTags, input.ScopeTags) || !sameOfficeScope(m.Scope, input.Scope) || !sameFile || !sameRework || !slices.Equal(m.Criteria, input.Criteria) || !slices.Equal(m.ShareWith, input.ShareWith) {
			fail(w, 409, "请求 ID 已用于其他消息")
			return
		}
		writeJSON(w, 200, s.collaborationViewLocked(run))
		return
	}
	if len(input.RequestID) < 8 || !collaborationIDPattern.MatchString(input.RequestID) || len(input.Text) > 8000 || input.Text == "" || len(o.Members) == 0 {
		fail(w, 400, "请填写有效请求 ID 和消息，消息最多 8000 字节")
		return
	}
	if run.Status == "unknown" || run.Status == "canceling" || collaborationActive(run) && len(o.Messages)-len(run.History) > 12 {
		fail(w, 409, "请等待当前消息处理完毕或核对执行状态")
		return
	}
	if !collaborationActive(run) && s.activeCollaborationsLocked(run.Group) >= collaborationMaxActiveRuns {
		fail(w, 409, "已达到同时运行的协作数量上限")
		return
	}
	if !s.matchesWorkTagsLocked(run.Group, input.Scope, input.ScopeTags) {
		fail(w, 409, workTagMismatch)
		return
	}
	if input.Scope != nil && !s.validOfficeScopeLocked(run, *input.Scope) {
		fail(w, 409, officeScopeUnavailable)
		return
	}
	var mentions []string
	if input.Meeting == nil && input.Assignment == nil {
		var ok bool
		mentions, ok = run.officeMentionsInScope(input.Text, input.Scope)
		if !ok {
			fail(w, 400, "未找到提及的成员，请从 @ 列表中选择")
			return
		}
		for _, id := range mentions {
			if !run.inOfficeScope(id, input.Scope) {
				fail(w, 409, officeScopeMismatch)
				return
			}
		}
	}
	var internal, external []string
	for _, id := range o.Members[1:] {
		if !run.inOfficeScope(id, input.Scope) {
			continue
		}
		if !o.Guests[id] {
			internal = append(internal, id)
		} else if slices.Contains(mentions, id) {
			external = append(external, id)
		}
	}
	if input.Meeting != nil {
		if input.Forward != nil || input.ReworkRevision != nil || len(input.Criteria) != 0 || len(input.ShareWith) != 0 || len(attachments) != 0 {
			fail(w, 409, officeMeetingConflict)
			return
		}
		var problem string
		mentions, problem = run.meetingRecipients(input.Meeting, internal)
		if problem != "" {
			fail(w, 409, problem)
			return
		}
		internal = slices.Clone(mentions)
	}
	if len(external) > 0 && len(attachments) > 0 {
		fail(w, 409, officeFilesPrivate)
		return
	}
	if len(external) > 0 && len(input.Criteria) > 0 {
		fail(w, 409, officeCriteriaPrivate)
		return
	}
	// Only explicitly targeted guests see the current plain-text assignment.
	// Implicit dispatch, peer consultations and room history stay local.
	if !slices.Equal(external, input.ShareWith) || len(external) > 0 && (!o.Outsourcing || slices.Contains(mentions, "coordinator") || input.Forward != nil) {
		fail(w, 409, "请核对外包接收人，只能向外包员工点名发送本条文字")
		return
	}
	m := officeMessage{officeInput: input, Attachments: attachments, SentAt: time.Now().UTC(), Members: internal, Mentions: mentions}
	if problem := run.applyOfficeAssignment(&m); problem != "" {
		fail(w, 409, problem)
		return
	}
	if input.Forward != nil && input.Forward.FileID == "" {
		source := run.officeSource(input.Forward)
		if source == nil || source.Result == "" {
			fail(w, 400, "未找到本办公室的原始成果")
			return
		}
		m.FileName = source.Title
	} else if input.Forward != nil {
		file, ok := run.officeForwardFile(input.Forward)
		if !ok {
			fail(w, 400, "文件未归档或不属于本办公室，无法转发")
			return
		}
		m.FileName = file.File.Name
	}
	o.Messages = slices.Clone(o.Messages)
	if input.ReworkRevision != nil {
		if problem := run.returnOfficeDelivery(m); problem != "" {
			fail(w, 409, problem)
			return
		}
	}
	m.References = run.officeReferences(m)
	m.Private = len(m.References) > 0 || m.Assignment != nil && m.Assignment.From != ""
	if m.Forward != nil {
		for _, prev := range o.Messages {
			if prev.RequestID == m.Forward.MessageID && prev.Private {
				m.Private = true
				break
			}
		}
	}
	o.Messages = append(o.Messages, m)
	if !collaborationActive(run) {
		o.SessionID, o.TimedOut = input.RequestID, false
		if !o.TimerDisabled {
			end := m.SentAt.Add(time.Duration(o.Minutes) * time.Minute)
			o.Deadline = &end
		}
	}
	rollback, err := s.storeOfficeFiles(run, attachments, uploads)
	if err != nil {
		fail(w, 500, officeFilesSave)
		return
	}
	if !s.saveOfficeLocked(w, run) {
		rollback()
	}
}

func (s *Server) officeTimer(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		Minutes       int    `json:"minutes"`
		Disable       bool   `json:"disable"`
		TimerRevision *int   `json:"timer_revision"`
		SessionID     string `json:"session_id"`
		Revision      int    `json:"revision"`
	}
	if !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.officeLocked(w, r, session)
	if run == nil {
		return
	}
	// A progress update must not invalidate an open timer dialog. Older
	// clients only supply the run revision, so keep checking it for them.
	stale := run.Revision != input.Revision
	if input.TimerRevision != nil {
		stale = *input.TimerRevision != run.Office.TimerRevision || input.SessionID != run.Office.SessionID
	}
	if stale || run.Status == "canceling" || run.Status == "unknown" {
		fail(w, 409, "协作已更新，请刷新后重试")
		return
	}
	const maxMinutes = 3 * 24 * 60
	if input.Disable && input.Minutes != 0 || !input.Disable && (input.Minutes < 1 || input.Minutes > maxMinutes) {
		fail(w, 400, "倒计时请输入 1 至 4320 分钟（最多 3 天）")
		return
	}
	o := run.Office
	now := time.Now().UTC()
	if o.expired(now) {
		stopOffice(run, true)
		s.saveOfficeLocked(w, run)
		return
	}
	// Disabling preserves the duration and the current work, including the queue.
	// Starting during a round gives the room the full duration from this click.
	o.TimerRevision++
	o.TimerDisabled, o.Deadline, o.TimedOut = input.Disable, nil, false
	if !input.Disable {
		o.Minutes = input.Minutes
		if collaborationActive(run) {
			end := now.Add(time.Duration(o.Minutes) * time.Minute)
			o.Deadline = &end
		}
	}
	s.saveOfficeLocked(w, run)
}

func (o *officeState) expired(now time.Time) bool {
	return o != nil && o.Deadline != nil && !now.Before(*o.Deadline)
}

func stopOffice(run *collaborationRun, timedOut bool) {
	o := *run.Office
	o.Messages = slices.Clone(o.Messages)
	for i := len(run.History) + 1; i < len(o.Messages); i++ {
		o.Messages[i].Canceled, o.Messages[i].OriginalProfiles = true, nil
	}
	o.Deadline, o.TimedOut = nil, timedOut
	run.Office, run.CancelRequested = &o, true
	run.Tasks = slices.Clone(run.Tasks)
	for i := range run.Tasks {
		t := &run.Tasks[i]
		if t.Status == "waiting" || t.Status == "queued" {
			t.Status, t.Error = "canceled", ""
		}
	}
	settleCollaborationCancel(run)
}

func (s *Server) advanceOfficeLocked(run *collaborationRun) {
	if collaborationActive(run) || run.Status == "unknown" {
		return
	}
	o := *run.Office
	run.Office = &o
	next := len(run.History)
	if run.Status != "idle" {
		if next >= len(o.Messages) {
			o.Deadline = nil
			return
		}
		// Membership and visibility edits change UpdatedAt. Timestamp the
		// reply once so they cannot reorder or relabel an older stop or reply.
		if o.Messages[next].FinishedAt.IsZero() {
			o.Messages = slices.Clone(o.Messages)
			m := &o.Messages[next]
			m.FinishedAt, m.TimedOut, m.OriginalProfiles = time.Now().UTC(), o.TimedOut, nil
		}
		next++
	}
	for next < len(o.Messages) && o.Messages[next].Canceled {
		next++
	}
	if next == len(o.Messages) {
		o.Deadline = nil
		return
	}
	previous := len(run.History)
	if run.Status != "idle" {
		finished := o.Messages[len(run.History)].FinishedAt
		run.History = append(slices.Clone(run.History), collaborationPhase{
			Goal: run.Goal, CompletedAt: finished, Tasks: run.Tasks, Summary: run.Summary,
			CoordinatorThreadID: run.ThreadID, AgentProjectID: run.AgentProjectID, Status: run.Status, Error: run.Error,
		})
		for len(run.History) < next {
			run.History = append(run.History, collaborationPhase{Status: "canceled", CompletedAt: finished})
		}
	}
	if run.scopeAt(previous) != run.scopeAt(next) || !run.sameOfficeMemory(previous, next) ||
		len(run.History) == 0 && (run.scopeAt(next) != run.defaultScope() || o.Messages[next].Private) {
		run.selectOfficeThread()
	}
	s.clearSettledCoordinatorLocked(run)
	run.Goal, run.Status = o.Messages[next].Text, "planning"
	run.Tasks, run.Error, run.Summary = []collaborationTask{}, "", ""
	run.CoordinatorStatus, run.CoordinatorRequestID, run.CoordinatorPhase = "", "", ""
	run.Started, run.CancelRequested, run.DispatchCount = true, false, 0
	if meeting := o.Messages[next].Meeting; meeting != nil {
		run.startMeeting(meeting)
		return
	}
	recipients := o.Messages[next].Mentions
	if len(recipients) > 0 && !slices.Contains(recipients, "coordinator") {
		for _, id := range recipients {
			run.Tasks = append(run.Tasks, run.officeTask(id, run.officeProfile(id).Name))
		}
		run.Status = "running"
	}
}
