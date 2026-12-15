package control

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// Run the real HTTP handlers and scheduler, with no background scheduler or
// model calls. Explicitly finish each reserved turn so ordering is deterministic.
type officeFixture struct {
	t            *testing.T
	s            *Server
	b            *testBrowser
	id, path, pc string
}

func newTestOffice(t *testing.T, language string) *officeFixture {
	t.Helper()
	s, server := testServerWithoutMaintenance(t)
	b := browser(t, server.URL, "office-owner")
	u, _ := url.Parse(server.URL)
	b.client.Jar.SetCookies(u, []*http.Cookie{{Name: "ui_language", Value: language}})
	var device struct {
		ID string `json:"device_id"`
	}
	b.call("POST", "/api/devices", map[string]string{"name": "Studio"}, 201, &device)
	b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: device.ID, Capacity: 2}}}, 200, nil)
	var run collaborationRun
	in := collaborationCreate{TemplateID: officeTemplateID, Title: "Studio", DeviceID: device.ID, RequestID: uuid()}
	b.call("POST", "/api/collaborations", in, 202, &run)
	b.call("POST", "/api/collaborations", in, 200, nil)
	if run.Status != "idle" || run.Office == nil || run.Office.Deadline != nil || len(run.RoleProfiles) != 1 || !slices.Equal(run.Office.Members, []string{"coordinator"}) || run.AccessMode != collaborationTaskScoped {
		t.Fatal("a new office must be idle, with exactly one assistant and no working members")
	}
	return &officeFixture{t, s, b, run.ID, "/api/collaborations/" + run.ID, device.ID}
}

func (f *officeFixture) get() collaborationRun {
	f.t.Helper()
	var run collaborationRun
	f.b.call("GET", f.path, nil, 200, &run)
	return run
}

func (f *officeFixture) hire(ids ...string) {
	f.t.Helper()
	for _, id := range ids {
		f.b.call("POST", f.path+"/office/members", roleReference{id, 1}, 202, nil)
	}
}

func (f *officeFixture) send(text string) officeInput {
	f.t.Helper()
	in := officeInput{RequestID: uuid(), Text: text}
	f.b.call("POST", f.path+"/office/messages", in, 202, nil)
	return in
}

func (f *officeFixture) jobs() []collaborationJob {
	return f.s.reserveCollaborations(map[string]bool{f.pc: true})
}

func (f *officeFixture) next(id string) collaborationJob {
	f.t.Helper()
	jobs := f.jobs()
	if len(jobs) != 1 || jobs[0].TaskID != id {
		r := f.get()
		f.t.Fatalf("want one turn for %q, got %d in %s (%s), tasks %v", id, len(jobs), r.Status, r.Error, r.Tasks)
	}
	return jobs[0]
}

func (f *officeFixture) finish(job collaborationJob, answer string, files ...ChatFile) string {
	thread := job.Turn.ThreadID
	if thread == "" {
		thread = uuid()
		f.s.store.mu.Lock()
		f.s.store.data.Threads[threadKey(job.Turn.DeviceID, thread)] = &Thread{ID: thread, Group: job.Turn.Group, DeviceID: job.Turn.DeviceID, ProjectID: job.Turn.ProjectID, Status: "idle"}
		f.s.store.mu.Unlock()
	}
	f.s.finishCollaborationJob(job, collaborationTurnResult{Text: answer, ThreadID: thread, ArtifactFiles: files}, "")
	return thread
}

func TestOfficeRosterAndRouting(t *testing.T) {
	f := newTestOffice(t, "en")
	if len(f.jobs()) != 0 || f.get().RoleProfiles["coordinator"].Name != "Executive Assistant" {
		t.Fatal("unexpected assistant or unsolicited turn")
	}
	members, messages := f.path+"/office/members", f.path+"/office/messages"
	other := browser(t, f.b.base, "other-account")
	other.call("GET", f.path, nil, 404, nil)
	other.call("POST", members, roleReference{"writer", 1}, 404, nil)
	other.call("PUT", members+"/coordinator", map[string]any{}, 404, nil)
	other.call("DELETE", members+"/coordinator", nil, 404, nil)
	other.call("POST", messages, officeInput{RequestID: uuid(), Text: "hello"}, 404, nil)
	other.call("PUT", f.path+"/office/timer", map[string]int{"minutes": 5}, 404, nil)
	f.b.call("POST", members, roleReference{"coordinator", 1}, 400, nil)
	f.b.call("DELETE", members+"/coordinator", nil, 409, nil)
	f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "@all ping"}, 400, nil)
	f.send("ask user@example.com")
	assistant := f.next("")
	if assistant.Kind != "plan" || !assistant.Turn.ReadOnly || !strings.HasPrefix(assistant.Turn.OfficeTitle, "Executive Assistant") {
		t.Fatal("untargeted chat must go to the assistant")
	}
	f.hire("writer", "reviewer")
	f.b.call("POST", members, roleReference{"writer", 1}, 200, nil)
	f.finish(assistant, `{"assignments":[{"member_id":"writer","detail":"late hire"}]}`)
	if r := f.get(); r.Status != "failed" || len(r.Tasks) != 0 || len(r.Actions) != 0 {
		t.Fatal("a late hire cannot be added to a previously submitted message")
	}
	f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "@missing please write"}, 400, nil)
	f.send("hello")
	f.finish(f.next(""), `{"reply":"How can I help?"}`)
	if r := f.get(); r.Status != "completed" || r.Summary != "How can I help?" {
		t.Fatalf("assistant reply lost in %s", r.Status)
	}
	for _, bad := range []string{
		`{"assignments":[{"member_id":"backend","detail":"not hired"}]}`,
		`{"assignments":[{"member_id":"coordinator","detail":"ask self"}]}`,
		`{"assignments":[{"member_id":"writer","detail":"first"},{"member_id":"writer","detail":"again"}]}`,
		`{"assignments":[{"member_id":"writer","detail":"write","depends_on":["reviewer"]},{"member_id":"reviewer","detail":"review","depends_on":["writer"]}]}`,
	} {
		f.send("do the work")
		f.finish(f.next(""), bad)
		if r := f.get(); r.Status != "failed" || len(r.Tasks) != 0 {
			t.Fatalf("accepted invalid plan %s", bad)
		}
	}
	in := f.send("@all prepare the release")
	f.b.call("POST", messages, in, 200, nil)
	conflict := in
	conflict.Text += "again"
	f.b.call("POST", messages, conflict, 409, nil)
	r := f.get()
	if r.Status != "running" || len(r.Tasks) != 2 || r.Tasks[0].ProfileID != "writer" || r.Tasks[1].ProfileID != "reviewer" {
		t.Fatal("@all should address only hired workers")
	}
	for _, text := range []string{"@全体 检查", "@ALL go", "@Executive Assistant @全体 go", "@" + r.Tasks[0].Title + " @" + r.Tasks[0].Title + " @" + r.Tasks[1].Title + " check"} {
		if ids, ok := r.officeMentions(text); !ok || !slices.Equal(ids, []string{"writer", "reviewer"}) {
			t.Errorf("mentions for %q: %v", text, ids)
		}
	}
	for _, text := range []string{"@all/tools", "@all.example", "@all-hands", "@all_staff", "@all1"} {
		if _, ok := r.officeMentions(text); ok {
			t.Errorf("ambiguous broadcast %q was accepted", text)
		}
	}
	if ids, ok := r.officeMentions("user@all.example"); !ok || len(ids) != 0 {
		t.Fatal("email address treated as a mention")
	}
}

func TestOfficeEditsQueueRehireAndForward(t *testing.T) {
	f := newTestOffice(t, "zh-CN")
	f.hire("writer", "reviewer")
	r := f.get()
	if r.RoleProfiles["coordinator"].Name != "总经理秘书" {
		t.Fatal("missing localized assistant")
	}
	members, messages := f.path+"/office/members", f.path+"/office/messages"
	writer := r.RoleProfiles["writer"]
	in := f.send("@" + writer.Name + " 写一版")
	j := f.next("writer")
	f.send("@" + writer.Name + " 继续")
	edit := map[string]any{"edit_revision": r.Office.EditRevision, "name": "主笔", "prompt": "只写短句"}
	f.b.call("PUT", members+"/writer", edit, 202, nil)
	f.b.call("PUT", members+"/writer", edit, 409, nil)
	r = f.get()
	if r.RoleProfiles["writer"].Name != "主笔" || r.Office.Messages[0].OriginalProfiles != nil {
		t.Fatal("office edit leaked internal snapshot or failed")
	}
	edit["edit_revision"] = r.Office.EditRevision
	for _, bad := range []string{"@谁", "ALL", "全体", r.RoleProfiles["reviewer"].Name} {
		edit["name"] = bad
		f.b.call("PUT", members+"/writer", edit, 409, nil)
	}
	first := f.finish(j, "首版成果", ChatFile{ID: "file", Name: "demo.png", SourcePath: "source", Archive: f.id + "/artifacts/" + hashToken("image")})
	if len(f.jobs()) != 0 {
		t.Fatal("extra summary turn")
	}
	j = f.next("writer")
	if j.Turn.ThreadID != first || !strings.Contains(j.Turn.Input, writer.Prompt) || strings.Contains(j.Turn.Input, "只写短句") {
		t.Fatal("queued work lost its template or session")
	}
	f.finish(j, "第二版")
	f.jobs()
	for _, ref := range []officeForward{{uuid(), "writer", "file"}, {in.RequestID, "writer", "other"}, {in.RequestID, "reviewer", ""}} {
		f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "@主笔 校对", Forward: &ref}, 400, nil)
	}
	forward := officeInput{RequestID: uuid(), Text: "@主笔 查看", Forward: &officeForward{in.RequestID, "writer", "file"}}
	f.b.call("POST", messages, forward, 202, nil)
	f.b.call("POST", messages, forward, 200, nil)
	j = f.next("writer")
	if !strings.Contains(j.Turn.Input, "只写短句") || len(j.Inputs) != 1 || j.Inputs[0].File.SourcePath != "" || j.Inputs[0].File.Archive == "" {
		t.Fatal("expected edited prompt and immutable archive")
	}
	f.finish(j, "已核对")
	f.jobs()
	f.b.call("DELETE", members+"/writer", nil, 202, nil)
	f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "@主笔 写一版"}, 400, nil)
	f.hire("writer")
	r = f.get()
	newID := r.Office.Members[len(r.Office.Members)-1]
	if newID == "writer" || r.RoleProfiles[newID].Name != writer.Name {
		t.Fatal("rehire must get an independent station and catalog template")
	}
	f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "@" + writer.Name + " 重写", Forward: &officeForward{in.RequestID, "writer", ""}}, 202, nil)
	j = f.next(newID)
	if j.Turn.ThreadID != "" || !strings.Contains(j.Turn.Input, "首版成果") {
		t.Fatal("rehire session or text forwarding is incorrect")
	}
	f.finish(j, "已完成")
	f.jobs()
	f.b.call("POST", messages, in, 200, nil)
	if len(f.jobs()) != 0 || len(f.get().Office.Messages) != 4 {
		t.Fatal("replaying an archived request started another turn")
	}
}

func TestOfficeQueuedRecipientsAfterDeparture(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer", "reviewer")
	f.send("hello")
	sec := f.next("")
	f.send("@all check")
	f.send("@" + f.get().RoleProfiles["writer"].Name + " new article")
	f.b.call("DELETE", f.path+"/office/members/writer", nil, 202, nil)
	f.hire("writer")
	f.finish(sec, `{"reply":"ok"}`)
	job := f.next("reviewer")
	f.finish(job, "review ready")
	if len(f.jobs()) != 0 {
		t.Fatal("rehired employee received work queued before hiring")
	}
	r := f.get()
	if !r.Office.Messages[2].Canceled || r.Office.Messages[1].Canceled || len(r.History) != 1 || r.Office.Messages[1].FinishedAt.IsZero() {
		t.Fatal("wrong audience after staff change")
	}
	f.hire("frontend")
	f.send("another question")
	if !f.get().History[1].CompletedAt.Equal(r.Office.Messages[1].FinishedAt) {
		t.Fatal("unrelated membership change shifted an earlier message")
	}
}

func TestOfficeDeadlineStopAndUncertainTurn(t *testing.T) {
	f := newTestOffice(t, "zh-CN")
	f.hire("writer")
	r := f.get()
	timer := f.path + "/office/timer"
	for _, v := range []int{-1, 0, 4321} {
		f.b.call("PUT", timer, map[string]int{"revision": r.Revision, "minutes": v}, 400, nil)
	}
	f.b.call("PUT", timer, map[string]int{"revision": r.Revision, "minutes": 1}, 202, nil)
	text := "@" + r.RoleProfiles["writer"].Name + " 写文章"
	in := f.send(text)
	job := f.next("writer")
	deadline := *f.get().Office.Deadline
	queued := f.send(text)
	if !f.get().Office.Deadline.Equal(deadline) || len(f.s.reserveCollaborationsAt(nil, deadline)) != 0 {
		t.Fatal("queued message extended or bypassed timer")
	}
	r = f.get()
	if r.Status != "canceling" || !r.Office.TimedOut || !r.Office.Messages[1].Canceled || r.Office.Deadline != nil {
		t.Fatal("timeout did not stop all office work")
	}
	f.s.finishCollaborationJob(job, collaborationTurnResult{Stopped: true}, "")
	f.b.call("POST", f.path+"/office/messages", queued, 200, nil)
	if r = f.get(); r.Status != "canceled" || len(f.jobs()) != 0 {
		t.Fatal("expired queue restarted")
	}
	next := f.send("下一项任务")
	if !f.get().Office.Messages[0].TimedOut {
		t.Fatal("a new round lost the previous timeout marker")
	}
	job = f.next("")
	f.send(text)
	stop := map[string]string{"action": "cancel", "office_session": in.RequestID}
	f.b.call("POST", f.path+"/action", stop, 409, nil)
	stop["office_session"] = next.RequestID
	f.b.call("POST", f.path+"/action", stop, 200, nil)
	f.b.call("POST", f.path+"/action", stop, 200, nil)
	f.finish(job, `{"assignments":[{"member_id":"writer","detail":"late"}]}`)
	if r = f.get(); r.Status != "canceled" || len(f.jobs()) != 0 || r.Office.TimedOut || !r.Office.Messages[3].Canceled {
		t.Fatal("late assistant reply dispatched after manual stop")
	}
	uncertain := f.send(text)
	f.next("writer")
	f.s.recoverCollaborations()
	f.b.call("POST", f.path+"/office/messages", uncertain, 200, nil)
	f.b.call("POST", f.path+"/office/messages", officeInput{RequestID: uuid(), Text: text}, 409, nil)
	r = f.get()
	if len(f.jobs()) != 0 || r.Status != "unknown" || !slices.Contains(r.Actions, "reconcile") || slices.Contains(r.Actions, "retry") {
		t.Fatal("uncertain work must be reconciled, never replayed")
	}
}

func TestOfficeDirectQuestionGuards(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer", "reviewer")
	text := "@" + f.get().RoleProfiles["writer"].Name + " write"
	ask := `{"office_ask":{"to":"reviewer","text":"Check?"}}`
	for _, bad := range []string{
		`{"office_ask":{"to":"coordinator","text":"ask"}}`,
		`{"office_ask":{"to":"writer","text":"self"}}`,
		`{"office_ask":{"to":"frontend","text":"outsider"}}`,
		`{"office_ask":{"to":"reviewer","text":" "}}`,
	} {
		f.send(text)
		f.finish(f.next("writer"), bad)
		if len(f.jobs()) != 0 || f.get().Status != "failed" {
			t.Fatal("invalid direct message was dispatched")
		}
	}
	f.send(text)
	f.finish(f.next("writer"), ask)
	peer := f.jobs()
	if len(peer) != 1 {
		t.Fatal("expected one peer turn")
	}
	f.finish(peer[0], ask)
	if len(f.jobs()) != 0 || f.get().Status != "failed" {
		t.Fatal("nested question escaped the guard")
	}
	f.send(text)
	thread := f.finish(f.next("writer"), ask)
	reply := f.jobs()
	if len(reply) != 1 || !strings.Contains(reply[0].Turn.Input, "Direct question from") {
		t.Fatal("missing peer turn")
	}
	f.finish(reply[0], "Yes.")
	j := f.next("writer")
	if j.Turn.ThreadID != thread || !strings.Contains(j.Turn.Input, "Yes.") {
		t.Fatal("reply did not reach the original session")
	}
	f.finish(j, ask)
	if len(f.jobs()) != 0 || f.get().Status != "failed" {
		t.Fatal("repeated question escaped the guard")
	}
	f.send(text)
	for i := 0; i <= officeMaxQuestions; i++ {
		f.finish(f.next("writer"), strings.Replace(ask, "Check?", uuid(), 1))
		if i < officeMaxQuestions {
			jobs := f.jobs()
			if len(jobs) != 1 || jobs[0].Kind != "task" {
				t.Fatal("missing peer turn")
			}
			f.finish(jobs[0], "Yes")
		}
	}
	if len(f.jobs()) != 0 || f.get().Status != "failed" {
		t.Fatal("unbounded direct messages")
	}
}

func TestOfficeProgressIsolation(t *testing.T) {
	f := newTestOffice(t, "zh-CN")
	f.hire("writer")
	f.send("@" + f.get().RoleProfiles["writer"].Name + " 工作")
	job := f.next("writer")
	f.s.attachCollaborationThread(job, "t")
	key := threadKey(f.pc, "t")
	f.s.store.mu.Lock()
	f.s.store.data.Threads[key] = &Thread{ID: "t", Group: job.Turn.Group, DeviceID: f.pc, Status: "running", Messages: []ChatMessage{
		{Role: "assistant", Text: "old", TurnID: "previous"},
		{Role: "user", Text: "input", TurnID: "live"},
		{Role: "assistant", Text: "step", TurnID: "live"},
		{Role: "assistant", Text: `{"office_ask":{}}`, TurnID: "live"},
	}}
	f.s.store.data.Requests[job.Turn.Group+"/"+job.Turn.RequestID] = Request{ThreadID: key, TurnID: "live"}
	f.s.store.mu.Unlock()
	if lines := f.get().Tasks[0].OfficeProgress; !slices.Equal(lines, []string{"step"}) {
		t.Fatalf("unexpected progress %v", lines)
	}
	if len(officeProgress([]string{"1", "2", "3", "4", "5", "6", "7"})) != 6 {
		t.Fatal("progress should be bounded")
	}
}

func TestOfficeTimerDisableAndRestart(t *testing.T) {
	f := newTestOffice(t, "zh-CN")
	f.hire("writer")
	timer := f.path + "/office/timer"
	change := func(minutes int, off bool) collaborationRun {
		t.Helper()
		var r collaborationRun
		f.b.call("PUT", timer, map[string]any{"revision": f.get().Revision, "minutes": minutes, "disable": off}, 202, &r)
		return r
	}
	if r := change(4320, false); r.Office.Deadline != nil || r.Office.Minutes != 4320 {
		t.Fatal("idle office should arm the timer")
	}
	f.send("@all first")
	startView := f.get()
	job := f.next("writer")
	f.send("@all next")
	r := f.get()
	if r.Office.Deadline == nil || r.Office.Deadline.Sub(r.Office.Messages[0].SentAt) != 72*time.Hour {
		t.Fatal("expected three days")
	}
	deadline := *r.Office.Deadline
	disable := map[string]any{"revision": startView.Revision, "timer_revision": startView.Office.TimerRevision, "session_id": startView.Office.SessionID, "disable": true}
	var disabled collaborationRun
	f.b.call("PUT", timer, disable, 202, &disabled)
	r = disabled
	f.b.call("PUT", timer, disable, 409, nil)
	if !r.Office.TimerDisabled || r.Office.Deadline != nil || r.Office.Minutes != 4320 || r.Status != "running" || r.Office.Messages[1].Canceled {
		t.Fatal("disabling interrupted the queue or forgot the duration")
	}
	f.s.reserveCollaborationsAt(nil, deadline)
	if f.get().Status != "running" {
		t.Fatal("disabled timer fired")
	}
	f.finish(job, "done")
	f.jobs()
	job = f.next("writer")
	if f.get().Office.Deadline != nil {
		t.Fatal("queue rearmed the disabled timer")
	}
	start := time.Now()
	r = change(60, false)
	if r.Office.TimerDisabled || r.Office.Deadline == nil || r.Office.Deadline.Before(start.Add(time.Hour)) {
		t.Fatal("countdown did not restart from the click")
	}
	change(0, true)
	f.finish(job, "done")
	f.jobs()
	f.send("@all another round")
	r = f.get()
	if r.Office.Deadline != nil || !r.Office.TimerDisabled {
		t.Fatal("disabled state did not persist")
	}
	f.b.call("POST", f.path+"/action", map[string]string{"action": "cancel", "office_session": r.Office.SessionID}, 200, nil)
	if f.get().Status != "canceled" {
		t.Fatal("emergency stop unavailable without a timer")
	}
}

func TestOfficeTeamReferencesAndHiringConsent(t *testing.T) {
	f := newTestOffice(t, "en")
	f.s.store.mu.Lock()
	d := &f.s.store.data
	group := d.Collaborations[f.id].Group
	team := &fixedTeam{ID: "weekly", BaseName: "Weekly bulletin", Name: "Weekly bulletin · private-author", Members: []teamMember{
		{Profile: d.RoleTemplates["writer"].Versions[0]}, {Profile: d.RoleTemplates["reviewer"].Versions[0]},
	}, Workflow: &collaborationPlan{Tasks: []collaborationTaskSpec{
		{ID: "draft", ProfileID: "writer", Title: "Draft the newsletter", Detail: "private task detail", DeviceID: "private-device"},
		{ID: "verify", ProfileID: "reviewer", Title: "Check the sources", Dependencies: []string{"draft"}},
	}}}
	d.FixedTeams = map[string]*fixedTeam{team.ID: team}
	d.SelectedTeams = map[string]string{group: team.ID}
	d.CatalogPreferences = map[string]map[string]string{group: {"team/builtin-bugfix": "hidden", "role/tester": "hidden"}}
	f.s.store.mu.Unlock()

	f.send("Write our weekly bulletin")
	job := f.next("")
	prompt := job.Turn.Input
	for _, want := range []string{"Weekly bulletin", "Draft the newsletter", `"after":["draft"]`, "suggest_hires", `["writer",`} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("missing %q in team references", want)
		}
	}
	for _, forbidden := range []string{"private-author", "private task detail", "private-device", "Bug fix and regression", `["tester",`} {
		if strings.Contains(prompt, forbidden) {
			t.Fatalf("unexpected %q in team references", forbidden)
		}
	}
	f.finish(job, `{"based_on_team_id":"weekly","reply":"May I hire a writer and a reviewer?","suggest_hires":["coordinator","unknown","tester","writer","writer","reviewer"]}`)
	r := f.get()
	picks := r.Office.Messages[0].Suggestions
	if r.Office.Messages[0].TeamReference != "Weekly bulletin" || len(picks) != 2 || picks[0].ID != "writer" || picks[1].ID != "reviewer" || picks[0].Name == "" ||
		r.Status != "completed" || len(r.Office.Members) != 1 || len(r.Tasks) != 0 || len(f.jobs()) != 0 {
		t.Fatalf("suggestions must not hire or dispatch: %+v", picks)
	}
	f.hire("writer")
	if len(f.jobs()) != 0 {
		t.Fatal("approval replayed the original request")
	}
	f.send("Use only current staff for the weekly bulletin")
	job = f.next("")
	_, options, ok := strings.Cut(job.Turn.Input, "Recruitable profile IDs and names")
	if !ok || !strings.Contains(job.Turn.Input, `"writer":"writer"`) || strings.Contains(options, `["writer","`) {
		t.Fatal("writer should only be a roster member")
	}
	f.finish(job, `{"based_on_team_id":"weekly","assignments":[{"member_id":"writer","detail":"Write the bulletin"}]}`)
	if f.get().Office.Messages[1].TeamReference != "Weekly bulletin" {
		t.Fatal("missing team attribution")
	}
	worker := f.next("writer")
	if strings.Contains(worker.Turn.Input, "Elite Team references") {
		t.Fatal("sent routing guide to a worker")
	}
	f.finish(worker, "done")
	f.jobs()
	f.send("Another bulletin")
	f.finish(f.next(""), `{"reply":"Add someone?","suggest_hires":["writer","reviewer"],"assignments":[{"member_id":"writer","detail":"dispatch without approval"}]}`)
	if r := f.get(); r.Status != "failed" || len(r.Tasks) != 0 || len(f.jobs()) != 0 {
		t.Fatal("mixed hiring and dispatch should fail closed")
	}
}
