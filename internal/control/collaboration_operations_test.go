package control

import (
	"strings"
	"testing"
	"time"
)

func TestTeamOperationsResumeAndRedo(t *testing.T) {
	s, server := testServerWithoutMaintenance(t)
	owner, other := browser(t, server.URL, "ops-user"), browser(t, server.URL, "ops-other")
	var dev struct {
		ID string `json:"device_id"`
	}
	owner.call("POST", "/api/devices", map[string]string{"name": "fixture", "assistant_cli": "gemini"}, 201, &dev)
	owner.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: dev.ID, Capacity: 4}}}, 200, nil)
	var view collaborationRun
	owner.call("POST", "/api/collaborations", collaborationCreate{Title: "test", Goal: "Verify", DeviceID: dev.ID, RequestID: uuid(), teamLimits: teamLimits{MaxDispatch: 1}}, 202, &view)
	id := view.ID
	path := "/api/collaborations/" + id
	s.store.mu.Lock()
	run := s.store.data.Collaborations[id]
	run.Status = "running"
	for _, name := range []string{"draft", "review", "independent"} {
		task := collaborationTask{collaborationTaskSpec: collaborationTaskSpec{ID: name, Title: name, Role: "writer", ExecutionMode: "response", DeviceID: dev.ID}, Status: "queued"}
		if name == "review" {
			task.Dependencies = []string{"draft"}
		}
		run.Tasks = append(run.Tasks, task)
	}
	s.store.mu.Unlock()
	online := map[string]bool{dev.ID: true}
	jobs := s.reserveCollaborations(online)
	if len(jobs) != 1 || jobs[0].TaskID != "draft" {
		t.Fatalf("budget failed: %d", len(jobs))
	}
	s.finishCollaborationJob(jobs[0], collaborationTurnResult{Text: `{"clarification_question":"Per account or per device?"}`}, "")
	owner.call("GET", path, nil, 200, &view)
	if len(view.Questions) != 1 || view.Tasks[0].Status != "needs_answer" {
		t.Fatal("missing question")
	}
	owner.call("POST", path+"/operations/limits", map[string]any{"revision": view.Revision, "max_dispatch": 3}, 200, &view)
	jobs = s.reserveCollaborations(online)
	if len(jobs) != 1 || jobs[0].TaskID != "independent" {
		t.Fatal("waiting question blocked another branch")
	}
	s.finishCollaborationJob(jobs[0], collaborationTurnResult{Text: "retained"}, "")
	owner.call("GET", path, nil, 200, &view)
	reply := map[string]any{"id": view.Questions[0].ID, "text": "Per account", "remember": true, "revision": view.Revision}
	other.call("POST", path+"/operations/answer", reply, 404, nil)
	owner.call("POST", path+"/operations/answer", reply, 200, &view)
	owner.call("POST", path+"/operations/answer", reply, 409, nil)
	jobs = s.reserveCollaborations(online)
	if len(jobs) != 1 || !strings.Contains(jobs[0].Turn.Input, "Per account") || len(view.Decisions) != 1 {
		t.Fatal("answer missing")
	}
	s.finishCollaborationJob(jobs[0], collaborationTurnResult{Text: "first"}, "")
	jobs = s.reserveCollaborations(online)
	if len(jobs) != 1 || jobs[0].TaskID != "review" {
		t.Fatal("review not dispatched")
	}
	s.finishCollaborationJob(jobs[0], collaborationTurnResult{Text: "passed"}, "")
	if len(s.reserveCollaborations(online)) != 0 {
		t.Fatal("summary exceeded budget")
	}
	owner.call("GET", path, nil, 200, &view)
	owner.call("POST", path+"/operations/limits", map[string]any{"revision": view.Revision}, 200, &view)
	jobs = s.reserveCollaborations(online)
	if len(jobs) != 1 || jobs[0].Kind != "summary" {
		t.Fatal("summary did not resume")
	}
	s.finishCollaborationJob(jobs[0], collaborationTurnResult{Text: "completed"}, "")
	owner.call("GET", path, nil, 200, &view)
	req := map[string]any{"revision": view.Revision, "task": "draft", "text": "Use new amount"}
	var preview struct{ Redo, Keep []string }
	owner.call("POST", path+"/operations/redo-preview", req, 200, &preview)
	if len(preview.Redo) != 2 || len(preview.Keep) != 1 {
		t.Fatal(preview)
	}
	view = collaborationRun{}
	owner.call("POST", path+"/operations/redo", req, 200, &view)
	if len(view.History) != 1 || view.Tasks[2].Result != "retained" || view.Tasks[0].Result != "" {
		t.Fatal("redo lost snapshot")
	}
	owner.call("POST", path+"/operations/redo", req, 409, nil)
	empty := ""
	trial := collaborationCreate{Title: "trial", Goal: "Verify", TrialOf: id, TrialRole: &roleProfile{roleReference: roleReference{ID: "writer", Version: 1}, Name: "Editor", Role: "writer", Prompt: "Test wording"}, TeamID: &empty, RequestID: uuid(), DeviceID: dev.ID}
	var variant collaborationRun
	owner.call("POST", "/api/collaborations", trial, 202, &variant)
	if variant.TrialOf != id || variant.RoleProfiles["writer"].Prompt != "Test wording" {
		t.Fatal("trial snapshot missing")
	}
	trial.RequestID = uuid()
	trial.TrialTeam = &fixedTeam{Name: "Trial team", Members: []teamMember{{Profile: roleProfile{roleReference: roleReference{"writer", 1}}, AssistantCLI: "gemini"}}}
	trial.TrialRole = nil
	owner.call("POST", "/api/collaborations", trial, 202, &variant)
	plan := collaborationPlan{Tasks: []collaborationTaskSpec{{Role: "writer", DeviceID: dev.ID}}}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	s.applyTeamCLI(s.store.data.Collaborations[variant.ID], &plan)
	if plan.Tasks[0].AssistantCLI != "gemini" || s.store.fixedTeamByID(variant.FixedTeam.ID) != nil {
		t.Fatal("private trial team not routed")
	}
	if !(&collaborationRun{teamLimits: teamLimits{MaxMinutes: 1}, WindowStart: time.Now().Add(-2 * time.Minute)}).budgetReached(time.Now()) {
		t.Fatal("deadline ignored")
	}
}
