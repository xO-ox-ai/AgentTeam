package control

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCommunityExamplesCanBePreviewed(t *testing.T) {
	_, server := testServerWithoutMaintenance(t)
	user := browser(t, server.URL, "community-examples")
	for _, kind := range []string{"roles", "teams"} {
		paths, err := filepath.Glob(filepath.Join("..", "..", "community", kind, "*.json"))
		if err != nil || len(paths) == 0 {
			t.Fatalf("examples %s: %v", kind, err)
		}
		for _, path := range paths {
			t.Run(filepath.Base(path), func(t *testing.T) {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var doc map[string]any
				if err := json.Unmarshal(raw, &doc); err != nil {
					t.Fatal(err)
				}
				if kind == "roles" {
					role, ok := doc["role"].(string)
					if _, exists := builtinRoles[role]; !ok || !exists || doc["format"] != "agentteam.role.v1" || doc["prompt"] == "" || doc["name"] == "" {
						t.Fatal("invalid role example")
					}
					return
				}
				var view fixedTeam
				user.call("POST", "/api/collaboration/teams/preview", doc, 200, &view)
				if len(view.Members) == 0 {
					t.Fatal("empty community team")
				}
			})
		}
	}
}
