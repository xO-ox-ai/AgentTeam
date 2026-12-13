package control

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBatchChildReviewAndDelivery(t *testing.T) {
	s, _ := testServerWithoutMaintenance(t)
	child := &fixedTeam{ID: "child", Workflow: &collaborationPlan{Tasks: []collaborationTaskSpec{{ID: "work", Title: "Original workflow", Role: "writer"}}}}
	s.store.data.FixedTeams = map[string]*fixedTeam{child.ID: child}
	spec := collaborationTaskSpec{ID: "parent", Title: "Design", stepSettings: stepSettings{ChildTeam: "child", Reviewers: "art\nengineering", RequiredFiles: "preview.txt", RequiredFields: "Verdict", SignMode: "all"}}
	run := &collaborationRun{ID: uuid(), Group: "example", Tasks: []collaborationTask{{collaborationTaskSpec: spec}}, Batch: []batchItem{{Name: "A"}, {Name: "B"}}}
	if err := s.store.pinChildTeams(run); err != nil {
		t.Fatal(err)
	}
	s.store.data.FixedTeams[child.ID] = &fixedTeam{ID: "child", Workflow: &collaborationPlan{Tasks: []collaborationTaskSpec{{ID: "nested", stepSettings: stepSettings{ChildTeam: "recursive"}}}}}
	if _, err := s.store.validChildTeam(child.ID); err == nil {
		t.Fatal("nested child team accepted")
	}
	if err := s.expandSteps(run); err != nil {
		t.Fatal(err)
	}
	if len(run.Tasks) != 8 {
		t.Fatalf("expected 4 tasks per item, got %d", len(run.Tasks))
	}
	byID := collaborationTaskIndex(run.Tasks)
	for _, task := range run.Tasks {
		for _, dep := range task.Dependencies {
			if byID[dep] == nil || byID[dep].BatchIndex != task.BatchIndex {
				t.Fatal("cross-item dependency")
			}
		}
	}
	parent := byID["b1_parent"]
	if parent == nil || len(parent.Dependencies) != 2 {
		t.Fatal("missing independent reviews")
	}
	for _, id := range parent.Dependencies {
		reviewer := byID[id]
		if !reviewer.Blind || len(reviewer.Dependencies) != 1 || byID[reviewer.Dependencies[0]].Title != "Original workflow" {
			t.Fatal("review independence or snapshot lost")
		}
	}
	run.Questions = []taskQuestion{{Task: parent.Dependencies[1], Text: "private", Answer: "confidential"}}
	if run.answerContext(byID[parent.Dependencies[0]]) != "" {
		t.Fatal("another reviewer's private answer leaked")
	}
	parent.Status = "completed"
	s.applyDeliveryStatus(run, parent)
	if parent.Status != "failed" {
		t.Fatal("missing delivery was accepted")
	}
	key := hashToken("test artifact")
	dir := s.archiveDirectory(run.Group, run.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, key), []byte("reviewed draft"), 0600); err != nil {
		t.Fatal(err)
	}
	parent.ArtifactFiles = []ChatFile{{Name: "preview.txt", Archive: run.ID + "/artifacts/" + key}}
	parent.Result = "Verdict: ready"
	parent.Status = "completed"
	if missing := s.checkDelivery(run, parent); len(missing) != 0 {
		t.Fatalf("missing: %v", missing)
	}
	s.applyDeliveryStatus(run, parent)
	if parent.Status != "awaiting_signature" {
		t.Fatal("sign-off bypassed")
	}
}

func TestNamedSignoffScope(t *testing.T) {
	s, server := testServerWithoutMaintenance(t)
	owner := browser(t, server.URL, "sign-owner")
	signer := browser(t, server.URL, "sign-member")
	stranger := browser(t, server.URL, "sign-other")
	var dev struct {
		ID string `json:"device_id"`
	}
	owner.call("POST", "/api/devices", map[string]string{"name": "PC"}, 201, &dev)
	owner.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: dev.ID, Capacity: 1}}}, 200, nil)
	var view collaborationRun
	owner.call("POST", "/api/collaborations", collaborationCreate{Title: "private", Goal: "private goal", DeviceID: dev.ID, RequestID: uuid()}, 202, &view)
	path := "/api/signoffs/" + view.ID
	s.store.mu.Lock()
	run := s.store.data.Collaborations[view.ID]
	run.Status = "running"
	run.Tasks = []collaborationTask{{Status: "awaiting_signature", collaborationTaskSpec: collaborationTaskSpec{ID: "review", stepSettings: stepSettings{SignMode: "all"}}}}
	s.store.mu.Unlock()
	recipient := "sign-member"
	owner.call("POST", path, map[string]any{"task": "review", "revision": view.Revision, "recipients": []string{recipient, "second-account"}, "material": "Selected excerpt"}, 200, nil)
	var inbox []map[string]any
	stranger.call("GET", "/api/signoffs", nil, 200, &inbox)
	if len(inbox) != 0 {
		t.Fatal("uninvited user sees sign-off")
	}
	signer.call("GET", "/api/signoffs", nil, 200, &inbox)
	if len(inbox) != 1 || inbox[0]["material"] != "Selected excerpt" || inbox[0]["goal"] != nil {
		t.Fatal("unexpected material")
	}
	version := inbox[0]["version"]
	stranger.call("POST", path, map[string]any{"task": "review", "version": version, "accepted": true}, 404, nil)
	signer.call("POST", path, map[string]any{"task": "review", "version": "stale", "accepted": true}, 409, nil)
	signer.call("POST", path, map[string]any{"task": "review", "version": version, "accepted": true}, 200, nil)
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	task := s.store.data.Collaborations[view.ID].Tasks[0]
	if task.Status != "awaiting_signature" || !slices.Contains(task.Signoff.Recipients, recipient) || !task.Signoff.Votes[recipient].Accepted {
		t.Fatal("all signers required")
	}
}
