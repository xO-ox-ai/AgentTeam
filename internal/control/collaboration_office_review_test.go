package control

import (
	"slices"
	"strings"
	"testing"
)

func TestOfficeAcceptanceIsASeparateOwnerDecision(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer", "reviewer")
	messages, review := f.path+"/office/messages", f.path+"/office/review"
	for _, checks := range [][]string{{" "}, {"a", " a "}, {"a\nb"}, {strings.Repeat("字", 241)}, {"1", "2", "3", "4", "5", "6"}} {
		f.b.call("POST", messages, officeInput{RequestID: uuid(), Text: "bad", Criteria: checks}, 400, nil)
	}
	checks := []string{"Cite the release log", "Include the number of fixes"}
	in := officeInput{RequestID: uuid(), Text: "@Writer Draft the weekly note", Criteria: checks}
	f.b.call("POST", messages, in, 202, nil)
	f.b.call("POST", messages, in, 200, nil)
	changed := in
	changed.Criteria = checks[:1]
	f.b.call("POST", messages, changed, 409, nil)
	req := map[string]any{"message_id": in.RequestID, "revision": 0, "status": "accepted", "checked": checks}
	other := browser(t, f.b.base, "other-account")
	other.call("PUT", review, req, 404, nil)
	f.b.call("PUT", review, req, 409, nil)
	j := f.next("writer")
	if !strings.Contains(j.Turn.Input, checks[0]) {
		t.Fatal("worker did not receive acceptance criteria")
	}
	f.finish(j, "Draft 1")
	if len(f.jobs()) != 0 {
		t.Fatal("unexpected additional work after delivery")
	}
	first := f.get()
	if first.Status != "completed" || first.Office.Messages[0].Review != nil {
		t.Fatal("completion is not acceptance")
	}
	req["checked"] = checks[:1]
	f.b.call("PUT", review, req, 400, nil)
	req["checked"] = checks
	f.b.call("PUT", review, req, 200, nil)
	f.b.call("PUT", review, req, 200, nil)
	got := f.get()
	m := got.Office.Messages[0]
	if m.Review == nil || m.Review.Status != "accepted" || m.Review.Revision != 1 || m.Review.At.IsZero() || !slices.Equal(m.Criteria, checks) || !m.FinishedAt.Equal(first.Office.Messages[0].FinishedAt) || got.Revision != first.Revision+1 || got.Office.Deadline != nil || len(f.jobs()) != 0 {
		t.Fatal("receipt changed the delivery, timer, or queue")
	}
	req["status"] = "pending"
	f.b.call("PUT", review, req, 409, nil)
	req["revision"] = 1
	f.b.call("PUT", review, req, 200, nil)
	rev := 0
	back := officeInput{RequestID: uuid(), Text: "@Writer fix the missing count", Forward: &officeForward{MessageID: in.RequestID, TaskID: "writer"}, ReworkRevision: &rev, Criteria: checks[1:]}
	f.b.call("POST", messages, back, 409, nil)
	rev = 2
	for _, invalid := range []string{"fix it", "@Reviewer check it", "@all update"} {
		wrong := back
		wrong.Text = invalid
		f.b.call("POST", messages, wrong, 409, nil)
	}
	if f.get().Office.Messages[0].Review.Status != "pending" {
		t.Fatal("a rejected send changed the receipt")
	}
	f.b.call("POST", messages, back, 202, nil)
	f.b.call("POST", messages, back, 200, nil)
	changed = back
	changed.ReworkRevision = nil
	f.b.call("POST", messages, changed, 409, nil)
	changed = back
	changed.RequestID = uuid()
	f.b.call("POST", messages, changed, 409, nil)
	got = f.get()
	r := got.Office.Messages[0].Review
	if r.Status != "returned" || r.NextID != back.RequestID || len(got.Office.Messages) != 2 {
		t.Fatal("return was not atomic with the follow-up")
	}
	j = f.next("writer")
	if !strings.Contains(j.Turn.Input, "Draft 1") || !strings.Contains(j.Turn.Input, checks[1]) || strings.Contains(j.Turn.Input, checks[0]) {
		t.Fatal("rework should carry the original delivery and only the outstanding criteria")
	}
	f.finish(j, "Draft 2")
	if len(f.jobs()) != 0 {
		t.Fatal("unexpected additional work after delivery")
	}
	req["message_id"], req["revision"], req["status"], req["checked"] = back.RequestID, 0, "accepted", checks[1:]
	f.b.call("PUT", review, req, 200, nil)
	got = f.get()
	if got.Office.Messages[1].Review.Status != "accepted" || got.Office.Messages[0].Review.Status != "returned" || len(f.jobs()) != 0 {
		t.Fatal("reused task ID changed another round")
	}
}

func TestOfficeReviewHistoryAndPrivacy(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer")
	first := f.send("@Writer write")
	f.finish(f.next("writer"), "Complete")
	if len(f.jobs()) != 0 {
		t.Fatal("unexpected additional work after delivery")
	}
	second := officeInput{RequestID: uuid(), Text: "Chat", Criteria: []string{"Internal only"}}
	f.b.call("POST", f.path+"/office/messages", second, 202, nil)
	j := f.next("")
	if !strings.Contains(j.Turn.Input, "Internal only") {
		t.Fatal("assistant did not receive checks")
	}
	before := f.get()
	req := map[string]any{"message_id": first.RequestID, "revision": 0, "status": "accepted"}
	f.b.call("PUT", f.path+"/office/review", req, 200, nil)
	after := f.get()
	if after.Office.Messages[0].Review.Status != "accepted" || after.Status != before.Status || !after.Office.Deadline.Equal(*before.Office.Deadline) || after.Office.SessionID != before.Office.SessionID || len(f.jobs()) != 0 {
		t.Fatal("a history edit must not restart active work")
	}
	f.finish(j, "{\"reply\":\"No assignments\"}")
	req["message_id"], req["checked"] = second.RequestID, second.Criteria
	f.b.call("PUT", f.path+"/office/review", req, 409, nil)
	loan := newTestLoan(t)
	loan.join()
	loan.b.call("POST", loan.path+"/office/messages", officeInput{RequestID: uuid(), Text: "@all hello", Criteria: second.Criteria, ShareWith: []string{loan.seat}}, 409, nil)
}
