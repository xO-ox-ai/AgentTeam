package control

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func blockStateWrites(t *testing.T, s *Store) func() error {
	t.Helper()
	_, err := s.records.db.Exec("CREATE TRIGGER block_writes BEFORE UPDATE ON app_store_v1 BEGIN SELECT RAISE(ABORT,'write blocked by test'); END")
	if err != nil {
		t.Fatal(err)
	}
	return func() error { _, err := s.records.db.Exec("DROP TRIGGER IF EXISTS block_writes"); return err }
}
func readStateForTest(root string) ([]byte, error) {
	secret, err := os.ReadFile(filepath.Join(root, "secret"))
	if err != nil {
		return nil, err
	}
	records, err := connectRecords(root, DatabaseConfig{}, true)
	if err != nil {
		return nil, err
	}
	defer records.db.Close()
	s := Store{secret: secret}
	return records.load(s.Group("AgentTeam database v1"))
}
func TestLegacyStateMigration(t *testing.T) {
	dir := t.TempDir()
	legacy := diskState{Version: 1, Devices: map[string]*Device{}, Threads: map[string]*Thread{}, Requests: map[string]Request{}, SelectedTeams: map[string]string{"group": "legacy-team"}}
	if err := os.WriteFile(filepath.Join(dir, "secret"), make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "state.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.data.SelectedTeams["group"] != "legacy-team" {
		t.Fatal("legacy data missing")
	}
	delete(s.data.SelectedTeams, "group")
	s.dirty = true
	if err = s.Flush(); err != nil {
		t.Fatal(err)
	}
	s.records.db.Close()
	s, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.records.db.Close()
	if len(s.data.SelectedTeams) != 0 {
		t.Fatal("legacy data was imported twice")
	}
}

// The DSN must identify an empty disposable PostgreSQL database.
func TestPostgresMigration(t *testing.T) {
	dsn := os.Getenv("TEST_STATE_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("dedicated PostgreSQL database required")
	}
	dir := t.TempDir()
	src, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	src.data.SelectedTeams = map[string]string{"fixture": "custom-team"}
	src.dirty = true
	if err = src.Flush(); err != nil {
		t.Fatal(err)
	}
	src.records.db.Close()
	cfg := DatabaseConfig{Type: "postgres", DSN: dsn}
	dest, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if dest.data.SelectedTeams["fixture"] != "custom-team" {
		t.Fatal("SQLite migration lost the selection")
	}
	dest.data.SelectedTeams["fixture"] = "updated"
	dest.dirty = true
	if err = dest.Flush(); err != nil {
		t.Fatal(err)
	}
	dest.records.db.Close()
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.records.db.Close()
	if reopened.data.SelectedTeams["fixture"] != "updated" {
		t.Fatal("PostgreSQL record lost after restart")
	}
	if _, err = OpenStore(dir); err == nil {
		t.Fatal("stale SQLite accepted")
	}
	if _, err = openStore(t.TempDir(), cfg); err == nil {
		t.Fatal("unrelated secret accepted")
	}
}

func TestCommunityShareOwnership(t *testing.T) {
	_, server := testServerWithoutMaintenance(t)
	owner := browser(t, server.URL, "share-author")
	other := browser(t, server.URL, "share-reader")
	var role roleTemplate
	owner.call("POST", "/api/collaboration/roles", map[string]string{"name": "review notes", "role": "reviewer", "prompt": "Review the notes."}, 200, &role)
	path := "/api/collaboration/share/role/" + role.ID + "?version=1"
	owner.call("GET", path, nil, 200, nil)
	other.call("GET", path, nil, 403, nil)
	owner.call("GET", "/api/collaboration/share/role/writer?version=1", nil, 403, nil)
	var selected struct{ Selected string }
	owner.call("POST", "/api/collaboration/teams", map[string]any{"name": "review team", "members": []teamMember{{Profile: roleProfile{roleReference: roleReference{"writer", 1}}}}}, 200, &selected)
	owner.call("GET", "/api/collaboration/share/team/"+selected.Selected, nil, 200, nil)
	other.call("GET", "/api/collaboration/share/team/"+selected.Selected, nil, 403, nil)
}
