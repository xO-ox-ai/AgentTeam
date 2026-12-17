package control

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
)

func TestConnectionLibraryOwnerAndReadOnly(t *testing.T) {
	f := newTestOffice(t, "en")
	b := f.b
	other := browser(t, b.base, "neighbor")
	body := map[string]any{"kind": "postgres", "name": "Reports", "host": "db.example.org", "username": "fixture_operator_371", "secret": "fixture-db-password", "database": "orders"}
	var raw json.RawMessage
	b.call("POST", "/api/connections", body, 201, &raw)
	var item connectionView
	if json.Unmarshal(raw, &item) != nil || item.ID == "" || !item.ReadOnly || item.Version != 1 || strings.Contains(string(raw), "fixture-db-password") {
		t.Fatal("unsafe projection")
	}
	path := "/api/connections/" + item.ID
	var items []connectionView
	other.call("GET", "/api/connections", nil, 200, &items)
	if len(items) != 0 {
		t.Fatal("leaked catalogue")
	}
	other.call("POST", path+"/inspect", map[string]int{"version": 1}, 404, nil)
	other.call("DELETE", path, nil, 404, nil)
	b.call("POST", "/api/connections", map[string]any{"account_id": "x"}, 400, nil)
	b.call("POST", "/api/connections", map[string]any{"host": "internal", "provider_key": "unused"}, 400, nil)
	var run collaborationRun
	b.call("PUT", f.path+"/connections", map[string]any{"connection_ids": []string{item.ID}, "revision": f.get().Revision}, 200, &run)
	if len(run.ConnectionIDs) != 1 || run.ConnectionIDs[0] != item.ID {
		t.Fatal("grant not saved")
	}
	other.call("PUT", f.path+"/connections", map[string]any{"connection_ids": []string{item.ID}, "revision": run.Revision}, 404, nil)
	f.hire("writer")
	f.send("@writer report")
	job := f.next("writer")
	s := f.s
	partial := f.get()
	partial.ConnectionIDs = []string{"revoked", item.ID}
	testJob := job
	s.prepareRoleTools(context.Background(), &partial, &testJob)
	if !strings.Contains(testJob.Turn.Input, "2 · Reports") || strings.Contains(testJob.Turn.Input, "1 · Reports") {
		t.Fatal("revoked check shifted the catalogue")
	}
	s.prepareRoleTools(context.Background(), s.store.data.Collaborations[f.id], &job)
	if !strings.Contains(job.Turn.Input, "Reports") || !strings.Contains(job.Turn.Input, "connection_inspect") || job.Turn.tools == nil || job.Turn.tools.grants[1].ID != item.ID {
		t.Fatal("read action unavailable")
	}
	for _, secret := range []string{"fixture_operator_371", "fixture-db-password", "db.example.org", item.ID} {
		if strings.Contains(job.Turn.Input, secret) {
			t.Fatal("private metadata reached role")
		}
	}
	f.finish(job, "Approved text")
	f.jobs()
	run = f.get()
	delivery := f.path + "/connections/" + item.ID + "/publish"
	confirm := map[string]any{"revision": run.Revision, "version": 1, "task_id": "writer", "confirm": true}
	preview := f.path + "/connections/" + item.ID + "/preview"
	request := map[string]any{"revision": run.Revision, "version": 1, "task_id": "writer"}
	b.call("POST", preview, request, 403, nil)
	b.call("POST", delivery, confirm, 409, nil)
	b.call("POST", delivery, map[string]any{"version": 1, "revision": run.Revision}, 400, nil)
	other.call("POST", delivery, confirm, 404, nil)
	body["version"], body["secret"], body["read_only"] = 1, "", false
	body["host"] = "changed.example.org"
	b.call("PUT", path, body, 400, nil)
	body["host"] = "db.example.org"
	b.call("PUT", path, body, 200, &raw)
	if strings.Contains(string(raw), "fixture-db-password") || strings.Contains(string(raw), `"read_only":true`) {
		t.Fatal("cannot edit access safely")
	}
	request["version"] = 2
	var approved connectionDelivery
	b.call("POST", preview, request, 200, &approved)
	if !connectionDeliveryKey.MatchString(approved.Key) || approved.Text != "Approved text" {
		t.Fatal("wrong delivery preview")
	}
	confirm["key"] = approved.Key
	b.call("POST", delivery, confirm, 409, nil)
	confirm["key"], confirm["version"] = strings.Repeat("e", 32), 2
	b.call("POST", delivery, confirm, 409, nil)
	b.call("PUT", path, body, 409, nil)
	delete(body, "read_only")
	body["version"] = 2
	b.call("PUT", path, body, 200, &item)
	if !item.ReadOnly || item.Version != 3 {
		t.Fatal("omitted read_only must restore safe default")
	}
	confirm["key"], confirm["version"] = approved.Key, 3
	b.call("POST", delivery, confirm, 403, nil)
	owner := job.Principal.Group
	sealed := s.store.data.Connections[owner][item.ID]
	if sealed == "" || strings.Contains(sealed, "fixture") || strings.Contains(sealed, "fixture_operator_371") {
		t.Fatal("unsealed record")
	}
	stored, err := s.store.openConnection(owner, item.ID, sealed)
	if err != nil || stored.Secret != "fixture-db-password" {
		t.Fatal("lost retained credentials")
	}
	if _, err = s.store.openConnection("other", item.ID, sealed); err == nil {
		t.Fatal("record movable across accounts")
	}
	if _, err = s.store.openConnection(owner, "other", sealed); err == nil {
		t.Fatal("record movable across ids")
	}
	b.call("DELETE", path, nil, 200, nil)
	b.call("POST", path+"/inspect", map[string]int{"version": 3}, 404, nil)
	b.call("GET", "/api/connections", nil, 200, &items)
	if len(items) != 0 || len(s.store.data.Connections[owner]) != 0 {
		t.Fatal("deletion failed")
	}
}

func TestConnectionLibraryStorageRoundTrip(t *testing.T) {
	root := t.TempDir()
	store, err := OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	form := connectionInput{connectionTarget: connectionTarget{Kind: "webdav", Host: "drive.example.org", Username: "fixture_operator_371", Scope: "/inbox"}, Name: "Drive", Secret: "fixture-only"}
	reply, problem := store.modifyConnectionsLocked("owner", "create", connectionCommand{Input: &form})
	if problem != "" {
		t.Fatal(problem)
	}
	if err := store.records.db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.records.db.Close()
	res, problem := store.modifyConnectionsLocked("owner", "list", connectionCommand{})
	if problem != "" || len(res.Connections) != 1 || res.Connections[0] != *reply.Connection {
		t.Fatal("sealed record lost after restart")
	}
}

func TestConnectionNetworkScopeAndLimits(t *testing.T) {
	for _, ip := range []string{"::1", "127.0.0.1", "169.254.169.254", "::ffff:127.0.0.1", "100.100.100.200", "224.0.0.1", "0.0.0.0"} {
		if permittedConnectionIP(netip.MustParseAddr(ip), "0.0.0.0/0,::/0") {
			t.Fatal(ip)
		}
	}
	ip := netip.MustParseAddr("10.2.3.4")
	if permittedConnectionIP(ip, "") || !permittedConnectionIP(ip, "10.2.3.0/24") || permittedConnectionIP(ip, "10.2.4.0/24") {
		t.Fatal("private CIDR policy")
	}
	var gate connectionGate
	if !gate.acquire("owner") || gate.acquire("owner") {
		t.Fatal("parallel operation")
	}
	gate.release("owner")
	var items []string
	for range 100 {
		items = append(items, "fixture-password"+strings.Repeat("字", 190))
	}
	got := connectionItems(connectionInput{Secret: "fixture-password"}, items)
	all := strings.Join(got, "")
	if strings.Contains(all, "fixture-password") || len(all) > 8192 || len(got) != 20 {
		t.Fatal("redaction or bounds")
	}
	xml := `<multistatus xmlns="DAV:"><response><href>/reports/child/private</href></response><response><href>/other</href></response><response><href>/reports/a%20b</href></response></multistatus>`
	rows, err := webDAVNames(strings.NewReader(xml), "/reports")
	if err != nil || len(rows) != 1 || rows[0] != "a b" {
		t.Fatal(rows, err)
	}
}
