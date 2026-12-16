package control

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOfficeBoardAndTransfer(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer", "reviewer")
	cardID := uuid()
	url := f.path + "/office/board/" + cardID
	text := "Check the @all documentation"
	card := map[string]any{"text": text, "due": "2027-01-01"}
	other := browser(t, f.b.base, "cannot-see-my-board")
	other.call("PUT", url, card, 404, nil)
	f.b.call("PUT", url, card, 200, nil)
	f.b.call("PUT", url, card, 200, nil)
	if r := f.get(); r.Office.Cards[0].Revision != 1 || len(r.Office.Cards) != 1 || len(f.jobs()) != 0 {
		t.Fatal("a draft must not run")
	}
	f.b.call("PUT", url, map[string]any{"text": "stale"}, 409, nil)
	send := f.path + "/office/messages"
	ask := officeInput{RequestID: uuid(), Text: text, Assignment: &officeAssignment{Card: cardID, Revision: 1}, Meeting: &officeMeeting{Kind: "claim", Participants: []string{"reviewer"}}}
	f.b.call("POST", send, ask, 202, nil)
	f.b.call("POST", send, ask, 200, nil)
	second := ask
	second.RequestID = uuid()
	f.b.call("POST", send, second, 409, nil)
	f.b.call("PUT", url, map[string]any{"revision": 1, "text": "changed during poll"}, 409, nil)
	second.Meeting = nil
	f.b.call("POST", send, second, 409, nil)
	j := f.next("reviewer")
	if !j.Turn.ReadOnly {
		t.Fatal("no work while volunteering")
	}
	f.finish(j, `{"choice":"volunteer","reason":"I can review"}`)
	if len(f.jobs()) != 0 {
		t.Fatal("volunteer started a job")
	}
	if r := f.get(); r.Tasks[0].OfficeChoice != "volunteer" || r.Office.Cards[0].Request != "" {
		t.Fatal("call for volunteers must not consume a card")
	}
	work := officeInput{RequestID: uuid(), Text: text, Assignment: &officeAssignment{Card: cardID, Revision: 1, To: "reviewer"}}
	f.b.call("POST", send, work, 202, nil)
	f.b.call("POST", send, work, 200, nil)
	dup := work
	dup.RequestID = uuid()
	f.b.call("POST", send, dup, 409, nil)
	f.b.call("PUT", url, map[string]any{"revision": 2, "text": "change after dispatch"}, 409, nil)
	take := officeInput{RequestID: uuid(), Text: "Take over review", Scope: &officeScope{DeviceID: f.pc}, Assignment: &officeAssignment{From: "reviewer", To: "writer", Source: work.RequestID}}
	f.b.call("POST", send, take, 409, nil)
	prev := f.finish(f.next("reviewer"), "Reviewed once")
	f.jobs()
	f.b.call("DELETE", f.path+"/office/members/reviewer", nil, 202, nil)
	f.b.call("POST", send, take, 202, nil)
	f.b.call("POST", send, take, 200, nil)
	j = f.next("writer")
	if j.Turn.ThreadID == prev || !strings.Contains(j.Turn.Input, "owner-reviewed handoff") {
		t.Fatal("wrong transfer")
	}
	f.finish(j, "done")
	f.jobs()
	r := f.get()
	if !r.Office.Messages[2].Private || r.Office.Messages[1].Meters[0].End.IsZero() || r.Office.Messages[1].Meters[0].Request != "" {
		t.Fatal("incomplete owner-only metering")
	}
	take.RequestID = uuid()
	f.b.call("POST", send, take, 409, nil)
}

func TestOfficeUsageIncrements(t *testing.T) {
	var thread Thread
	var u reportedUsage
	var r Request
	u.Total.Tokens, u.Last.Tokens = 1150, 50
	thread.observeUsage(&r, u)
	thread.observeUsage(&r, u)
	if r.ObservedTokens != 50 {
		t.Fatal("counted old history or duplicates")
	}
	u.Total.Tokens = 1205
	thread.observeUsage(&r, u)
	if r.ObservedTokens != 105 {
		t.Fatal("lost the increment")
	}
}

func TestOfficeLibraryIntegrity(t *testing.T) {
	ctx := context.Background()
	id := uuid()
	f := officeFolio{ID: id, Size: 4, Digest: hashToken("note"), Scope: officeScope{DeviceID: "PC", ProjectID: "p"}}
	var link bool
	data := "note"
	fs := folioFS{platform: "windows", home: `C:\Test\Codex`, call: func(_ context.Context, method string, params any) (json.RawMessage, error) {
		if method == "fs/readFile" {
			return json.Marshal(map[string]string{"dataBase64": base64.StdEncoding.EncodeToString([]byte(data))})
		}
		if method != "fs/getMetadata" {
			t.Fatal("unexpected call", method)
		}
		file := strings.HasSuffix(params.(map[string]string)["path"], ".md")
		return json.Marshal(map[string]bool{"isSymlink": link, "isFile": file, "isDirectory": !file})
	}}
	if v, err := fs.read(ctx, "alice", f); err != nil || v != data {
		t.Fatal("read", err)
	}
	data = "fake"
	if _, err := fs.read(ctx, "alice", f); err == nil {
		t.Fatal("accepted altered content")
	}
	link = true
	data = "note"
	if _, err := fs.read(ctx, "alice", f); err == nil {
		t.Fatal("followed link")
	}
	f.ID = "../outside"
	if _, _, ok := fs.paths("alice", f); ok {
		t.Fatal("accepted caller path")
	}
}

func TestOfficeFolioScopeAndPrivacy(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer")
	scope := officeScope{DeviceID: f.pc}
	group := f.s.store.data.Collaborations[f.id].Group
	path := f.path + "/office/library"
	input := officeLibraryInput{Action: "list", Scope: scope}
	other := browser(t, f.b.base, "other-archive")
	other.call("POST", path, input, 404, nil)
	input.Scope.ProjectID = "missing"
	f.b.call("POST", path, input, 409, nil)
	input.Scope = scope
	entry := officeFolio{ID: uuid(), Scope: scope, Title: "PrivateProject", Created: time.Now()}
	key := folioFolder(group, scope)
	if key == folioFolder("other", scope) || key == folioFolder(group, officeScope{DeviceID: f.pc, ProjectID: "named"}) {
		t.Fatal("catalog scope collision")
	}
	f.s.store.mu.Lock()
	if f.s.saveLibraryLocked(key, []officeFolio{entry}) != nil {
		t.Fatal("cannot save")
	}
	f.s.store.mu.Unlock()
	input.Action = "activity"
	var activity map[string]any
	f.b.call("POST", path, input, 200, &activity)
	if len(activity) != 2 || activity["folder"] != key || activity["latest_ms"] != float64(entry.Created.UnixMilli()) {
		t.Fatal("library activity must contain only a project-scoped key and time")
	}
	other.call("POST", path, input, 404, nil)
	input.Scope.ProjectID = "missing"
	f.b.call("POST", path, input, 409, nil)
	input.Scope = scope
	input.Action, input.ID = "pin", entry.ID
	f.b.call("POST", path, input, 200, nil)
	input.Action = "forget"
	f.b.call("POST", path, input, 409, nil)
	f.send("@Writer private")
	j := f.next("writer")
	if !slices.Equal(f.s.jobFolios(j), []officeFolio{entry}) {
		t.Fatal("missing scoped note")
	}
	privateThread := f.finish(j, "classified content")
	f.jobs()
	f.s.store.mu.Lock()
	view := f.s.officeVisitViewLocked(f.s.store.data.Collaborations[f.id])
	f.s.store.mu.Unlock()
	if len(view.Tasks) > 0 || view.Office.Messages[0].Text != "🔒" {
		t.Fatal("private task visible")
	}
	input.Action = "unpin"
	f.b.call("POST", path, input, 200, nil)
	input.Action = "forget"
	f.b.call("POST", path, input, 200, nil)
	f.send("@Writer public")
	j = f.next("writer")
	if len(f.s.jobFolios(j)) != 0 || strings.Contains(j.Turn.Input, "classified content") || j.Turn.ThreadID == privateThread {
		t.Fatal("private excerpt copied into public room context")
	}
	publicThread := f.finish(j, "public result")
	f.jobs()
	f.s.store.mu.Lock()
	view = f.s.officeVisitViewLocked(f.s.store.data.Collaborations[f.id])
	f.s.store.mu.Unlock()
	if len(view.History) != 1 || len(view.History[0].Tasks) != 0 || len(view.Tasks) != 1 || view.Tasks[0].Result != "public result" || len(f.get().History[0].Tasks) != 1 {
		t.Fatal("visitor projection leaked or mutated the owner's work")
	}
	f.send("@Writer ordinary follow-up")
	if f.next("writer").Turn.ThreadID != publicThread {
		t.Fatal("should resume the most recent public thread")
	}
}

func TestOfficeCatalogAndBacklogReload(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer")
	scope := officeScope{DeviceID: f.pc}
	entry := officeFolio{ID: uuid(), Scope: scope, Title: "Release rules", Kind: "guide", Created: time.Now().UTC(), Digest: hashToken("fixture text"), Size: 12}
	store := f.s.store
	store.mu.Lock()
	key := folioFolder(store.data.Collaborations[f.id].Group, scope)
	err := f.s.saveLibraryLocked(key, []officeFolio{entry})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	f.b.call("POST", f.path+"/office/library", officeLibraryInput{Action: "pin", Scope: scope, ID: entry.ID}, 200, nil)
	id := uuid()
	f.b.call("PUT", f.path+"/office/board/"+id, map[string]string{"text": "Confirm milestone", "owner": "writer"}, 200, nil)
	f.send("@Writer check")
	f.finish(f.next("writer"), "Done")
	f.jobs()
	// Decode from a fresh record index so this also covers the disk schema.
	store.mu.Lock()
	reader := recordStore{db: store.records.db, driver: store.records.driver, known: map[recordKey][32]byte{}}
	raw, err := reader.load(store.records.owner)
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	var state diskState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	list := state.OfficeLibraries[key]
	if len(list) != 1 || list[0].ID != entry.ID || list[0].Digest != entry.Digest || strings.Contains(string(raw), "fixture text") {
		t.Fatal("the catalog should contain only the metadata")
	}
	o := state.Collaborations[f.id].Office
	if len(o.Cards) != 1 || o.Cards[0].ID != id || o.Cards[0].Owner != "writer" || o.Cards[0].Revision != 1 || len(o.Pins) != 1 || o.Pins[0].ID != entry.ID {
		t.Fatal("lost backlog or pinned record")
	}
	if len(o.Messages) != 1 || !o.Messages[0].Private || len(o.Messages[0].Meters) != 1 || o.Messages[0].Meters[0].End.IsZero() {
		t.Fatal("lost visibility or measurements")
	}
}

func TestOfficeMemoryPartitionsAssistantAndWorker(t *testing.T) {
	a, b := officeFolio{ID: uuid()}, officeFolio{ID: uuid()}
	run := collaborationRun{Office: &officeState{Messages: []officeMessage{
		{}, {Private: true, References: []officeFolio{a}}, {Private: true, References: []officeFolio{b}}, {},
	}}, History: []collaborationPhase{
		{CoordinatorThreadID: "open"}, {CoordinatorThreadID: "private-a"}, {CoordinatorThreadID: "private-b"},
	}}
	run.selectOfficeThread()
	if run.ThreadID != "open" {
		t.Fatal("ordinary work inherited a private assistant thread")
	}
	run.Office.Messages[3] = officeMessage{Private: true, References: []officeFolio{a}}
	run.selectOfficeThread()
	if run.ThreadID != "private-a" {
		t.Fatal("resumed an assistant thread for different records")
	}
	run.Office.Messages[3].References = []officeFolio{a, b}
	run.selectOfficeThread()
	if run.ThreadID != "" {
		t.Fatal("a new reference set needs a fresh thread")
	}
}
