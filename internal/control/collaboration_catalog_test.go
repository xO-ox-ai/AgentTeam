package control

import (
	"strings"
	"testing"
)

func TestCatalogDuplicateAndPlanning(t *testing.T) {
	s, fixture := testServerWithoutMaintenance(t)
	b := browser(t, fixture.URL, "catalog-user")
	const roles = "/api/collaboration/roles"
	const teams = "/api/collaboration/teams"
	writer := s.store.data.RoleTemplates["writer"].Versions[0].localizedDefault("en")
	var conflict struct {
		Code     string
		Existing string `json:"existing_id"`
	}
	b.call("POST", roles, map[string]string{"role": "writer", "name": "new name", "prompt": writer.Prompt}, 409, &conflict)
	if conflict.Code != "DUPLICATE_TEMPLATE" || conflict.Existing != "writer" {
		t.Fatal(conflict)
	}
	members := []teamMember{{Profile: roleProfile{roleReference: roleReference{"writer", 1}}, Count: 2}}
	var created struct{ Selected string }
	b.call("POST", teams, map[string]any{"name": "Newsletter review", "members": members}, 200, &created)
	b.call("POST", teams, map[string]any{"name": "Other name", "members": members}, 409, &conflict)
	if conflict.Existing != created.Selected {
		t.Fatal(conflict)
	}
	var device struct {
		ID string `json:"device_id"`
	}
	b.call("POST", "/api/devices", map[string]string{"name": "fixture"}, 201, &device)
	b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: device.ID, Capacity: 2}}}, 200, nil)
	empty := ""
	var createdRun collaborationRun
	b.call("POST", "/api/collaborations", collaborationCreate{Title: "Review", Goal: "Review article", RequestID: uuid(), TeamID: &empty, DeviceID: device.ID}, 202, &createdRun)
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[createdRun.ID]
	catalog := s.store.planningTeamCatalog(run)
	if !strings.Contains(catalog, created.Selected) || !strings.Contains(catalog, "builtin-feature") {
		t.Fatal("missing candidate")
	}
	result := `{"based_on_team_id":"` + created.Selected + `","tasks":[{"id":"write","role":"writer","title":"Draft","detail":"Deliver text","device_id":"` + device.ID + `","execution_mode":"response"}]}`
	s.applyCollaborationCoordinatorResultLocked(run, "plan", "completed", result, "")
	if run.BasedOnTeamID != created.Selected || len(run.Tasks) != 1 || run.FixedTeam != nil || s.store.fixedTeamByID(created.Selected).Members[0].Count != 2 {
		t.Fatalf("adapted team: %s %s", run.BasedOnTeamID, run.Error)
	}
	if !completeReviewEvidence("check", "[1 PASS] observed expected output") || completeReviewEvidence("one\ntwo", "[1 PASS] log") {
		t.Fatal("missing evidence accepted")
	}
}

func TestConfirmedDecisionsKeepAttemptAndProjectScope(t *testing.T) {
	s, fixture := testServerWithoutMaintenance(t)
	owner := browser(t, fixture.URL, "decision-owner")
	other := browser(t, fixture.URL, "decision-reader")
	var device struct {
		ID string `json:"device_id"`
	}
	owner.call("POST", "/api/devices", map[string]any{"projects": []Project{{Name: "fixture", Path: "/fixture"}}}, 201, &device)
	var devices []Device
	owner.call("GET", "/api/devices", nil, 200, &devices)
	owner.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: device.ID, Capacity: 1}}}, 200, nil)
	var run collaborationRun
	create := collaborationCreate{Title: "Decision", Goal: "Keep decision", RequestID: uuid(), DeviceID: device.ID, ProjectID: devices[0].Projects[0].ID}
	owner.call("POST", "/api/collaborations", create, 202, &run)
	s.store.mu.Lock()
	stored := s.store.data.Collaborations[run.ID]
	stored.Tasks = []collaborationTask{{collaborationTaskSpec: collaborationTaskSpec{ID: "review", Title: "Review", DeviceID: device.ID, ThreadID: "current"}, Attempts: []collaborationTaskAttempt{{DeviceID: device.ID, ThreadID: "first"}}}}
	s.store.mu.Unlock()
	path := "/api/collaborations/" + run.ID + "/decisions"
	old := map[string]any{"id": "decision-one", "text": "Use first version", "phase": 1, "task_id": "review", "attempt": 1}
	other.call("POST", path, old, 404, nil)
	var source projectDecision
	owner.call("POST", path, old, 201, &source)
	if source.ThreadID != "first" || source.Attempt != 1 {
		t.Fatal(source)
	}
	owner.call("POST", path, old, 200, nil)
	owner.call("POST", path, map[string]any{"id": "decision-two", "replaces": source.ID, "text": "Use latest version", "phase": 1}, 201, nil)
	create.RequestID = uuid()
	var next collaborationRun
	owner.call("POST", "/api/collaborations", create, 202, &next)
	if len(next.Decisions) != 2 || next.Decisions[0].SupersededBy != "decision-two" {
		t.Fatal(next.Decisions)
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	next = *s.store.data.Collaborations[next.ID]
	if prompt := s.projectDecisionsPromptLocked(&next); !strings.Contains(prompt, "Use latest version") || strings.Contains(prompt, "Use first version") {
		t.Fatal(prompt)
	}
	next.ProjectID = "other-project"
	if s.projectDecisionsPromptLocked(&next) != "" {
		t.Fatal("foreign project received a decision")
	}
}
