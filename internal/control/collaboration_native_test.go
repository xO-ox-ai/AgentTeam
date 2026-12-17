package control

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentteam/internal/relay"
)

const fixtureToolMarker = "role-tool-fixture-51769"

func serveNativeRoleFixture(t *testing.T, body []byte, calls *atomic.Int32, send func(string, map[string]any), response map[string]any) bool {
	if !bytes.Contains(body, []byte(fixtureToolMarker)) {
		return false
	}
	t.Helper()
	for _, word := range []string{"connection_inspect", "revise_plan", "find_role"} {
		if !bytes.Contains(body, []byte(word)) {
			t.Errorf("missing %s in tool fixture", word)
		}
	}
	if bytes.Contains(body, []byte("private_fixture_slot_id")) {
		t.Error("exposed private connection ID")
	}
	n := calls.Add(1)
	name, args := "connection_inspect", `{"slot":1}`
	if n >= 4 && !bytes.Contains(body, []byte("fixture-observation-197")) {
		t.Error("missing authorized observation")
	}
	switch n {
	case 1:
		name, args = "find_role", `{"query":"往来会计"}`
	case 2:
		if !bytes.Contains(body, []byte("payables")) {
			t.Error("missing specialist lookup")
		}
		return false
	case 3:
	case 4:
		name, args = "revise_plan", `{"reason":"unexpected count","order":["verify"],"verify_task":"verify","verify":"compare the count"}`
	case 5:
		if !bytes.Contains(body, []byte("scheduler will recheck")) {
			t.Error("missing plan proposal receipt")
		}
		return false
	default:
		t.Error("native callback unexpectedly repeated")
		return false
	}
	id := fmt.Sprintf("fc_fixture%d", n)
	item := map[string]any{"id": id, "call_id": fmt.Sprintf("call_fixture%d", n), "name": name, "arguments": "", "type": "function_call", "status": "in_progress"}
	send("response.output_item.added", map[string]any{"output_index": 0, "item": item})
	send("response.function_call_arguments.delta", map[string]any{"item_id": id, "output_index": 0, "delta": args})
	send("response.function_call_arguments.done", map[string]any{"item_id": id, "output_index": 0, "name": name, "arguments": args})
	item["arguments"], item["status"] = args, "completed"
	send("response.output_item.done", map[string]any{"output_index": 0, "item": item})
	response["status"], response["output"] = "completed", []any{item}
	response["usage"] = map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15, "input_tokens_details": map[string]int{"cached_tokens": 0}, "output_tokens_details": map[string]int{"reasoning_tokens": 0}}
	send("response.completed", map[string]any{"response": response})
	return true
}

// The official app-server and encrypted executor are real. The fixture
// replaces the provider and the final network read with deterministic input.
func exerciseOfficialRoleTools(t *testing.T, s *Server, priorID string, calls *atomic.Int32) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	s.store.mu.Lock()
	prior := s.store.data.Collaborations[priorID]
	run := testNativeRun(prior.Group, prior.DeviceID, prior.ProjectID)
	run.AccountID, run.Email = prior.AccountID, prior.Email
	planning := *run
	planning.Tasks = nil
	planning.Status, planning.CoordinatorStatus, planning.CoordinatorRequestID = "planning", "running", uuid()
	planning.RoleProfiles = map[string]roleProfile{"payables": initialRoleTemplates(time.Time{})["payables"].Versions[0]}
	s.store.data.Collaborations[run.ID] = &planning
	s.store.mu.Unlock()
	defer func() { s.store.mu.Lock(); delete(s.store.data.Collaborations, run.ID); s.store.mu.Unlock() }()
	plan := collaborationNewJob(&planning, "plan", "", collaborationTurn{Group: run.Group, DeviceID: run.DeviceID, ProjectID: run.ProjectID, RequestID: planning.CoordinatorRequestID, Input: fixtureToolMarker, ReadOnly: true})
	s.prepareNativeRoleTools(ctx, &planning, &plan)
	plan.addRoleInstructions(&planning, false)
	plan.Turn.OnThread = func(id string) { s.attachCollaborationThread(plan, id) }
	planned, err := s.executeCollaborationTurn(ctx, plan.Turn)
	if err != nil || planned.Unknown || calls.Load() != 2 || planned.ThreadID == "" || plan.Turn.tools == nil || plan.Turn.tools.ctx.Err() == nil {
		t.Fatalf("native planning lookup: %v, %d calls", err, calls.Load())
	}
	run.ThreadID, run.Tasks[0].ThreadID = planned.ThreadID, planned.ThreadID
	s.store.mu.Lock()
	s.store.data.Collaborations[run.ID] = run
	s.store.mu.Unlock()
	job := testNativeJob(run)
	job.Turn.ThreadID = planned.ThreadID
	s.prepareNativeRoleTools(ctx, run, &job)
	job.addRoleInstructions(run, true)
	scope := job.Turn.tools
	if scope == nil {
		t.Fatal("missing tool scope")
	}
	scope.grants[1] = connectionCommand{ID: run.ConnectionIDs[0], Version: 2}
	var inspected atomic.Int32
	scope.inspect = func(ctx context.Context, p browserSession, c connectionCommand) (connectionResult, connectionProblem) {
		inspected.Add(1)
		if p.Group != run.Group || c.ID != run.ConnectionIDs[0] || c.Version != 2 {
			t.Error("wrong connector target")
		}
		return connectionResult{Items: []string{"fixture-observation-197"}}, ""
	}
	job.Turn.OnThread = func(id string) { s.attachCollaborationThread(job, id) }
	result, err := s.executeCollaborationTurn(ctx, job.Turn)
	if err != nil || result.Unknown || result.TurnID == "" || result.ThreadID != planned.ThreadID || result.TurnID == planned.TurnID || calls.Load() != 5 || inspected.Load() != 1 || result.PlanProposal == nil {
		t.Fatalf("native callback outcome err=%v, unknown=%t, calls=%d, reads=%d, plan=%v", err, result.Unknown, calls.Load(), inspected.Load(), result.PlanProposal)
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	saved := s.store.data.Collaborations[run.ID]
	if !slices.Equal(saved.Tasks[0].Inspections, []int{1}) || saved.Tasks[0].InspectionPending || saved.Tasks[0].PlanChange != nil {
		t.Error("native read or plan receipt")
	}
	req := s.store.data.Requests[run.Group+"/"+job.Turn.RequestID]
	if req.TurnID != result.TurnID || req.ThreadID != threadKey(run.DeviceID, result.ThreadID) {
		t.Fatal("tool call crossed turn or thread")
	}
	if scope.ctx.Err() == nil {
		t.Error("completed grant was left active")
	}
	t.Log("Official executor looked up a specialist, then reused the same thread for one read and one plan proposal in the next turn")
}

func testNativeRun(group, device, project string) *collaborationRun {
	run := &collaborationRun{ID: uuid(), Group: group, DeviceID: device, ProjectID: project, Goal: fixtureToolMarker, AccountID: "test", Email: "test@example.test", SingleAgent: true, ConnectionIDs: []string{"private_fixture_slot_id", "second"}, Status: "running", Started: true, TemplateID: defaultCollaborationTemplateID}
	for _, id := range []string{"inspect", "write", "verify"} {
		run.Tasks = append(run.Tasks, collaborationTask{Status: "queued", collaborationTaskSpec: collaborationTaskSpec{ID: id, DeviceID: device, ProjectID: project, Title: id, Detail: id, Role: "analyst", ExecutionMode: collaborationModeWorkspace}})
	}
	run.Tasks[0].Status, run.Tasks[0].RequestID = "running", uuid()
	return run
}

func TestNativeRoleToolIsolationAndReceipts(t *testing.T) {
	s, _ := testServerWithoutMaintenance(t)
	run := testNativeRun("alpha", "device", "proj")
	d := Device{ID: run.DeviceID, Group: run.Group, TokenHash: "test-hash"}
	a := &app{}
	rt := s.runtime(d.ID)
	rt.app = a
	defer func() { rt.app = nil }()
	s.store.data.Collaborations = map[string]*collaborationRun{}
	job := testNativeJob(run)
	s.store.data.Devices[d.ID] = &d
	key := threadKey(d.ID, "thread")
	s.store.data.Threads[key] = &Thread{Group: d.Group, DeviceID: d.ID, ID: "thread", RoleTools: toolObserve | toolPlan, ActiveTurnID: "turn", Status: "running", ProjectID: run.ProjectID}
	req := Request{ID: job.Turn.RequestID, ThreadID: key, TurnID: "turn", Status: "accepted"}
	reqKey := run.Group + "/" + req.ID
	s.store.data.Requests[reqKey] = req
	run.Tasks[0].ThreadID = "thread"
	s.store.data.Collaborations[run.ID] = run
	s.prepareNativeRoleTools(context.Background(), run, &job)
	job.addRoleInstructions(run, true)
	scope := job.Turn.tools
	if scope == nil || !strings.Contains(job.Turn.Input, "call revise_plan") || strings.Contains(job.Turn.Input, "role_result") {
		t.Fatal("wrong tool instruction")
	}
	scope.bind(a, "thread")
	defer scope.release()
	scope.grants[1] = connectionCommand{ID: run.ConnectionIDs[0], Version: 3}
	scope.grants[2] = connectionCommand{ID: run.ConnectionIDs[1], Version: 3}
	reads := 0
	scope.inspect = func(ctx context.Context, p browserSession, cmd connectionCommand) (connectionResult, connectionProblem) {
		reads++
		if _, ok := ctx.Deadline(); !ok || p.AccountID != run.AccountID || cmd.Version != 3 {
			t.Fatal("lost identity, version, or timeout")
		}
		live := s.store.data.Collaborations[run.ID]
		if len(live.Tasks[0].Inspections) != reads {
			t.Fatal("read before receipt")
		}
		if reads == 2 {
			live.ConnectionIDs = nil
		}
		return connectionResult{Items: []string{"untrusted-value"}, Connections: []connectionView{{Name: "must-not-appear"}}}, ""
	}
	call := roleToolCall{ThreadID: "thread", TurnID: "turn", CallID: "read", Tool: "connection_inspect", Arguments: []byte(`{"slot":1}`)}
	deny := func(c roleToolCall) {
		t.Helper()
		if s.executeRoleTool(scope, d, a, c) != "" {
			t.Fatal("denial failed")
		}
	}
	bad := call
	bad.TurnID = "old"
	deny(bad)
	bad = call
	bad.ThreadID = "other"
	deny(bad)
	s.store.data.Threads[key].Status = "unknown"
	deny(call)
	s.store.data.Threads[key].Status = "running"
	req.Status = "unknown"
	s.store.data.Requests[reqKey] = req
	deny(call)
	req.Status = "accepted"
	s.store.data.Requests[reqKey] = req
	run.CancelRequested = true
	deny(call)
	run.CancelRequested = false
	run.Tasks[0].Blind = true
	deny(call)
	run.Tasks[0].Blind = false
	run.AccountID = "other"
	deny(call)
	run.AccountID = scope.job.Principal.AccountID
	if s.executeRoleTool(scope, Device{ID: d.ID, Group: d.Group, TokenHash: "revoked"}, a, call) != "" || s.executeRoleTool(scope, d, &app{}, call) != "" {
		t.Fatal("stale session")
	}
	for i, text := range []string{`{"slot":0}`, `{"slot":5}`, `{"slot":1,"extra":""}`, `{"slot":1,"slot":2}`, `{"Slot":1}`} {
		bad = call
		bad.CallID = fmt.Sprint(i)
		bad.Arguments = []byte(text)
		deny(bad)
	}
	if reads != 0 {
		t.Fatal("read without authorization")
	}
	got := s.executeRoleTool(scope, d, a, call)
	if reads != 1 || !strings.Contains(got, "untrusted-value") || strings.Contains(got, "must-not-appear") {
		t.Fatal("missing or excessive observation", got)
	}
	deny(call)
	call.Arguments = []byte(`{"slot":2}`)
	deny(call)
	call.CallID = "new"
	call.Arguments = []byte(`{"slot":1}`)
	deny(call)
	call.CallID = "second"
	call.Arguments = []byte(`{"slot":2}`)
	deny(call)
	if reads != 2 {
		t.Fatal("revocation during I/O was not tested")
	}
	scope.release()
	if len(a.roleScopes) != 0 || scope.ctx.Err() == nil {
		t.Fatal("tool authority survived the turn")
	}
}

func TestNativeRolePlanningLookup(t *testing.T) {
	run := testNativeRun("a", "d", "p")
	run.RoleProfiles = map[string]roleProfile{}
	for id, v := range initialRoleTemplates(time.Time{}) {
		run.RoleProfiles[id] = v.Versions[0]
	}
	text := lookupSpecialists(run, "合同")
	if !strings.Contains(text, "legal") || strings.Contains(text, "实际触发") || strings.Contains(text, "payables") || lookupSpecialists(run, "") != "" {
		t.Fatal("lookup exposed procedures or unrelated options", text)
	}
}

func TestPlanChangeScopeAndOrder(t *testing.T) {
	run := testNativeRun("a", "d", "p")
	first := &run.Tasks[0]
	first.Status = "completed"
	change := &rolePlanChange{Reason: "The sample changed", Order: []string{"verify", "write"}, VerifyTask: "verify", Verify: "Check the revised total"}
	if !run.validChange(first, change) {
		t.Fatal("valid change refused")
	}
	run.Tasks[2].ProjectID = "elsewhere"
	if run.validChange(first, change) {
		t.Fatal("cross-project change")
	}
	run.Tasks[2].ProjectID = "p"
	run.Tasks[2].Blind = true
	if run.validChange(first, change) {
		t.Fatal("blind review")
	}
	run.Tasks[2].Blind = false
	run.Tasks[2].SignMode = "all"
	if run.validChange(first, change) {
		t.Fatal("sign off")
	}
	run.Tasks[2].SignMode = ""
	for _, raw := range []string{`{"reason":"","order":["verify"]}`, `{"reason":"x","order":["write","write"]}`, `{"reason":"x","order":["unknown"]}`, `{"reason":"x","verify":"xyz"}`, `{"reason":"x","order":["write"],"new_scope":"xyz"}`, `{"reason":"x","reason":"x","order":["write"]}`} {
		if run.validChange(first, parsePlanChange([]byte(raw))) {
			t.Fatal("accepted", raw)
		}
	}
	first.Status = "unknown"
	if run.readPlanChange(first, change) != nil {
		t.Fatal("unknown result activated a plan")
	}
	first.Status = "completed"
	first.PlanChange = run.readPlanChange(first, change)
	if first.PlanChange == nil || !first.PlanChange.Native || !slices.Equal(run.roleOrder(), []int{2, 1, 0}) {
		t.Fatal("lost task order")
	}
	if !strings.Contains(run.roleCheckHint(&run.Tasks[2]), change.Verify) || strings.Contains(run.roleCheckHint(&run.Tasks[1]), change.Verify) {
		t.Fatal("check applied to wrong task")
	}
}

func TestSingleAgentPlanChangeFlow(t *testing.T) {
	f := singleFixture(t, officeTemplateID)
	f.hire("writer", "reviewer", "analyst")
	f.send("@all work")
	first := f.next("writer")
	id := f.finish(first, `{"role_result":"ready","plan_update":{"reason":"The denominator changed","order":["analyst","reviewer"],"verify_task":"analyst","verify":"Recheck the denominator"}}`)
	job := f.next("analyst")
	if job.Turn.ThreadID != id || !strings.Contains(job.Turn.Input, "Recheck the denominator") || f.get().Tasks[0].Result != "ready" {
		t.Fatal("plan adjustment lost role or deliverable")
	}
	f.finish(job, "recalculated")
	f.finish(f.next("reviewer"), "reviewed")
	if len(f.jobs()) != 0 {
		t.Fatal("unexpected extra turn")
	}
	if updated := f.get(); updated.Status != "completed" || updated.Tasks[0].PlanChange == nil || len(updated.Tasks) != 3 {
		t.Fatal("missing plan audit or phase completion")
	}
}

func TestRoleToolFallbackAndNativeOutput(t *testing.T) {
	if !dynamicToolsRejected(&relay.RPCError{Code: -32602, Message: "unknown field dynamicTools"}) {
		t.Fatal("older app-server cannot fall back")
	}
	for _, err := range []error{context.DeadlineExceeded, context.Canceled, &relay.RPCError{Code: -32000, Message: "unknown field dynamicTools"}, &relay.RPCError{Code: -32602, Message: "malformed dynamicTools schema"}} {
		if dynamicToolsRejected(err) {
			t.Fatal("ambiguous or malformed request retried")
		}
	}
	run := testNativeRun("a", "d", "p")
	job := testNativeJob(run)
	scope := &roleToolScope{set: toolObserve | toolPlan}
	job.Turn.tools = scope
	job.Turn.Input += "\nUpstream file example.txt"
	job.addRoleInstructions(run, true)
	for _, text := range []string{"connection_read", "plan_update", "example.txt"} {
		if !strings.Contains(scope.legacyInput, text) {
			t.Fatal("missing compatible instruction", text)
		}
	}
	if strings.Contains(job.Turn.Input, "connection_read") || strings.Contains(scope.legacyInput, "connection_inspect") {
		t.Fatal("conflicting tool instructions")
	}
	t1 := &run.Tasks[0]
	t1.Status, t1.ThreadID = "completed", "thread"
	for _, text := range []string{`{"connection_read":1}`, `{"role_result":"raw","plan_update":{"reason":"observe","order":["verify"]}}`} {
		t1.Result = text
		if change, resume := run.completeRoleActions(t1, &Thread{RoleTools: scope.set}, nil); change != nil || resume || t1.Result != text || t1.InspectionPending {
			t.Fatal("tool-shaped output caused a second action")
		}
	}
	t1.ExecutionMode = collaborationModeResponse
	if run.rolePlanHint(t1, true) != "" {
		t.Fatal("tool instruction in response task")
	}
}

func TestRolePlanPreservesAdmissionRules(t *testing.T) {
	run := testNativeRun("a", "d", "p")
	first := &run.Tasks[0]
	first.Status = "completed"
	proposed := &rolePlanChange{Reason: "version mismatch", Order: []string{"verify"}}
	run.FixedTeam = &fixedTeam{}
	if run.validChange(first, proposed) {
		t.Fatal("fixed team override")
	}
	run.FixedTeam = nil
	run.Gates = []collaborationGate{{}}
	if run.validChange(first, proposed) {
		t.Fatal("gate override")
	}
	run.Gates = nil
	run.Tasks[2].Dependencies = []string{"write"}
	first.PlanChange = run.readPlanChange(first, proposed)
	if first.PlanChange == nil {
		t.Fatal("missing priority hint")
	}
	if !slices.Equal(run.Tasks[2].Dependencies, []string{"write"}) || run.Tasks[2].Status != "queued" {
		t.Fatal("proposal mutated graph")
	}
	first.PlanChange = nil
	run.CancelRequested = true
	if run.readPlanChange(first, proposed) != nil {
		t.Fatal("change after cancellation")
	}
	run.CancelRequested = false
	for i := range maxPlanChanges {
		run.Tasks = append(run.Tasks, collaborationTask{Status: "completed", PlanChange: &rolePlanRecord{Sequence: i + 1}})
	}
	if run.validChange(&run.Tasks[0], proposed) {
		t.Fatal("exhausted budget")
	}
}

func testNativeJob(run *collaborationRun) collaborationJob {
	return collaborationNewJob(run, "task", "inspect", collaborationTurn{Group: run.Group, DeviceID: run.DeviceID, ProjectID: run.ProjectID, RequestID: run.Tasks[0].RequestID, Input: fixtureToolMarker})
}
