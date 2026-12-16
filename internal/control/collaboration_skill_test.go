package control

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestRoleSkillDiscovery(t *testing.T) {
	for _, tc := range []struct{ use, avoid string }{
		{"适用：核对支付时间差", "不适用：合同条款审阅"},
		{"Use when: reconciling delayed payments", "Avoid when: interpreting contract terms"},
	} {
		p := roleProfile{roleReference: roleReference{ID: "payments", Version: 3}, Role: "analyst", Name: "Payments", Prompt: tc.use + "\r\n" + tc.avoid + "\nInternal procedure 82c31"}
		run := &collaborationRun{SingleAgent: true, RoleProfiles: map[string]roleProfile{p.ID: p}}
		workflow := run.planningRoleNames()
		run.Office = &officeState{Messages: []officeMessage{{Members: []string{p.ID}}}}
		for _, catalog := range []string{workflow, run.officeRoster(true)} {
			if !strings.Contains(catalog, tc.use) || !strings.Contains(catalog, tc.avoid) || strings.Contains(catalog, "82c31") {
				t.Fatalf("planning must disclose both selection boundaries but no procedure: %q", catalog)
			}
		}
		task := collaborationTask{collaborationTaskSpec: collaborationTaskSpec{ID: "check", Role: p.Role, ProfileID: p.ID}}
		if run.workerPrompt(&task) != p.Prompt || run.officeProfile(p.ID).Prompt != p.Prompt {
			t.Fatal("activation changed role instructions")
		}
		p.Prompt = "Use when: " + strings.Repeat("证据", 100) + "\nAvoid when: no receipts\nPrivate directions"
		if hint := roleBrief(p.Prompt); !utf8.ValidString(hint) || len(hint) > 240 || !strings.Contains(hint, "no receipts") || strings.Contains(hint, "Private directions") {
			t.Fatalf("invalid budget: %s", hint)
		}
	}
	for _, prompt := range []string{"Legacy title\nAvoid when: private details", "Legacy title\nExtra process"} {
		if got := roleBrief(prompt); got != "Legacy title" {
			t.Fatal(got)
		}
	}
}

func TestSingleAgentCatalogBudget(t *testing.T) {
	run := &collaborationRun{RoleProfiles: map[string]roleProfile{}}
	for id, role := range initialRoleTemplates(time.Time{}) {
		run.RoleProfiles[id] = role.Versions[0]
	}
	full := run.planningRoleNames()
	run.SingleAgent = true
	catalog := run.planningRoleNames()
	for id, p := range run.RoleProfiles {
		if p.Role != "coordinator" && !strings.Contains(catalog, "profile_id="+id+" ") {
			t.Errorf("role %s missing from skill index", id)
		}
	}
	if len(catalog) >= len(full) {
		t.Fatalf("index should be shorter than full procedures")
	}
	t.Logf("role directory only: %d profiles, %d bytes full, %d bytes single agent", len(run.RoleProfiles)-1, len(full), len(catalog))
}
