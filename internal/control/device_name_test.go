package control

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDeviceRenameIsolationPersistenceAndReconnect(t *testing.T) {
	s, server := testServer(t)
	owner := browser(t, server.URL, "rename-owner")
	other := browser(t, server.URL, "rename-other")
	var added struct {
		ID    string `json:"device_id"`
		Token string `json:"device_token"`
	}
	owner.call("POST", "/api/devices", map[string]any{}, 201, &added)
	path := "/api/devices/" + added.ID
	other.call("PATCH", path, map[string]string{"name": "stolen"}, 404, nil)
	for _, name := range []string{"   ", strings.Repeat("设", 81), "name\ncontrol"} {
		owner.call("PATCH", path, map[string]string{"name": name}, 400, nil)
	}
	name := "Codex PC · 我的工作站"
	owner.call("PATCH", path, map[string]string{"name": " " + name + " "}, 200, nil)
	s.autoDeviceInfo(added.ID, json.RawMessage(`{"platformOs":"windows"}`))
	d, ok := s.device(s.store.data.Devices[added.ID].Group, added.ID)
	if !ok || d.Name != name || !d.NameCustom || d.TokenHash != hashToken(added.Token) {
		t.Fatal("rename changed identity or was overwritten on reconnect")
	}
	if err := s.store.Flush(); err != nil {
		t.Fatal(err)
	}
	persisted, err := OpenStore(s.store.root)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.data.Devices[added.ID].Name != name || !persisted.data.Devices[added.ID].NameCustom {
		t.Fatal("renamed device did not persist")
	}
	owner.call("DELETE", path, nil, 200, nil)
	owner.call("PATCH", path, map[string]string{"name": "deleted"}, 404, nil)
}
