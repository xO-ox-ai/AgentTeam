package control

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentteam/internal/relay"
)

const exchangePath = "/api/office-exchange"

type loanFixture struct {
	*officeFixture
	lender                   *testBrowser
	pc2, home, listing, seat string
}

func exchangeView(b *testBrowser) officeExchangeView {
	b.t.Helper()
	var v officeExchangeView
	b.call("GET", exchangePath, nil, 200, &v)
	return v
}

func (f *loanFixture) online(on bool) {
	rt := f.s.runtime(f.pc2)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.peer = nil
	if on {
		rt.peer = &relay.Peer{}
	}
}

func (f *loanFixture) offer(role string) map[string]string {
	return map[string]string{"request_id": uuid(), "listing_id": f.listing, "device_id": f.pc2, "role_id": role}
}

func (f *loanFixture) act(b *testBrowser, what string, want int) {
	b.t.Helper()
	b.call("POST", exchangePath+"/offers/"+f.seat, officeLoanAction{Action: what}, want, nil)
}

func (f *loanFixture) createHome() {
	f.t.Helper()
	no := false
	var room collaborationRun
	f.lender.call("POST", "/api/collaborations", collaborationCreate{TemplateID: officeTemplateID, Title: "Private Home", Outsourcing: &no, DeviceID: f.pc2, RequestID: uuid()}, 202, &room)
	f.home = room.ID
}

func newTestLoan(t *testing.T) *loanFixture {
	t.Helper()
	f := &loanFixture{officeFixture: newTestOffice(t, "zh-CN")}
	f.lender = browser(t, f.b.base, "lender")
	f.listing = f.get().Office.PublicID
	var device struct {
		ID string `json:"device_id"`
	}
	f.lender.call("POST", "/api/devices", map[string]string{"name": "private lender desktop"}, 201, &device)
	f.pc2 = device.ID
	f.lender.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: f.pc2, Capacity: 3}}}, 200, nil)
	if v := exchangeView(f.lender); v.Enabled || len(v.Rooms) != 0 || v.Available != 0 {
		t.Fatal("no office, no exchange")
	}
	f.lender.call("POST", exchangePath+"/offers", f.offer("writer"), 409, nil)
	f.lender.call("PUT", exchangePath+"/pool", officePool{Capacity: 2, IdleMinutes: 5}, 409, nil)
	f.createHome()
	if v := exchangeView(f.lender); !v.Enabled || len(v.Rooms) != 2 || v.Pool.Capacity != 2 || v.Available != 0 || v.Online != 0 || !v.Pool.Automatic {
		t.Fatalf("bad default or offline pool %+v", v)
	}
	f.lender.call("POST", exchangePath+"/offers", f.offer("writer"), 409, nil)
	f.online(true)
	t.Cleanup(func() { f.online(false) })
	return f
}

func (f *loanFixture) join() {
	f.t.Helper()
	in := f.offer("writer")
	var v map[string]string
	f.lender.call("POST", exchangePath+"/offers", in, 202, &v)
	f.seat = v["id"]
	f.lender.call("POST", exchangePath+"/offers", in, 200, nil)
	f.act(f.b, "join", 200)
	if r := f.get(); !r.Office.Guests[f.seat] || !slices.Contains(r.Office.Members, f.seat) {
		f.t.Fatal("guest not admitted")
	}
}

func (f *loanFixture) assign() officeLeaseView {
	f.t.Helper()
	in := officeInput{RequestID: uuid(), Text: "@" + f.get().RoleProfiles[f.seat].Name + " 写一份公开摘要", ShareWith: []string{f.seat}}
	f.b.call("POST", f.path+"/office/messages", in, 202, nil)
	if len(f.jobs()) > 0 {
		f.t.Fatal("borrower ran guest work without consent")
	}
	v := exchangeView(f.lender).Outgoing[0]
	if v.Status != "requested" || v.Assignment != in.Text || v.WorkID == "" {
		f.t.Fatal("missing scoped work request")
	}
	return v
}

func (f *loanFixture) start(v officeLeaseView) collaborationJob {
	f.t.Helper()
	request := officeLoanAction{Action: "start", WorkID: v.WorkID}
	path := exchangePath + "/offers/" + f.seat
	f.online(false)
	f.lender.call("POST", path, request, 409, nil)
	f.online(true)
	f.b.call("POST", path, request, 409, nil)
	f.lender.call("POST", path, request, 200, nil)
	f.lender.call("POST", path, request, 200, nil)
	jobs := f.s.reserveCollaborations(map[string]bool{f.pc: true, f.pc2: true})
	if len(jobs) != 1 || jobs[0].RunID != v.PrivateID || jobs[0].Turn.DeviceID != f.pc2 || !jobs[0].Turn.ReadOnly || jobs[0].Turn.FullAccess || jobs[0].Turn.ThreadID != "" || strings.Contains(jobs[0].Turn.Input, "PRIVATE") {
		f.t.Fatalf("unauthorized target or input, jobs=%d", len(jobs))
	}
	if len(f.s.reserveCollaborations(map[string]bool{f.pc2: true})) != 0 {
		f.t.Fatal("duplicated turn")
	}
	return jobs[0]
}

func TestOfficeExchangePrivacyAvailabilityAndShutdown(t *testing.T) {
	f := newTestLoan(t)
	v := exchangeView(f.lender)
	encoded, _ := json.Marshal(v.Rooms)
	if v.Online != 3 || v.Available != 2 || strings.Contains(string(encoded), f.id) || strings.Contains(string(encoded), f.pc) || len(exchangeView(f.b).Rooms) != 1 {
		t.Fatal("a public listing leaked a private room or target")
	}
	f.lender.call("PUT", exchangePath+"/pool", officePool{Capacity: 4, IdleMinutes: 1}, 400, nil)
	f.lender.call("PUT", exchangePath+"/pool", officePool{Capacity: 1, IdleMinutes: 1}, 200, nil)
	f.lender.call("POST", exchangePath+"/offers", f.offer("coordinator"), 400, nil)
	tamper := f.offer("writer")
	tamper["device_id"] = f.pc
	f.lender.call("POST", exchangePath+"/offers", tamper, 400, nil)
	f.join()
	f.act(f.lender, "recall", 409)
	f.lender.call("POST", exchangePath+"/offers", f.offer("reviewer"), 409, nil)
	f.lender.call("PUT", exchangePath+"/pool", officePool{Capacity: 0, IdleMinutes: 1}, 409, nil)
	v = exchangeView(f.lender)
	if v.Available != 0 || v.Reserved != 1 || v.Pool.Automatic {
		t.Fatal("loan limit ignored")
	}
	private := "/api/collaborations/" + v.Outgoing[0].PrivateID
	f.b.call("GET", private, nil, 404, nil)
	f.lender.call("POST", private+"/office/messages", officeInput{RequestID: uuid(), Text: "bypass"}, 404, nil)
	f.lender.call("DELETE", f.path, nil, 404, nil)
	f.lender.call("PUT", exchangePath+"/rooms/"+f.id, map[string]any{"open": false, "revision": f.get().Revision}, 404, nil)
	third := browser(t, f.b.base, "third")
	f.act(third, "withdraw", 404)
	view := exchangeView(f.b)
	encoded, _ = json.Marshal(view)
	for _, secret := range []string{f.home, v.Outgoing[0].PrivateID, f.pc2, "private lender desktop", "Private Home", "lender@test.invalid"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatal("lender details leaked to host")
		}
	}
	j := f.start(f.assign())
	f.lender.call("DELETE", "/api/collaborations/"+f.home, nil, 200, nil)
	if v = exchangeView(f.lender); v.Enabled || len(v.Rooms) != 0 || v.Available != 0 {
		t.Fatal("deleting the last office should disable the exchange")
	}
	if r := f.get(); slices.Contains(r.Office.Members, f.seat) || r.Tasks[0].Status != "canceled" {
		t.Fatal("deletion failed to recall the employee")
	}
	f.s.finishCollaborationJob(j, collaborationTurnResult{Text: "late secret", Stopped: true}, "")
	f.jobs()
	f.createHome()
	if v = exchangeView(f.lender); v.Reserved != 0 || len(v.Outgoing) != 0 {
		t.Fatal("old loans revived")
	}
	f.act(f.b, "join", 409)
}

func TestOfficeExchangeReviewedDeliveryAndRecall(t *testing.T) {
	f := newTestLoan(t)
	f.send("PRIVATE")
	f.finish(f.next(""), `{"reply":"PRIVATE"}`)
	f.join()
	in := officeInput{RequestID: uuid(), Text: "@all hello"}
	f.b.call("POST", f.path+"/office/messages", in, 409, nil)
	v := f.assign()
	j := f.start(v)
	path := exchangePath + "/offers/" + f.seat
	key := hashToken("image")
	dir := f.s.archiveDirectory(j.Turn.Group, v.PrivateID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, key), []byte("bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	f.s.finishCollaborationJob(j, collaborationTurnResult{ThreadID: "lender-owned", Text: "private raw reply", ArtifactFiles: []ChatFile{{Name: "result.png", MIME: "image/png", ID: "image1", SourcePath: "local-path", Archive: j.RunID + "/artifacts/" + key}}}, "")
	f.jobs()
	if r := f.get(); r.Tasks[0].Result != "" || r.Tasks[0].ThreadID != "" || len(r.Deliverables) != 0 || r.Tasks[0].Status != "guest_review" {
		t.Fatal("unreviewed data crossed accounts")
	}
	v = exchangeView(f.lender).Outgoing[0]
	if v.Preview != "private raw reply" || len(v.Files) != 1 || v.Status != "review" {
		t.Fatalf("missing preview %+v", v)
	}
	publish := officeLoanAction{Action: "publish", WorkID: v.WorkID, Text: "approved reply", Files: []string{"other"}}
	f.lender.call("POST", path, publish, 400, nil)
	publish.Files = []string{"image1"}
	f.b.call("POST", path, publish, 409, nil)
	f.lender.call("POST", path, publish, 200, nil)
	f.lender.call("POST", path, publish, 409, nil)
	f.jobs()
	r := f.get()
	body, _ := json.Marshal(r)
	for _, bad := range []string{f.pc2, "private raw reply", "local-path", "lender-owned", v.PrivateID, key} {
		if strings.Contains(string(body), bad) {
			t.Fatal("secret metadata leaked")
		}
	}
	if len(r.Deliverables) != 1 || r.Tasks[0].Result != "approved reply" {
		t.Fatal("published work missing")
	}
	download := r.Deliverables[0].DownloadURL
	f.b.call(http.MethodGet, download, nil, 200, nil)
	f.lender.call(http.MethodGet, download, nil, 404, nil)
	f.act(f.lender, "recall", 409)
	// Simulate server-side inactivity. Reading the page or editing the host
	// must not reset the clock.
	f.s.store.mu.Lock()
	loan := f.s.store.data.Collaborations[v.PrivateID]
	loan.UpdatedAt = time.Now().Add(-6 * time.Minute)
	for i := range f.s.store.data.Collaborations[f.id].Office.Events {
		f.s.store.data.Collaborations[f.id].Office.Events[i].At = loan.UpdatedAt
	}
	f.s.store.mu.Unlock()
	f.act(f.lender, "recall", 200)
	r = f.get()
	if slices.Contains(r.Office.Members, f.seat) || len(exchangeView(f.lender).Outgoing) != 0 {
		t.Fatal("recall did not release the slot")
	}
	events := r.Office.Events
	if len(events) < 4 || events[len(events)-2].Kind != "handoff" || len(events[len(events)-2].Handoffs) != 1 || events[len(events)-1].Kind != "left" {
		t.Fatal("missing handoff and departure")
	}
	f.lender.call("DELETE", "/api/collaborations/"+v.PrivateID, nil, 200, nil)
	f.b.call("GET", download, nil, 200, nil)
	f.send("整理交付")
	if j := f.next(""); !strings.Contains(j.Turn.Input, "approved reply") || !strings.Contains(j.Turn.Input, "result.png") {
		t.Fatal("assistant did not receive the handoff")
	}
}
