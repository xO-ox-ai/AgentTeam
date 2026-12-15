package control

import "testing"

func TestCreateWithBuiltinTeamOverride(t *testing.T) {
	s, server := testServerWithoutMaintenance(t)
	user := browser(t, server.URL, "preset-user")
	const teams = "/api/collaboration/teams"
	const runs = "/api/collaborations"
	var device struct {
		ID string `json:"device_id"`
	}
	user.call("POST", "/api/devices", map[string]string{"name": "PC"}, 201, &device)
	user.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: device.ID, Capacity: 2}}}, 200, nil)
	user.call("PUT", teams, map[string]string{"id": "builtin-feature"}, 200, nil)
	user.call("PATCH", teams+"/builtin-feature", map[string]any{"revision": 1}, 403, nil)

	input := map[string]any{"device_id": device.ID, "title": "本地化", "goal": "检查译文", "request_id": uuid(), "team_id": "missing"}
	user.call("POST", runs, input, 400, nil)
	other := browser(t, server.URL, "other-user")
	var private struct{ Selected string }
	other.call("POST", teams, map[string]any{"name": "个人小队", "members": []teamMember{{Profile: roleProfile{roleReference: roleReference{"writer", 1}}}}}, 200, &private)
	input["team_id"] = private.Selected
	user.call("POST", runs, input, 202, nil)
	user.call("PATCH", teams+"/"+private.Selected, map[string]any{"revision": 1}, 403, nil)
	input["request_id"] = uuid()
	input["team_id"], input["allow_additional_roles"] = "builtin-localization", true
	var chosen, replay collaborationRun
	user.call("POST", runs, input, 202, &chosen)
	user.call("POST", runs, input, 200, &replay)
	if chosen.FixedTeam == nil || chosen.FixedTeam.ID != "builtin-localization" || !chosen.FixedTeam.AllowAdditionalRoles || replay.ID != chosen.ID || chosen.FixedTeam.Workflow == nil {
		t.Fatal("missing or replayed preset run")
	}
	input["allow_additional_roles"] = false
	user.call("POST", runs, input, 409, nil)
	input["request_id"], input["team_id"] = uuid(), ""
	delete(input, "allow_additional_roles")
	var automatic collaborationRun
	user.call("POST", runs, input, 202, &automatic)
	if automatic.FixedTeam != nil {
		t.Fatal("explicit automatic mode inherited account selection")
	}
	db, err := OpenStore(s.store.root)
	if err != nil {
		t.Fatal(err)
	}
	if db.fixedTeamByID("builtin-localization").AllowAdditionalRoles || !db.data.Collaborations[chosen.ID].FixedTeam.AllowAdditionalRoles || db.data.SelectedTeams[db.data.Devices[device.ID].Group] != "builtin-feature" {
		t.Fatal("run override or account selection lost across restart")
	}
}
