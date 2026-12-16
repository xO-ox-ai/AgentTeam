package control

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRoleCatalogAndScopedAction(t *testing.T) {
	run := &collaborationRun{SingleAgent: true, RoleProfiles: map[string]roleProfile{
		"writer": {Name: "Writer", Role: "writer", Prompt: "Draft text\nFull procedure 75792"},
	}, ConnectionIDs: []string{"abc", "def"}}
	task := collaborationTask{collaborationTaskSpec: collaborationTaskSpec{ID: "writer", Role: "writer", ThreadID: "shared", ExecutionMode: "workspace"}, RequestID: "q", Status: "completed", Result: `{"connection_read":1}`}
	if strings.Contains(run.planningRoleNames(), "75792") || !strings.Contains(run.workerPrompt(&task), "75792") {
		t.Fatal("role procedure must be loaded only on demand")
	}
	if !run.acceptRoleAction(&task) || task.Status != "queued" || len(task.Attempts) != 1 || task.Attempts[0].RequestID != "q" || !task.InspectionPending {
		t.Fatal("valid tool request not checkpointed")
	}
	task.Result, task.Status = `{"connection_read":1}`, "completed"
	if run.acceptRoleAction(&task) || task.Status != "failed" {
		t.Fatal("repeat read")
	}
	for _, text := range []string{`{"connection_read":2,"command":"unused"}`, `{"connection_read":0}`, `{"connection_read":1,"connection_read":2}`, `{"connection_read":99}`} {
		task.Status, task.Result = "completed", text
		if run.acceptRoleAction(&task) || task.Status != "failed" {
			t.Fatal("accepted invalid parameters")
		}
	}
	task.Status, task.Result = "unknown", `{"connection_read":2}`
	if run.acceptRoleAction(&task) || task.Status != "unknown" {
		t.Fatal("replayed unknown response")
	}
	task.OfficeGuest = true
	if run.allowsConnectionRead(&task) {
		t.Fatal("guest received tools")
	}
	task.OfficeGuest, task.ExecutionMode = false, "response"
	if run.allowsConnectionRead(&task) {
		t.Fatal("response-only task received tools")
	}
}

func TestSingleAgentRoleChoiceAndInspection(t *testing.T) {
	f := singleFixture(t, officeTemplateID)
	f.hire("writer", "reviewer", "analyst")
	f.send("@all work")
	first := f.next("writer")
	// Simulate an already authorized catalogue without making a network request.
	f.s.store.mu.Lock()
	f.s.store.data.Collaborations[f.id].ConnectionIDs = []string{"one"}
	f.s.store.mu.Unlock()
	id := f.finish(first, `{"connection_read":1}`)
	next := f.next("writer")
	if next.Turn.ThreadID != id || next.Turn.RequestID == first.Turn.RequestID || len(f.jobs()) != 0 {
		t.Fatal("lost tool continuation or reused request ID")
	}
	f.finish(next, `{"role_result":"checked","next_task":"analyst"}`)
	analyst := f.next("analyst")
	if analyst.Turn.ThreadID != id || f.get().Tasks[0].Result != "checked" {
		t.Fatal("role suggestion lost result or new thread created")
	}
	f.finish(analyst, "analyzed")
	f.finish(f.next("reviewer"), "reviewed")
	if len(f.jobs()) != 0 || f.get().Status != "completed" {
		t.Fatal("role loop failed to settle")
	}
}

func TestConnectionVisitProjectionAfterRevocation(t *testing.T) {
	f := newTestLoan(t)
	open := true
	var flow collaborationRun
	f.b.call("POST", "/api/collaborations", collaborationCreate{Title: "Workflow", Goal: "private", RequestID: uuid(), Outsourcing: &open, AllowVisits: true, DeviceID: f.pc}, 202, &flow)
	for _, id := range []string{f.id, flow.ID} {
		f.s.store.mu.Lock()
		room := f.s.store.data.Collaborations[id]
		room.ConnectionIDs = []string{"scoped"}
		room.ConnectionContext = true
		room.Summary = "private"
		room.listing().VisitID = uuid()
		room.listing().Messages = []officeMessage{{officeInput: officeInput{Text: "private"}}}
		room.History = []collaborationPhase{{Summary: "private"}}
		room.Tasks = []collaborationTask{{Result: "private"}}
		path := exchangePath + "/visits/" + room.listing().VisitID
		f.s.store.mu.Unlock()
		for _, revoked := range []bool{false, true} {
			if revoked {
				f.s.store.mu.Lock()
				room.ConnectionIDs = nil
				f.s.store.mu.Unlock()
			}
			var view collaborationRun
			f.lender.call("GET", path, nil, 200, &view)
			if view.Status == "" || view.Goal != "" || view.Summary != "" || view.listing() == nil || len(view.listing().Messages)+len(view.History)+len(view.Tasks)+len(view.Deliverables)+len(view.ConnectionIDs) != 0 {
				t.Fatal("visitor could access connection context")
			}
			f.s.store.mu.Lock()
			if len(room.listing().Messages) != 1 || room.Summary != "private" || len(room.History) != 1 || len(room.Tasks) != 1 {
				f.s.store.mu.Unlock()
				t.Fatal("owner context was mutated by visitor")
			}
			f.s.store.mu.Unlock()
		}
	}
}

func TestConnectionContract(t *testing.T) {
	var view connectionView
	if json.Unmarshal([]byte("{}"), &view) != nil || !view.ReadOnly {
		t.Fatal("unknown access must default to read-only")
	}
	form := connectionInput{connectionTarget: connectionTarget{Kind: "postgres", Host: "db.example.org", Database: "reports", Username: "reader"}, Name: "Reports", Secret: "only a fixture"}
	if !form.normalize() || form.ReadOnly == nil || !*form.ReadOnly || form.Scope != "public" || form.Port != 5432 {
		t.Fatal("unsafe defaults")
	}
	for _, host := range []string{"", "https://db.example.org", "db.example.org@other", "host:22", "../localhost", "user\npass"} {
		v := form
		v.Host = host
		if v.normalize() {
			t.Fatalf("accepted host %q", host)
		}
	}
	form.Secret = "sk-" + strings.Repeat("x", 30)
	if form.normalize() {
		t.Fatal("provider key")
	}
	if validConnectionIDs([]string{"x", "x"}) || validConnectionIDs([]string{"a", "b", "c", "d", "e", "f", "g"}) {
		t.Fatal("ambiguous grant")
	}
}
