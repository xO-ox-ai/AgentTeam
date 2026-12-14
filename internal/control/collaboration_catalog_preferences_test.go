package control

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCatalogPreferencesArePersonalAndDurable(t *testing.T) {
	s, srv := testServerWithoutMaintenance(t)
	a, b := browser(t, srv.URL, "catalog-a"), browser(t, srv.URL, "catalog-b")
	const url = "/api/collaboration/catalog/preference"
	set := func(kind, id, state string, code int) {
		a.call("PUT", url, map[string]string{"kind": kind, "id": id, "preference": state}, code, nil)
	}
	set("role", "writer", "favorite", 200)
	set("role", "writer", "favorite", 200)
	set("team", "builtin-release", "hidden", 200)
	set("team", "builtin-missing", "favorite", 404)
	set("role", "writer", "delete", 400)
	set("other", "writer", "", 400)
	check := func(user *testBrowser, role, team string) {
		var catalog map[string]roleCatalogEntry
		user.call("GET", "/api/collaboration/roles", nil, 200, &catalog)
		if catalog["writer"].Preference != role {
			t.Fatalf("role preference %q", catalog["writer"].Preference)
		}
		var list struct{ Teams []fixedTeam }
		user.call("GET", "/api/collaboration/teams", nil, 200, &list)
		for _, v := range list.Teams {
			if v.ID == "builtin-release" {
				if v.Preference != team {
					t.Fatalf("team preference %q", v.Preference)
				}
				return
			}
		}
		t.Fatal("hiding removed the shared team")
	}
	check(a, "favorite", "hidden")
	check(b, "", "")
	db, err := OpenStore(s.store.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(db.data.CatalogPreferences) != 1 || db.fixedTeamByID("builtin-release").Preference != "" {
		t.Fatal("display preferences not isolated from templates")
	}
	for _, prefs := range db.data.CatalogPreferences {
		if prefs["role/writer"] != "favorite" || prefs["team/builtin-release"] != "hidden" {
			t.Fatal("missing durable preferences")
		}
	}
	set("team", "builtin-release", "", 200)
	check(a, "favorite", "")
}

func TestBuiltinCatalogWorkflowIntegrity(t *testing.T) {
	s, _ := testServerWithoutMaintenance(t)
	store := s.store
	seen := map[string]bool{}
	for _, team := range store.builtinTeams {
		if seen[team.ID] || team.Workflow == nil {
			t.Fatalf("invalid or duplicate team %s", team.ID)
		}
		seen[team.ID] = true
		original, _ := json.Marshal(team)
		en := team.localizedDefault("en")
		if en.Name == team.Name {
			t.Errorf("%s has no English name", team.ID)
		}
		for _, m := range en.Members {
			if m.Profile.Name == "" || m.Profile.Prompt == "" || strings.Contains(m.Profile.Prompt, "。") {
				t.Errorf("missing translation for %s", m.Profile.ID)
			}
		}
		for i, n := range en.Workflow.Tasks {
			source := team.Workflow.Tasks[i]
			if n.Title == source.Title || source.Criteria != "" && n.Criteria == source.Criteria {
				t.Errorf("missing English step %s/%s", team.ID, n.ID)
			}
		}
		for i, g := range en.Workflow.Gates {
			if g.Title == team.Workflow.Gates[i].Title {
				t.Errorf("missing English gate %s/%s", team.ID, g.ID)
			}
		}
		if _, err := en.importWorkflow(en.Workflow); err != nil {
			t.Fatalf("team %s import: %v", team.ID, err)
		}
		after, _ := json.Marshal(team)
		if string(after) != string(original) {
			t.Fatal("translation mutated a reusable graph")
		}
	}
	for id, c := range presetCheckpoints {
		team := store.fixedTeamByID("builtin-" + id)
		if team == nil || len(team.Workflow.Gates) != 1 {
			t.Fatalf("missing %s checkpoint", id)
		}
		run := &collaborationRun{Tasks: newCollaborationTasks(team.Workflow.Tasks), Gates: newCollaborationGates(team.Workflow.Gates)}
		tasks := collaborationTaskIndex(run.Tasks)
		target, source := tasks[c.target], tasks[c.gate.SourceTaskID]
		source.Status = "completed"
		advanceCollaborationGates(run, tasks)
		if !collaborationGateTaskWait(run, target, tasks) || target.Status != "waiting" {
			t.Fatalf("%s did not wait", id)
		}
		if c.gate.Kind == "decision" {
			recordCollaborationGate(&run.Gates[0], "fail", "human", "", tasks)
			if !collaborationGateTaskWait(run, target, tasks) || target.Status != "skipped" {
				t.Fatalf("%s ignored rejection", id)
			}
		} else {
			g := &run.Gates[0]
			for i := 1; i <= c.gate.MaxAttempts; i++ {
				recordCollaborationGate(g, "fail", "task", "", tasks)
				if g.Status != "repairing" || g.Attempt != i {
					t.Fatalf("repair %d: %+v", i, g)
				}
				tasks[g.RepairTaskID].Status = "completed"
				advanceCollaborationGates(run, tasks)
				if g.Status != "rechecking" || source.Status != "queued" {
					t.Fatal("repair did not requeue verification")
				}
				source.Status = "completed"
			}
			recordCollaborationGate(g, "fail", "task", "", tasks)
			if g.Status != "resolved" || g.Outcome != "fail" {
				t.Fatal("unbounded repair loop")
			}
		}
	}
}
