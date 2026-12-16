package control

import (
	"strings"
	"testing"
)

func singleFixture(t *testing.T, template string) *officeFixture {
	t.Helper()
	f := newTestOffice(t, "en")
	in := collaborationCreate{SingleAgent: true, TemplateID: template, DeviceID: f.pc, RequestID: uuid(), Title: "Shared", AccessMode: collaborationTaskScoped}
	if template != officeTemplateID {
		in.Goal = "Draft and review"
	}
	var run collaborationRun
	f.b.call("POST", "/api/collaborations", in, 202, &run)
	if !run.SingleAgent {
		t.Fatal("missing single agent setting")
	}
	f.b.call("POST", "/api/collaborations", in, 200, nil)
	in.SingleAgent = false
	f.b.call("POST", "/api/collaborations", in, 409, nil)
	f.id, f.path = run.ID, "/api/collaborations/"+run.ID
	return f
}

func TestSingleAgentWorkflow(t *testing.T) {
	f := singleFixture(t, defaultCollaborationTemplateID)
	plan := f.next("")
	id := f.finish(plan, `{"tasks":[{"id":"a","role":"analyst","title":"A","detail":"Check","device_id":"`+f.pc+`","dependencies":[]},{"id":"b","role":"implementer","title":"B","detail":"Edit","device_id":"`+f.pc+`","dependencies":[]}]}`)
	draft := f.get()
	if draft.Status != "draft" || len(draft.Tasks) != 2 {
		t.Fatalf("unexpected draft: %s", draft.Error)
	}
	f.b.call("POST", f.path+"/start", map[string]int{"revision": draft.Revision}, 202, nil)
	a := f.next("a")
	if a.Turn.ThreadID != id || !a.Turn.ReadOnly || !strings.Contains(a.Turn.Input, "Single agent · analyst") || len(f.jobs()) != 0 {
		t.Fatal("analyst did not reserve the shared thread exclusively")
	}
	f.finish(a, "Checked")
	b := f.next("b")
	if b.Turn.ThreadID != id || b.Turn.ReadOnly || a.Turn.RequestID == b.Turn.RequestID || !strings.Contains(b.Turn.Input, "Single agent · implementer") {
		t.Fatal("implementer must have its own role, receipt and access policy")
	}
	f.finish(b, "Edited")
	end := f.next("")
	if end.Turn.ThreadID != id || !end.Turn.ReadOnly || !strings.Contains(end.Turn.Input, "coordinator · summary") {
		t.Fatal("summary must switch back")
	}
	f.finish(end, "Summary")
	r := f.get()
	if r.Status != "completed" || r.Tasks[0].Result != "Checked" || r.Tasks[1].Result != "Edited" || r.Tasks[0].ThreadID != r.ThreadID || r.Tasks[1].ThreadID != r.ThreadID {
		t.Fatal("role results lost")
	}
}

func TestSingleAgentOfficeDirectAndUnknown(t *testing.T) {
	f := singleFixture(t, officeTemplateID)
	f.hire("writer", "reviewer")
	f.send("@all work")
	a := f.next("writer")
	if a.Turn.ThreadID != "" || len(f.jobs()) != 0 {
		t.Fatal("created two initial threads")
	}
	id := f.finish(a, "draft")
	b := f.next("reviewer")
	if b.Turn.ThreadID != id || f.get().ThreadID != id {
		t.Fatal("direct assignment did not bind shared thread")
	}
	f.finish(b, "review")
	f.jobs()
	f.send("Check with both")
	plan := f.next("")
	if plan.Turn.ThreadID != id {
		t.Fatal("coordinator lost direct conversation")
	}
	f.finish(plan, `{"assignments":[{"member_id":"writer","detail":"Revise"},{"member_id":"reviewer","detail":"Review"}]}`)
	c := f.next("writer")
	f.s.finishCollaborationJob(c, collaborationTurnResult{ThreadID: id, Unknown: true}, "unknown")
	if len(f.jobs()) != 0 || f.get().Status != "unknown" || len(f.jobs()) != 0 {
		t.Fatal("uncertain turn must block later roles")
	}
}

func TestSingleAgentMeeting(t *testing.T) {
	f := singleFixture(t, officeTemplateID)
	f.hire("writer", "reviewer")
	f.b.call("POST", f.path+"/office/messages", officeInput{Text: "Motion", RequestID: uuid(), Meeting: &officeMeeting{Kind: "vote", Participants: []string{"writer", "reviewer"}}}, 202, nil)
	id := ""
	for i, answer := range []string{"proposal", "risk", `{"choice":"yes","reason":"A"}`, `{"choice":"no","reason":"B"}`, "minutes"} {
		jobs := f.jobs()
		if len(jobs) != 1 || jobs[0].Turn.ThreadID != id || !jobs[0].Turn.ReadOnly || jobs[0].Turn.FullAccess || len(f.jobs()) != 0 {
			t.Fatalf("turn %d must run alone in the same read-only session", i)
		}
		id = f.finish(jobs[0], answer)
	}
	r := f.get()
	if r.Status != "completed" || r.Summary != "minutes" || r.Tasks[2].OfficeChoice != "yes" || r.Tasks[3].OfficeChoice != "no" {
		t.Fatal("votes lost")
	}
}

func TestSingleAgentIsolation(t *testing.T) {
	run := &collaborationRun{SingleAgent: true, DeviceID: "pc", ProjectID: "a", ThreadID: "main"}
	worker := collaborationTask{collaborationTaskSpec: collaborationTaskSpec{DeviceID: "pc", ProjectID: "b"}}
	if !run.reserveSharedRole(&worker) || worker.ThreadID != "" {
		t.Fatal("cross-project reuse")
	}
	worker.ThreadID = "secondary"
	worker.Status = "completed"
	run.Tasks = []collaborationTask{worker}
	worker.ThreadID = ""
	if !run.reserveSharedRole(&worker) || worker.ThreadID != "secondary" {
		t.Fatal("secondary scope not reused")
	}
	worker.ProjectID, worker.ThreadID, worker.Blind = "a", "", true
	if !run.reserveSharedRole(&worker) || worker.ThreadID != "" {
		t.Fatal("blind review can see main thread")
	}
	run.Office = &officeState{Messages: []officeMessage{{Private: true}}}
	if run.sharedRoles() {
		t.Fatal("private material shared")
	}
	run.Office.Messages[0] = officeMessage{}
	run.Office.Messages[0].Meeting = &officeMeeting{Kind: "vote"}
	if !run.sharedRoles() {
		t.Fatal("single agent vote did not share context")
	}
}
