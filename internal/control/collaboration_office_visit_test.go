package control

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfficeVisitProjectionAndRevocation(t *testing.T) {
	f := newTestLoan(t)
	if listing := exchangeView(f.lender).Rooms[1]; listing.VisitID != "" {
		t.Fatal("visits should require opt-in")
	}
	f.hire("writer")
	name := f.get().RoleProfiles["writer"].Name
	f.send("@" + name + " 画图")
	j := f.next("writer")
	dir := f.s.archiveDirectory(j.Turn.Group, f.id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	key := hashToken("guest-visit")
	if err := os.WriteFile(filepath.Join(dir, key), []byte("guest preview"), 0600); err != nil {
		t.Fatal(err)
	}
	thread := f.finish(j, "Ready", ChatFile{ID: "private-file-id", Name: "preview.png", MIME: "image/png", SourcePath: "private-path", Archive: f.id + "/artifacts/" + key})
	f.jobs()
	toggle := func(on bool) string {
		r := f.get()
		f.b.call("PUT", exchangePath+"/rooms/"+f.id, map[string]any{"revision": r.Revision, "allow_visits": on}, 202, nil)
		return f.get().Office.VisitID
	}
	token := toggle(true)
	if token == "" {
		t.Fatal("no visitor grant")
	}
	path := exchangePath + "/visits/" + token
	var view collaborationRun
	f.lender.call("GET", path, nil, 200, &view)
	if view.Office == nil || len(view.Office.Messages) != 1 || len(view.Tasks) != 1 || len(view.Deliverables) != 1 || view.Tasks[0].Result != "Ready" || len(view.Office.Events) != 2 {
		t.Fatal("incomplete read-only view")
	}
	data, _ := json.Marshal(view)
	for _, secret := range []string{thread, f.id, j.Turn.Group, f.pc, "private-path", "private-file-id", key, j.Turn.RequestID, "@test.invalid", f.get().RoleProfiles["writer"].Prompt} {
		if strings.Contains(string(data), secret) {
			t.Fatal("private session data in visitor projection")
		}
	}
	file := view.Deliverables[0]
	if file.PreviewURL == "" || file.DownloadURL != "" || file.Archive != "" {
		t.Fatal("visitor got wrong media permissions")
	}
	f.lender.call("GET", file.PreviewURL, nil, 200, nil)
	f.lender.call("GET", file.PreviewURL+"?download=1", nil, 404, nil)
	f.lender.call("GET", "/api/collaborations/"+f.id+"/artifacts/"+key, nil, 404, nil)
	noRoom := browser(t, f.b.base, "no-room")
	noRoom.call("GET", path, nil, 404, nil)
	f.lender.call("POST", "/api/collaborations/"+token+"/office/messages", officeInput{RequestID: uuid(), Text: "test"}, 404, nil)
	toggle(false)
	f.lender.call("GET", path, nil, 404, nil)
	f.lender.call("GET", file.PreviewURL, nil, 404, nil)
	if toggle(true) == token {
		t.Fatal("revoked visit grant reused")
	}
	f.lender.call("GET", path, nil, 404, nil)
}

func TestOfficeExchangeFlowDeliveryAndVisit(t *testing.T) {
	f := newTestLoan(t)
	open := true
	var r collaborationRun
	f.b.call("POST", "/api/collaborations", collaborationCreate{Title: "Workflow", Goal: "Overview", RequestID: uuid(), Outsourcing: &open, AllowVisits: true, DeviceID: f.pc}, 202, &r)
	flow := "/api/collaborations/" + r.ID
	if r.FlowRoom == nil || !r.FlowRoom.Outsourcing || r.FlowRoom.VisitID == "" {
		t.Fatal("missing workflow exchange configuration")
	}
	f.listing = r.FlowRoom.PublicID
	f.finish(f.next(""), `{"tasks":[{"id":"write","title":"Write","role":"writer","detail":"PRIVATE notes","device_id":"`+f.pc+`","dependencies":[]},{"id":"review","title":"Edit","role":"reviewer","detail":"write an edit","device_id":"`+f.pc+`","dependencies":["write"]}]}`)
	get := func() collaborationRun {
		var next collaborationRun
		f.b.call("GET", flow, nil, 200, &next)
		return next
	}
	r = get()
	if len(r.Tasks) != 2 {
		t.Fatalf("bad plan %s", r.Error)
	}
	input := f.offer("writer")
	var receipt map[string]string
	f.lender.call("POST", exchangePath+"/offers", input, 202, &receipt)
	f.seat = receipt["id"]
	pending := func(b *testBrowser) int {
		var count map[string]int
		b.call("GET", exchangePath+"?pending=1", nil, 200, &count)
		if len(count) != 1 {
			t.Fatal("badge contained more than the count")
		}
		return count["pending"]
	}
	if pending(f.b) != 1 || pending(f.lender) != 0 {
		t.Fatal("wrong account notified of the offer")
	}
	f.act(f.b, "join", 200)
	r = get()
	delegate := exchangePath + "/rooms/" + r.ID + "/tasks/write"
	body := map[string]any{"revision": r.Revision, "seat": f.seat, "brief": "Public brief"}
	f.lender.call("PUT", delegate, body, 404, nil)
	f.b.call("PUT", delegate, body, 202, nil)
	r = get()
	if !r.Tasks[0].OfficeGuest || r.RoleProfiles[f.seat].Name != "" {
		t.Fatal("guest assignment polluted planner roster")
	}
	edits := newCollaborationTasks(collaborationTaskSpecs(r.Tasks))
	if err := r.keepFlowAssignments(r.Tasks, edits); err != nil || !edits[0].OfficeGuest {
		t.Fatal("a draft edit dropped the existing contract")
	}
	edits[0].Detail = "Another assignment"
	if r.keepFlowAssignments(r.Tasks, edits) == nil {
		t.Fatal("silent reuse or loss of a contract after a spec change")
	}
	if exchangeView(f.lender).Outgoing[0].Assignment != "" || pending(f.lender) != 0 || pending(f.b) != 0 {
		t.Fatal("draft sent to lender before start")
	}
	var visit collaborationRun
	f.lender.call("GET", exchangePath+"/visits/"+r.FlowRoom.VisitID, nil, 200, &visit)
	if visit.Office != nil || visit.FlowRoom == nil || visit.Tasks[0].DeviceID != "" || visit.Tasks[0].GuestBrief != "" || visit.Tasks[0].Detail != "" || visit.Tasks[0].ID != visit.Tasks[1].Dependencies[0] {
		t.Fatal("unsafe or broken workflow visitor graph")
	}
	f.b.call("POST", flow+"/start", map[string]int{"revision": r.Revision}, 202, nil)
	if len(f.jobs()) != 0 {
		t.Fatal("delegated task duplicated locally")
	}
	v := exchangeView(f.lender).Outgoing[0]
	if v.Assignment != "Public brief" || pending(f.lender) != 1 {
		t.Fatalf("contractor got wrong input: %q", v.Assignment)
	}
	j := f.start(v)
	if pending(f.lender) != 0 {
		t.Fatal("work in progress is not actionable")
	}
	f.s.finishCollaborationJob(j, collaborationTurnResult{Text: "Awaiting review", ThreadID: "loan-thread"}, "")
	f.jobs()
	f.lender.call("POST", exchangePath+"/offers/"+f.seat, officeLoanAction{Action: "publish", WorkID: v.WorkID, Text: "published first draft"}, 200, nil)
	if pending(f.lender) != 0 {
		t.Fatal("delivery still pending after publication")
	}
	review := f.next("review")
	if !strings.Contains(review.Turn.Input, "published first draft") {
		t.Fatal("downstream reviewer missed guest work")
	}
	f.finish(review, "reviewed")
	f.finish(f.next(""), "Summary")
	if r = get(); r.Status != "completed" || !r.Tasks[0].OfficeGuest {
		t.Fatalf("flow failed %s %s", r.Status, r.Error)
	}
}

func TestOfficeFlowBranchAndDeparture(t *testing.T) {
	r := collaborationRun{Status: "running", FlowRoom: newFlowRoom("en", true)}
	r.admitGuest("seat-id", roleProfile{Role: "writer", Name: "Writer"})
	r.Tasks = newCollaborationTasks([]collaborationTaskSpec{
		{ID: "review"},
		{ID: "write", GateDependencies: []collaborationGateDependency{{GateID: "approval", Outcome: "pass"}}},
	})
	r.Tasks[0].Status = "completed"
	task := &r.Tasks[1]
	task.GuestSeat, task.OfficeGuest, task.GuestRequest = "seat-id", true, "work"
	r.Gates = newCollaborationGates([]collaborationGateSpec{{ID: "approval", Title: "Approve", SourceTaskID: "review"}})
	if work, _ := r.guestWork("seat-id"); work != "" {
		t.Fatal("brief disclosed before the gate was resolved")
	}
	r.Gates[0].Status, r.Gates[0].Outcome = "resolved", "fail"
	if work, _ := r.guestWork("seat-id"); work != "" {
		t.Fatal("opposite branch was exposed")
	}
	r.Gates[0].Outcome = "pass"
	if work, _ := r.guestWork("seat-id"); work != "work" {
		t.Fatal("ready branch unavailable")
	}
	r.Status = "draft"
	r.removeOfficeMember(1)
	if !r.Tasks[1].OfficeGuest || r.Tasks[1].Status != "blocked" {
		t.Fatal("departed contractor silently converted to local work")
	}
}

func TestOfficeClosesGrantsAndVisibility(t *testing.T) {
	f := newTestLoan(t)
	f.join()
	v := f.assign()
	j := f.start(v)
	set := func(on bool) {
		r := f.get()
		f.b.call("PUT", exchangePath+"/rooms/"+r.ID, map[string]any{"revision": r.Revision, "open": on}, 202, nil)
	}
	set(false)
	f.jobs()
	if r := f.get(); len(r.Office.Members) != 1 || len(exchangeView(f.lender).Rooms) != 1 || r.Tasks[0].Status != "canceled" {
		t.Fatal("closing did not revoke visibility and pending work")
	}
	f.s.finishCollaborationJob(j, collaborationTurnResult{Stopped: true}, "")
	set(true)
	if x := exchangeView(f.lender); x.Reserved != 0 || len(x.Outgoing) != 0 || f.get().Office.PublicID == f.listing {
		t.Fatal("stale membership after reopening")
	}
	f.lender.call("POST", exchangePath+"/offers", f.offer("writer"), 400, nil)
}

func TestOfficeVisitPrivateResultsAndPublicVotes(t *testing.T) {
	f := newTestLoan(t)
	f.hire("writer", "reviewer")
	f.b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: f.pc, Capacity: 1}}}, 200, nil)
	entry := officeFolio{ID: uuid(), Title: "restricted-record", Scope: officeScope{DeviceID: f.pc}}
	f.s.store.mu.Lock()
	key := folioFolder(f.s.store.data.Collaborations[f.id].Group, entry.Scope)
	err := f.s.saveLibraryLocked(key, []officeFolio{entry})
	f.s.store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	office := f.path + "/office"
	pin := officeLibraryInput{Action: "pin", Scope: entry.Scope, ID: entry.ID}
	f.b.call("POST", office+"/library", pin, 200, nil)
	f.b.call("PUT", exchangePath+"/rooms/"+f.id, map[string]any{"revision": f.get().Revision, "allow_visits": true}, 202, nil)
	token := f.get().Office.VisitID
	path := exchangePath + "/visits/" + token
	check := func() collaborationRun {
		t.Helper()
		var view collaborationRun
		f.lender.call("GET", path, nil, 200, &view)
		raw, _ := json.Marshal(view)
		for _, secret := range []string{"restricted-", entry.ID, f.pc, "office_libraries", "meters", "references", "pins", "work_scopes"} {
			if strings.Contains(string(raw), secret) {
				t.Fatal("private state in visit", secret)
			}
		}
		return view
	}
	f.send("@" + f.get().RoleProfiles["writer"].Name + " restricted-work")
	j := f.next("writer")
	imageID := hashToken("restricted-media")
	archive := f.id + "/artifacts/" + imageID
	dir := f.s.archiveDirectory(j.Turn.Group, f.id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, imageID), []byte("restricted-image"), 0600); err != nil {
		t.Fatal(err)
	}
	f.finish(j, "restricted-delivery", ChatFile{ID: "restricted-id", Name: "restricted-file.png", MIME: "image/png", Archive: archive})
	f.jobs()
	if r := check(); len(r.Tasks) > 0 || len(r.Deliverables) > 0 || r.Office.Messages[0].Text != "🔒" {
		t.Fatal("private delivery exposed")
	}
	url := path + "/media/" + visitKey(token, archive)
	f.lender.call("GET", url, nil, 404, nil)
	f.send("restricted-question")
	f.finish(f.next(""), `{"reply":"restricted-summary"}`)
	f.jobs()
	if r := check(); r.Summary != "" || r.Office.Messages[1].Text != "🔒" || f.get().Summary != "restricted-summary" {
		t.Fatal("private assistant reply was exposed or removed")
	}
	f.lender.call("GET", url, nil, 404, nil)
	pin.Action = "unpin"
	f.b.call("POST", office+"/library", pin, 200, nil)
	meeting := officeInput{RequestID: uuid(), Text: "Open vote", Meeting: &officeMeeting{Kind: "vote", Participants: []string{"writer", "reviewer"}}}
	f.b.call("POST", office+"/messages", meeting, 202, nil)
	for _, id := range meeting.Meeting.Participants {
		f.finish(f.next(id), "Ready")
	}
	for range 2 {
		jobs := f.jobs()
		if len(jobs) != 1 {
			t.Fatal("second round missing")
		}
		f.finish(jobs[0], `{"choice":"yes","reason":"Agreed"}`)
	}
	f.finish(f.next(""), "Public minutes")
	if r := check(); r.Summary != "Public minutes" || len(r.Tasks) != 4 || r.Tasks[2].OfficeChoice != "yes" || !r.Tasks[2].OfficeResponse || len(r.Office.Messages) != 3 || r.Office.Messages[2].Meeting == nil || r.Office.Messages[2].Meeting.Participants[0] != visitKey(token, "writer") || r.History[1].Summary != "" {
		t.Fatal("public meeting lost the tally, or a private phase was exposed")
	}
}
