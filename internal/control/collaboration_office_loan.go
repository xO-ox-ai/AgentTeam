package control

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"agentteam/internal/l10n"
)

type officeLoanAction struct {
	Action string   `json:"action"`
	WorkID string   `json:"work_id,omitempty"`
	Text   string   `json:"text,omitempty"`
	Files  []string `json:"files,omitempty"`
	Recall bool     `json:"recall,omitempty"`
}

// Each action changes exactly one account's record. Membership in the host
// room is the grant. Removing that seat invalidates all outstanding work,
// including a worker waiting for an executor after the host stopped.
func (s *Server) officeLoanAction(w http.ResponseWriter, r *http.Request, session browserSession) {
	var in officeLoanAction
	if !decode(w, r, &in) {
		return
	}
	online := s.onlineCollaborationDevices()
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.loanBySeatLocked(r.PathValue("id"))
	if run == nil {
		fail(w, 404, "协作不存在")
		return
	}
	l := run.Loan
	room := s.store.data.Collaborations[l.RoomID]
	lender := run.Group == session.Group
	host := room != nil && room.Group == session.Group && room.listing() != nil && room.Loan == nil
	if !lender && !host {
		fail(w, 404, "协作不存在")
		return
	}
	if !s.hasOfficeLocked(session.Group) {
		fail(w, 409, "请先创建自己的办公室，再启用外包")
		return
	}
	now := time.Now().UTC()
	pool, _ := s.officePoolLocked(run.Group)
	view := s.leaseViewLocked(run, run.Group, pool, now)
	conflict := func() { fail(w, 409, "外包状态已变化，请刷新后重试") }
	if view.Status == "closed" {
		conflict()
		return
	}
	var changes *collaborationRun
	var staged []string
	switch in.Action {
	case "join":
		if !host || view.Status != "offered" || len(room.listing().Members) > collaborationMaxTasks {
			conflict()
			return
		}
		c := room.copyWithRoster()
		p, err := s.store.roleVersion("", l.RoleID, roleReference{l.RoleID, 1})
		if err != nil || p.Role == "coordinator" {
			conflict()
			return
		}
		p = p.localizedDefault(c.listing().Language)
		// The host may give an external employee a local display name. The
		// lender's prompt and any host edits stay on their respective sides.
		p.Prompt = l10n.Messages(c.listing().Language)["exchange.externalBrief"]
		p.ID, p.Version = l.MemberID, 0
		c.admitGuest(l.MemberID, p)
		changes = c
	case "withdraw", "decline":
		if view.Status != "offered" || (in.Action == "withdraw" && !lender) || (in.Action == "decline" && !host) {
			conflict()
			return
		}
		c, loan := *run, *l
		loan.Closed = true
		c.Loan = &loan
		changes = &c
	case "recall", "release":
		if view.Status == "offered" || in.Action == "release" && !host || in.Action == "recall" && (!lender || !view.CanRecall) {
			conflict()
			return
		}
		c := room.copyWithRoster()
		c.removeOfficeMember(slices.Index(c.listing().Members, l.MemberID))
		changes = c
	case "start":
		if !lender || in.WorkID == "" || in.WorkID != view.WorkID {
			conflict()
			return
		}
		if run.Office.SessionID == in.WorkID {
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		if !online[run.DeviceID] {
			fail(w, 409, "外包终端已离线，请在终端上线后接单")
			return
		}
		if view.Status != "requested" || s.activeCollaborationsLocked(run.Group) >= collaborationMaxActiveRuns {
			conflict()
			return
		}
		if _, err := s.collaborationTargetLocked(run.Group, run.DeviceID, run.ProjectID, "", true); err != nil {
			fail(w, 400, err.Error())
			return
		}
		c, o := *run, *run.Office
		c.Office = &o
		o.SessionID, o.TimedOut = in.WorkID, false
		// Do not inherit full-access mode, prior messages, files, role prompts,
		// model overrides or thread IDs from a different account.
		o.Messages = append(slices.Clone(o.Messages), officeMessage{
			officeInput: officeInput{RequestID: in.WorkID, Text: view.Assignment},
			Members:     []string{l.RoleID}, Mentions: []string{l.RoleID}, SentAt: now,
		})
		end := now.Add(time.Duration(o.Minutes) * time.Minute)
		// The host's live deadline is enforced by loanAuthorizedLocked. Copying
		// it would interrupt a loan after the host extends or disables a timer.
		// The lender retains a separate safety limit for this private turn.
		o.Deadline = &end
		changes = &c
	case "publish", "reject":
		if !lender || in.WorkID == "" || view.WorkID != in.WorkID || view.Busy || view.Unknown || in.Recall && !view.CanRecall {
			conflict()
			return
		}
		_, i := room.guestWork(l.MemberID)
		if i < 0 {
			conflict()
			return
		}
		c := room.copyWithRoster()
		t := &c.Tasks[i]
		t.OfficeFinishedAt = &now
		if in.Action == "reject" {
			t.Status, t.Error = "failed", "外包方已退回本次工作"
		} else {
			text := strings.TrimSpace(in.Text)
			if view.Status != "review" || len(text) > c.resultLimit() || len(in.Files) > 8 || text == "" && len(in.Files) == 0 {
				conflict()
				return
			}
			files, paths, err := s.publishOfficeFilesLocked(run, room, in.Files)
			if err != nil {
				fail(w, 400, "交付文件不在本次会话的归档中或无法读取")
				return
			}
			staged = paths
			t.Status, t.Result, t.ArtifactFiles = "completed", text, files
			if c.FlowRoom != nil {
				s.applyDeliveryStatus(c, t)
			}
		}
		if in.Recall {
			c.removeOfficeMember(slices.Index(c.listing().Members, l.MemberID))
		}
		changes = c
	default:
		conflict()
		return
	}
	if err := s.saveCollaborationLocked(changes); err != nil {
		for _, path := range staged {
			_ = os.Remove(path)
		}
		fail(w, 500, "无法保存协作")
		return
	}
	s.wakeCollaborationScheduler()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// Existing archives are write-once files on the same store volume. Link only
// explicitly approved bytes under a fresh, recipient-owned key. A link
// survives cleanup on either side and never carries a remote path or thread.
func (s *Server) publishOfficeFilesLocked(run, room *collaborationRun, ids []string) ([]ChatFile, []string, error) {
	var files []ChatFile
	var paths []string
	invalid := func() ([]ChatFile, []string, error) {
		for _, path := range paths {
			_ = os.Remove(path)
		}
		return nil, nil, errors.New("invalid or unavailable archive")
	}
	for i, id := range ids {
		if !collaborationArtifactID.MatchString(id) || slices.Contains(ids[:i], id) {
			return invalid()
		}
		index := slices.IndexFunc(run.Tasks[0].ArtifactFiles, func(f ChatFile) bool { return f.ID == id })
		if index < 0 {
			return invalid()
		}
		source := run.Tasks[0].ArtifactFiles[index]
		key, ok := strings.CutPrefix(source.Archive, run.ID+"/artifacts/")
		if !ok || !validImageID(key) {
			return invalid()
		}
		src := filepath.Join(s.archiveDirectory(run.Group, run.ID), key)
		info, err := os.Lstat(src)
		if err != nil || !info.Mode().IsRegular() {
			return invalid()
		}
		dir := s.archiveDirectory(room.Group, room.ID)
		if os.MkdirAll(dir, 0700) != nil {
			return invalid()
		}
		destKey := hashToken(uuid())
		dst := filepath.Join(dir, destKey)
		if os.Link(src, dst) != nil {
			return invalid()
		}
		paths = append(paths, dst)
		files = append(files, ChatFile{ID: uuid(), Archive: room.ID + "/artifacts/" + destKey, Name: attachmentNameOnPC(source.Name), MIME: source.MIME})
	}
	return files, paths, nil
}
