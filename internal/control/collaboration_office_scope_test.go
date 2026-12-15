package control

import (
	"slices"
	"strings"
	"testing"
)

func testScopeDevice(t *testing.T, f *officeFixture) officeScope {
	t.Helper()
	var d struct {
		ID string `json:"device_id"`
	}
	f.b.call("POST", "/api/devices", map[string]string{"name": "Build PC"}, 201, &d)
	f.b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: f.pc, Capacity: 2}, {DeviceID: d.ID, Capacity: 2}}}, 200, nil)
	f.s.store.mu.Lock()
	f.s.store.data.Devices[d.ID].Projects = []Project{{ID: "build", Name: "Release", Path: "D:/build"}, {ID: "legacy", Name: "Legacy", Path: "D:/legacy"}}
	f.s.store.mu.Unlock()
	return officeScope{DeviceID: d.ID, ProjectID: "build"}
}

func TestOfficeScopeRoutingAndHiring(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer")
	target := testScopeDevice(t, f)
	all := map[string]bool{f.pc: true, target.DeviceID: true}
	reserve := func(task string) collaborationJob {
		t.Helper()
		jobs := f.s.reserveCollaborations(all)
		if len(jobs) != 1 || jobs[0].TaskID != task {
			t.Fatalf("unexpected reservations for %q: %d", task, len(jobs))
		}
		return jobs[0]
	}
	members, messages := f.path+"/office/members", f.path+"/office/messages"
	seed := f.send("Private default question")
	home := f.finish(f.next(""), `{"reply":"Home only"}`)
	for _, scope := range []officeScope{{DeviceID: "missing"}, {DeviceID: target.DeviceID, ProjectID: "unknown"}, {DeviceID: f.pc, ProjectID: target.ProjectID}} {
		f.b.call("POST", members, map[string]any{"id": "writer", "version": 1, "scope": scope}, 409, nil)
		f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "bad target", Scope: &scope}, 409, nil)
	}
	f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "@Writer check", Scope: &target}, 409, nil)
	in := officeInput{RequestID: uuid(), Text: "Prepare the release note", Scope: &target, Focus: "docs/releases"}
	f.b.call("POST", messages, in, 202, nil)
	dupe := in
	dupe.Scope = nil
	dupe.Focus = ""
	f.b.call("POST", messages, dupe, 409, nil)
	if len(f.jobs()) != 0 {
		t.Fatal("offline target fell back to the primary PC")
	}
	planner := reserve("")
	if planner.Turn.ThreadID != "" || planner.Turn.DeviceID != target.DeviceID || planner.Turn.ProjectID != target.ProjectID ||
		strings.Contains(planner.Turn.Input, seed.Text) || !strings.Contains(planner.Turn.Input, in.Focus) || !strings.Contains(planner.Turn.Input, `["writer",`) {
		t.Fatal("planner leaked context, lost focus or could not recruit a scoped duplicate")
	}
	assistant := f.finish(planner, `{"reply":"Hire a local Writer?","suggest_hires":["writer"]}`)
	got := f.get()
	if len(got.Office.Messages[1].Suggestions) != 1 || len(got.Office.Members) != 2 {
		t.Fatal("missing scope request or unauthorized hire")
	}
	hire := map[string]any{"id": "writer", "version": 1, "scope": target}
	f.b.call("POST", members, hire, 202, nil)
	f.b.call("POST", members, hire, 200, nil)
	got = f.get()
	seat := got.Office.Members[2]
	if seat == "writer" || got.memberScope(seat) != target || got.RoleProfiles[seat].Name == got.RoleProfiles["writer"].Name {
		t.Fatal("scoped seat identity collided")
	}
	if len(f.s.reserveCollaborations(all)) != 0 {
		t.Fatal("hiring started work without consent")
	}
	f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "@all revise", Scope: &target}, 202, nil)
	first := reserve(seat)
	got = f.get()
	if !slices.Equal(got.Office.Messages[2].Members, []string{seat}) || !slices.Equal(got.Office.Messages[2].Mentions, []string{seat}) || !got.matchesOfficeJob(first) || first.Turn.DeviceID != target.DeviceID || first.Turn.ProjectID != target.ProjectID {
		t.Fatal("scoped broadcast exceeded selected project")
	}
	wrong := first
	wrong.Turn.DeviceID = f.pc
	if got.matchesOfficeJob(wrong) {
		t.Fatal("mismatched device passed preflight")
	}
	wrong = first
	wrong.Turn.ExpectedProjectID = "legacy"
	if got.matchesOfficeJob(wrong) {
		t.Fatal("wrong resumed project passed preflight")
	}
	f.send("Back to the primary")
	f.finish(first, "Release text")
	if len(f.s.reserveCollaborations(all)) != 0 {
		t.Fatal("unexpected extra worker")
	}
	j := reserve("")
	if j.Turn.DeviceID != f.pc || j.Turn.ThreadID != home || strings.Contains(j.Turn.Input, "Release text") {
		t.Fatal("default context was not restored")
	}
	f.finish(j, `{"reply":"Ready"}`)
	f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "follow up", Scope: &target}, 202, nil)
	j = reserve("")
	if j.Turn.DeviceID != target.DeviceID || j.Turn.ThreadID != assistant {
		t.Fatal("wrong scope resumed")
	}
	f.finish(j, `{"assignments":[{"member_id":"writer","detail":"escape scope"}]}`)
	if len(f.s.reserveCollaborations(all)) != 0 || f.get().Status != "failed" {
		t.Fatal("model assigned a member outside the scope")
	}
}

func TestOfficeScopeRejectsGuestsAndOtherAccounts(t *testing.T) {
	f := newTestLoan(t)
	f.join()
	room := f.get()
	scope := room.defaultScope()
	f.b.call("POST", f.path+"/office/messages", officeInput{RequestID: uuid(), Text: "@" + room.RoleProfiles[f.seat].Name + " hello", Scope: &scope, ShareWith: []string{f.seat}}, 409, nil)
	f.lender.call("POST", f.path+"/office/members", map[string]any{"id": "writer", "version": 1, "scope": scope}, 404, nil)
	f.b.call("POST", f.path+"/office/messages", officeInput{RequestID: uuid(), Text: "hello", Focus: "private"}, 400, nil)
}
