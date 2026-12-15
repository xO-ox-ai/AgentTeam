package control

import (
	"slices"
	"strings"
	"testing"
)

func TestOfficeWorkTagsPoolAndAccountBoundary(t *testing.T) {
	f := newTestLoan(t)
	other := testScopeDevice(t, f.officeFixture)
	const endpoint = "/api/collaboration/pool"
	devices := []collaborationPoolDevice{
		{DeviceID: f.pc, Capacity: 2, Tags: []string{" preset.build ", " North rack "}, ManualOnly: true},
		{DeviceID: other.DeviceID, Capacity: 1, Tags: []string{"North rack", "preset.database"}},
	}
	put := func(devices []collaborationPoolDevice, status int) {
		t.Helper()
		f.b.call("PUT", endpoint, map[string]any{"devices": devices}, status, nil)
	}
	put(devices, 200)
	for _, invalid := range [][]string{{""}, {"  "}, {"One", " one "}, {"line\nbreak"}, {strings.Repeat("字", 33)}, make([]string, 49)} {
		put([]collaborationPoolDevice{{DeviceID: f.pc, Capacity: 2, Tags: invalid}}, 400)
	}
	put([]collaborationPoolDevice{{DeviceID: f.pc2, Capacity: 1, Tags: []string{"Foreign"}}}, 400)
	var own, foreign struct {
		Devices []collaborationPoolDevice `json:"devices"`
	}
	f.b.call("GET", endpoint, nil, 200, &own)
	f.lender.call("GET", endpoint, nil, 200, &foreign)
	if len(own.Devices) != 2 || !own.Devices[0].ManualOnly || !slices.Equal(own.Devices[0].Tags, []string{"preset.build", "North rack"}) ||
		!slices.Equal(own.Devices[1].Tags, devices[1].Tags) || len(foreign.Devices) != 1 || foreign.Devices[0].DeviceID != f.pc2 || len(foreign.Devices[0].Tags) != 0 {
		t.Fatal("pool labels changed after invalid update, or crossed accounts")
	}
	victim := officeScope{DeviceID: f.pc2}
	f.b.call("POST", f.path+"/office/messages", officeInput{RequestID: uuid(), Text: "hello", Scope: &victim}, 409, nil)
	f.b.call("POST", f.path+"/office/members", map[string]any{"id": "writer", "version": 1, "scope": victim}, 409, nil)
}

func TestOfficeWorkTagsIntersectAndRevalidateBeforeDispatch(t *testing.T) {
	f := newTestOffice(t, "en")
	target := testScopeDevice(t, f)
	update := func(tags []string) {
		t.Helper()
		f.b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{
			{DeviceID: f.pc, Capacity: 1, Tags: []string{"机房 A", "preset.build"}},
			{DeviceID: target.DeviceID, Capacity: 1, Tags: tags},
		}}, 200, nil)
	}
	update([]string{"机房 A"})
	required := []string{"机房 a", "preset.build"}
	msg := officeInput{RequestID: uuid(), Text: "@Writer verify", Scope: &target, ScopeTags: required}
	hire := map[string]any{"id": "writer", "version": 1, "scope": target, "tags": required}
	send := f.path + "/office/messages"
	f.b.call("POST", f.path+"/office/members", hire, 409, nil)
	f.b.call("POST", send, msg, 409, nil)
	f.b.call("POST", send, officeInput{RequestID: uuid(), Text: "implicit target", ScopeTags: required}, 409, nil)
	if len(f.get().Office.Messages) != 0 {
		t.Fatal("rejected scope was enqueued")
	}
	update([]string{"机房 A", "preset.build"})
	f.b.call("POST", f.path+"/office/members", hire, 202, nil)
	f.b.call("POST", send, msg, 202, nil)
	jobs := f.s.reserveCollaborations(map[string]bool{f.pc: true, target.DeviceID: true})
	if len(jobs) != 1 || jobs[0].Turn.DeviceID != target.DeviceID {
		t.Fatal("matching machine was not selected")
	}
	validate := func() string {
		f.s.store.mu.Lock()
		defer f.s.store.mu.Unlock()
		return f.s.validateOfficeJobLocked(f.s.store.data.Collaborations[f.id], jobs[0])
	}
	if reason := validate(); reason != "" {
		t.Fatal(reason)
	}
	update([]string{"机房 A"})
	if reason := validate(); reason != workTagMismatch {
		t.Fatalf("label change must block execution: %q", reason)
	}
	// A response lost after the initial submission can be recovered even
	// when the available machines have since changed.
	f.b.call("POST", send, msg, 200, nil)
	msg.ScopeTags = msg.ScopeTags[:1]
	f.b.call("POST", send, msg, 409, nil)
	if len(f.get().Office.Messages) != 1 || len(f.jobs()) > 0 {
		t.Fatal("retry or label edit moved or duplicated a task")
	}
}
