package control

import (
	"strings"
	"testing"
)

func TestOfficeMeetingRounds(t *testing.T) {
	f := newTestOffice(t, "zh-CN")
	f.hire("writer", "reviewer")
	// A single read-only slot must be enough to reach the minutes.
	f.b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: f.pc, Capacity: 1}}}, 200, nil)
	in := officeInput{Text: "@all 议题中的人名不是邀请", RequestID: uuid(), Meeting: &officeMeeting{Kind: "vote", Participants: []string{"writer", "reviewer"}}}
	send := f.path + "/office/messages"
	f.b.call("POST", send, in, 202, nil)
	f.b.call("POST", send, in, 200, nil)
	in.Meeting.Kind = "discuss"
	f.b.call("POST", send, in, 409, nil)
	ids := map[string]string{}
	for _, id := range in.Meeting.Participants {
		j := f.next(id)
		if j.Turn.FullAccess || !j.Turn.ReadOnly || !strings.Contains(j.Turn.Input, "First round.") || strings.Contains(j.Turn.Input, "office_ask") {
			t.Fatal("meeting was treated as work")
		}
		ids[id] = f.finish(j, "opinion-"+id)
	}
	for i, id := range in.Meeting.Participants {
		jobs := f.jobs()
		if len(jobs) != 1 {
			t.Fatalf("wanted response job, got %d, %v", len(jobs), f.get().Tasks)
		}
		j := jobs[0]
		if j.Turn.ThreadID != ids[id] || !strings.Contains(j.Turn.Input, "opinion-writer") || !strings.Contains(j.Turn.Input, "opinion-reviewer") || strings.Contains(j.Turn.Input, "the ballot secret") {
			t.Fatal("responses need both first-round opinions, never other ballots")
		}
		if i == 0 {
			f.finish(j, `{"choice":"yes","reason":"the ballot secret"}`)
		} else {
			f.finish(j, "No ballot")
		}
	}
	summary := f.next("")
	if summary.Kind != "summary" || !summary.Turn.ReadOnly || !strings.Contains(summary.Turn.Input, "the ballot secret") || len(f.jobs()) > 0 {
		t.Fatal("minutes must be reserved once")
	}
	f.finish(summary, "Agree on design. Consult owner.")
	r := f.get()
	if r.Status != "completed" || r.Summary != "Agree on design. Consult owner." || r.Tasks[2].OfficeChoice != "yes" || r.Tasks[3].OfficeChoice != "" || len(f.jobs()) != 0 || r.Office.Deadline != nil {
		t.Fatalf("meeting should finish with one valid vote, %s %s", r.Status, r.Error)
	}
	f.send("continue")
	if f.next("").Kind != "plan" {
		t.Fatal("chat did not resume")
	}
}

func TestOfficeMeetingBoundaries(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer", "reviewer")
	send := f.path + "/office/messages"
	in := officeInput{Text: "Question", RequestID: uuid(), Meeting: &officeMeeting{Kind: "discuss"}}
	for _, ids := range [][]string{nil, {"writer"}, {"writer", "writer"}, {"coordinator", "writer"}, {"out", "reviewer"}} {
		in.Meeting.Participants = ids
		f.b.call("POST", send, in, 409, nil)
	}
	in.Meeting.Participants = []string{"writer", "reviewer"}
	in.ShareWith = []string{"writer"}
	f.b.call("POST", send, in, 409, nil)
	in.ShareWith = nil
	f.send("hello")
	j := f.next("")
	f.b.call("POST", send, in, 202, nil)
	f.b.call("DELETE", f.path+"/office/members/reviewer", nil, 202, nil)
	f.finish(j, `{"reply":"ok"}`)
	if r := f.get(); !r.Office.Messages[1].Canceled || len(f.jobs()) != 0 {
		t.Fatal("do not silently shrink a queued meeting")
	}
}

func TestOfficeMeetingTimeoutCancelsRemainingRoundsAndUnlocksPoll(t *testing.T) {
	f := newTestOffice(t, "en")
	f.hire("writer", "reviewer")
	f.b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: f.pc, Capacity: 1}}}, 200, nil)
	first := officeInput{RequestID: uuid(), Text: "Pick the next step", Meeting: &officeMeeting{Kind: "vote", Participants: []string{"writer", "reviewer"}}}
	api := f.path + "/office/messages"
	f.b.call("POST", api, first, 202, nil)
	job := f.next("writer")
	id := uuid()
	card := f.path + "/office/board/" + id
	f.b.call("PUT", card, map[string]string{"text": "Next step"}, 200, nil)
	poll := officeInput{RequestID: uuid(), Text: "Next step", Meeting: &officeMeeting{Kind: "claim", Participants: []string{"reviewer"}}, Assignment: &officeAssignment{Card: id, Revision: 1}}
	f.b.call("POST", api, poll, 202, nil)
	edit := map[string]any{"text": "Revised", "revision": 1}
	f.b.call("PUT", card, edit, 409, nil)
	end := f.get().Office.Deadline
	if end == nil || len(f.s.reserveCollaborationsAt(nil, *end)) != 0 {
		t.Fatal("timeout must not start new turns")
	}
	f.s.finishCollaborationJob(job, collaborationTurnResult{Stopped: true}, "")
	f.b.call("POST", api, poll, 200, nil)
	if len(f.jobs()) != 0 {
		t.Fatal("retried poll or canceled meeting started a turn")
	}
	run := f.get()
	if run.Status != "canceled" || !run.Office.TimedOut || run.Summary != "" || !run.Office.Messages[1].Canceled || len(run.Office.Messages[0].Meters) != 1 {
		t.Fatal("timer should close the current round, minutes and the waiting poll")
	}
	f.b.call("PUT", card, edit, 200, nil)
	if r := f.get(); r.Office.Cards[0].Revision != 2 || r.Office.Cards[0].Request != "" {
		t.Fatal("the backlog item should remain editable after the poll was canceled")
	}
}
