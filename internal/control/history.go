package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"agentteam/internal/relay"
)

type nativeContent struct {
	Type     string `json:"type"`
	Path     string `json:"path,omitempty"`
	FilePath string `json:"agentteamFilePath,omitempty"`
	Text     string `json:"text"`
	URL      string `json:"url,omitempty"`
	ImageID  string `json:"agentteamImageId,omitempty"`
	Name     string `json:"agentteamImageName,omitempty"`
}
type nativeFileChange struct {
	Path string `json:"path"`
	Kind struct {
		Type string `json:"type"`
	} `json:"kind"`
}

func createdOutputFiles(item nativeItem, turn string) []ChatFile {
	var files []ChatFile
	if item.Type != "fileChange" || item.Status != "completed" || turn == "" {
		return nil
	}
	for _, change := range item.Changes {
		if change.Kind.Type == "add" {
			if ref, ok := reportedPathRef(change.Path); ok {
				ref.OutputTurn = turn
				files = append(files, ref.ChatFile)
				if len(files) == 8 {
					break
				}
			}
		}
	}
	return files
}

type nativeItem struct {
	Status        string             `json:"status"`
	Changes       []nativeFileChange `json:"changes"`
	Hash          string             `json:"agentteamHash"`
	ID            string             `json:"id"`
	Type          string             `json:"type"`
	Text          string             `json:"text"`
	Command       string             `json:"command"`
	Output        string             `json:"aggregatedOutput"`
	Content       []nativeContent    `json:"content"`
	StartedAtMS   int64              `json:"startedAtMs"`
	CompletedAtMS int64              `json:"completedAtMs"`
}
type nativeThread struct {
	Delta     bool     `json:"agentteamDelta"`
	Keys      []string `json:"agentteamKeys"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Preview   string   `json:"preview"`
	CWD       string   `json:"cwd"`
	UpdatedAt int64    `json:"updatedAt"`
	CreatedAt int64    `json:"createdAt"`
	Status    struct {
		Type string `json:"type"`
	} `json:"status"`
	Turns []struct {
		ID          string       `json:"id"`
		Status      string       `json:"status"`
		Items       []nativeItem `json:"items"`
		StartedAt   int64        `json:"startedAt"`
		CompletedAt int64        `json:"completedAt"`
	} `json:"turns"`
}

func nativeMessages(n nativeThread) []ChatMessage {
	messages := []ChatMessage{}
	for _, turn := range n.Turns {
		for _, item := range turn.Items {
			role, text := "", item.Text
			images := []ChatImage{}
			var files []ChatFile
			switch item.Type {
			case "userMessage":
				role = "user"
				files = nativeFileRefs(item.Content)
				parts := []string{}
				for _, c := range item.Content {
					if (c.Type == "image" || c.Type == "localImage") && c.Path == "" && c.FilePath == "" {
						id := c.ImageID
						if id == "" && strings.HasPrefix(c.URL, "data:image/") {
							id = hashToken(c.URL)
						}
						name := c.Name
						if name == "" {
							name = "PC 图片"
						}
						if len(images) < 4 {
							images = append(images, ChatImage{ID: id, Name: name})
						}
					}
					if c.Type == "text" {
						parts = append(parts, c.Text)
					}
				}
				text = strings.Join(parts, "\n")
			case "fileChange":
				files = createdOutputFiles(item, turn.ID)
				if len(files) == 0 {
					continue
				}
				role = "assistant"
			case "agentMessage":
				role = "assistant"
			case "commandExecution":
				role = "tool"
				text = item.Command
				if item.Output != "" {
					text += "\n" + item.Output
				}
			default:
				continue
			}
			if len(text) > 4*1024*1024 {
				text = text[:4*1024*1024]
			}
			started, completed := time.Time{}, time.Time{}
			if item.StartedAtMS > 0 {
				started = time.UnixMilli(item.StartedAtMS).UTC()
			} else if turn.StartedAt > 0 {
				started = time.Unix(turn.StartedAt, 0).UTC()
			}
			if item.CompletedAtMS > 0 {
				completed = time.UnixMilli(item.CompletedAtMS).UTC()
			} else if turn.CompletedAt > 0 {
				completed = time.Unix(turn.CompletedAt, 0).UTC()
			}
			messages = append(messages, ChatMessage{Historical: true, Attachments: files, ID: item.ID, Role: role, Text: text, Images: images, TurnID: turn.ID, CreatedAt: started, UpdatedAt: completed})
		}
	}
	messages = displayMessages(messages)
	if len(messages) > 5000 {
		messages = messages[len(messages)-5000:]
	}
	return messages
}
func shortTitle(text string) string {
	r := []rune(strings.TrimSpace(text))
	if len(r) > 100 {
		r = r[:100]
	}
	if len(r) == 0 {
		return "未命名会话"
	}
	return string(r)
}
func (s *Server) importNative(d Device, n nativeThread, full bool) bool {
	return s.importNativeSnapshot(d, n, full, nil)
}

// expected fences an asynchronous desktop read against newer local events/sends.
func (s *Server) importNativeSnapshot(d Device, n nativeThread, full bool, expected *Thread) bool {
	if n.ID == "" || len(n.ID) > 128 || len(n.CWD) > 4096 {
		return false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	live := s.store.data.Devices[d.ID]
	if live == nil || live.Group != d.Group || live.TokenHash != d.TokenHash || s.store.data.HiddenThreads[d.Group+"/"+threadKey(d.ID, n.ID)] {
		return false
	}
	key := threadKey(d.ID, n.ID)
	t := s.store.data.Threads[key]
	managed := t != nil && !t.External
	if managed {
		if !full || expected == nil {
			return false
		}
		if !t.UpdatedAt.Equal(expected.UpdatedAt) || t.Status != expected.Status || t.ActiveTurnID != expected.ActiveTurnID {
			return true
		}
		// An uncertain send must never be inferred completed from an older snapshot.
		if t.Status == "submitting" || t.Status == "unknown" || t.Status == "approval" {
			t.LastSyncedAt = time.Now().UTC()
			return true
		}
		if t.ActiveTurnID != "" && (len(n.Turns) == 0 || n.Turns[len(n.Turns)-1].ID != t.ActiveTurnID) {
			finished := false
			for _, turn := range n.Turns {
				if turn.ID == t.ActiveTurnID && (turn.Status == "completed" || turn.Status == "failed" || turn.Status == "interrupted") {
					finished = true
				}
			}
			if !finished {
				t.LastSyncedAt = time.Now().UTC()
				return true
			}
		}
	}
	if t == nil {
		t = &Thread{ID: n.ID, DeviceID: d.ID, Group: d.Group, Status: "history", External: true, Messages: []ChatMessage{}}
		s.store.data.Threads[key] = t
	}
	title := n.Name
	if title == "" {
		title = n.Preview
	}
	if title != "" || !managed {
		t.Title = shortTitle(title)
	}
	stamp := n.UpdatedAt
	if stamp == 0 {
		stamp = n.CreatedAt
	}
	if !managed || time.Unix(stamp, 0).After(t.UpdatedAt) {
		t.UpdatedAt = time.Unix(stamp, 0).UTC()
	}
	t.CWD = n.CWD
	if n.Status.Type == "active" {
		t.Status = "external_running"
	} else {
		t.Status = "history"
	}
	if !managed {
		for _, p := range live.Projects {
			if p.Path == n.CWD {
				t.ProjectID = p.ID
				break
			}
		}
		if t.ProjectID == "" && n.CWD != "" {
			p := Project{ID: uuid(), Name: n.CWD, Path: n.CWD}
			live.Projects = append(live.Projects, p)
			t.ProjectID = p.ID
		}
	}
	if full {
		t.Messages = mergeNativeMessages(t.Messages, n)
		if s.store.data.HistoryHashes == nil {
			s.store.data.HistoryHashes = map[string]map[string]string{}
		}
		hashes := s.store.data.HistoryHashes[key]
		if hashes == nil || !n.Delta {
			hashes = map[string]string{}
		}
		keep := map[string]bool{}
		for _, k := range n.Keys {
			keep[k] = true
		}
		for k := range hashes {
			if !keep[k] {
				delete(hashes, k)
			}
		}
		for _, turn := range n.Turns {
			for _, item := range turn.Items {
				if item.Hash != "" {
					hashes[turn.ID+"/"+item.ID] = item.Hash
				}
			}
		}
		s.store.data.HistoryHashes[key] = hashes
		t.LastSyncedAt = time.Now().UTC()
		t.Status = "history"
		if managed {
			t.Status = "idle"
			t.ActiveTurnID = ""
		}
		if n.Status.Type == "active" || (len(n.Turns) > 0 && n.Turns[len(n.Turns)-1].Status == "inProgress") {
			t.Status = "external_running"
			if managed {
				t.Status = "running"
				if len(n.Turns) > 0 {
					t.ActiveTurnID = n.Turns[len(n.Turns)-1].ID
				}
			}
		} else if managed && len(n.Turns) > 0 {
			status := n.Turns[len(n.Turns)-1].Status
			if status == "failed" || status == "interrupted" {
				t.Status = status
			}
		}
	}
	s.store.dirty = true
	return true
}

const defaultHistoryDays = 30

func (s *Server) saveHistoryRange(w http.ResponseWriter, r *http.Request, session browserSession) {
	var body struct {
		Range string `json:"range"`
	}
	if !decode(w, r, &body) {
		return
	}
	switch body.Range {
	case "7", "30", "90", "all":
	default:
		fail(w, 400, "无效的同步范围")
		return
	}
	s.store.mu.Lock()
	if s.store.data.HistoryRanges == nil {
		s.store.data.HistoryRanges = make(map[string]string)
	}
	previous := s.store.data.HistoryRanges[session.Group]
	s.store.data.HistoryRanges[session.Group] = body.Range
	s.store.dirty = true
	err := s.store.saveLocked()
	if err != nil {
		if previous == "" {
			delete(s.store.data.HistoryRanges, session.Group)
		} else {
			s.store.data.HistoryRanges[session.Group] = previous
		}
	}
	s.store.mu.Unlock()
	if err != nil {
		fail(w, 500, "无法保存同步范围")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"history_range": body.Range})
}

func (s *Server) syncDeviceHistory(ctx context.Context, d Device, days int) (int, bool, error) {
	rt := s.runtime(d.ID)
	rt.historyMu.Lock()
	defer rt.historyMu.Unlock()
	return s.scanDeviceHistory(ctx, d, days)
}

func (s *Server) scanDeviceHistory(ctx context.Context, d Device, days int) (int, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	a, err := s.getApp(ctx, d)
	if err != nil {
		return 0, false, err
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).Unix()
	cursor := ""
	seenCursors := make(map[string]bool)
	count := 0
	for {
		params := map[string]any{"limit": 100, "sortKey": "updated_at", "sortDirection": "desc", "modelProviders": []string{}, "sourceKinds": []string{"cli", "vscode", "appServer", "exec", "unknown"}, "archived": false}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := a.call(ctx, "thread/list", params)
		if err != nil {
			return count, false, err
		}
		var result struct {
			Data       []nativeThread `json:"data"`
			NextCursor *string        `json:"nextCursor"`
		}
		if json.Unmarshal(raw, &result) != nil {
			return count, false, fmt.Errorf("Codex 会话列表格式无效")
		}
		reached := false
		for _, n := range result.Data {
			if days > 0 && n.UpdatedAt < cutoff {
				reached = true
				continue
			}
			if s.importNative(d, n, false) {
				count++
			}
		}
		if reached || result.NextCursor == nil || *result.NextCursor == "" {
			break
		}
		if seenCursors[*result.NextCursor] {
			return count, true, fmt.Errorf("Codex 会话分页游标未前进")
		}
		cursor = *result.NextCursor
		seenCursors[cursor] = true
	}
	if err := s.store.Flush(); err != nil {
		return count, false, err
	}
	s.publish(d.Group, event{Type: "threads", DeviceID: d.ID})
	return count, false, nil
}
func (s *Server) syncHistoryEndpoint(w http.ResponseWriter, r *http.Request, session browserSession) {
	d, ok := s.device(session.Group, r.PathValue("device"))
	if !ok {
		fail(w, 404, "终端不存在")
		return
	}
	var body struct {
		Days int  `json:"days"`
		All  bool `json:"all"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Days == 0 {
		body.Days = defaultHistoryDays
	}
	if body.Days < 1 || body.Days > 90 {
		fail(w, 400, "同步天数须在 1–90 天内")
		return
	}
	if body.All {
		body.Days = 0
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	count, more, err := s.syncDeviceHistory(ctx, d, body.Days)
	if err != nil {
		s.executionFail(w, d.ID, err)
		return
	}
	writeJSON(w, 200, map[string]any{"synced": count, "has_more": more, "synced_at": time.Now().UTC(), "runtime_mode": s.deviceHealth(d.ID).RuntimeMode})
}
func (s *Server) readNative(ctx context.Context, d Device, id string) (nativeThread, error) {
	a, err := s.getApp(ctx, d)
	if err != nil {
		return nativeThread{}, err
	}
	params := map[string]any{"threadId": id, "includeTurns": true}
	if a.filteredHistory {
		s.store.mu.Lock()
		known := map[string]string{}
		for k, v := range s.store.data.HistoryHashes[threadKey(d.ID, id)] {
			known[k] = v
		}
		s.store.mu.Unlock()
		params["agentteamKnown"] = known
	}
	raw, err := a.call(ctx, "thread/read", params)
	// Official runtimes do not materialize a new thread's history until the
	// first user message. Only this explicit rejection permits a metadata read;
	// other RPC failures must remain visible and must not become empty history.
	var rpc *relay.RPCError
	if errors.As(err, &rpc) && rpc.Code == -32600 && rpc.Message == fmt.Sprintf("thread %s is not materialized yet; includeTurns is unavailable before first user message", id) {
		if cached, ok := s.thread(d.Group, d.ID, id); ok && len(cached.Messages) == 0 && cached.ActiveTurnID == "" && (cached.Status == "idle" || cached.Status == "history") {
			raw, err = a.call(ctx, "thread/read", map[string]any{"threadId": id, "includeTurns": false})
		}
	}
	if err != nil {
		return nativeThread{}, err
	}
	var result struct {
		Thread nativeThread `json:"thread"`
	}
	err = json.Unmarshal(raw, &result)
	if err == nil && result.Thread.ID != id {
		err = fmt.Errorf("Codex 会话标识不匹配")
	}
	return result.Thread, err
}
func (s *Server) resumeHistoryEndpoint(w http.ResponseWriter, r *http.Request, session browserSession) {
	id, device := r.PathValue("thread"), r.PathValue("device")
	t, ok := s.thread(session.Group, device, id)
	if !ok {
		fail(w, 404, "会话不存在")
		return
	}
	d, ok := s.device(session.Group, device)
	if !ok {
		fail(w, 404, "终端不存在")
		return
	}
	if !t.External {
		writeJSON(w, 200, t)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	a, err := s.getApp(ctx, d)
	if err != nil {
		s.executionFail(w, device, err)
		return
	}
	rt := s.runtime(device)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	raw, err := a.call(ctx, "thread/resume", map[string]any{"threadId": id})
	if err != nil {
		fail(w, 409, "无法续接：会话可能仍由原客户端持有，请先在原客户端停止或关闭该会话。"+err.Error())
		return
	}
	var result struct {
		Thread nativeThread `json:"thread"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Thread.ID != id {
		fail(w, 502, "Codex 返回会话标识不匹配")
		return
	}
	current, exists := s.device(session.Group, device)
	if !exists || current.TokenHash != d.TokenHash {
		fail(w, 409, "终端连接已变更")
		return
	}
	s.store.mu.Lock()
	live := s.store.data.Threads[threadKey(device, id)]
	if live == nil || !live.External {
		s.store.mu.Unlock()
		fail(w, 409, "会话状态已变化")
		return
	}
	old := cloneThread(live)
	live.Messages = mergeNativeMessages(live.Messages, result.Thread)
	live.External = false
	live.Status = "idle"
	live.LastSyncedAt = time.Now().UTC()
	if result.Thread.Status.Type == "active" {
		live.Status = "running"
		if len(result.Thread.Turns) > 0 {
			live.ActiveTurnID = result.Thread.Turns[len(result.Thread.Turns)-1].ID
		}
	}
	s.store.dirty = true
	err = s.store.saveLocked()
	if err != nil {
		*live = old
		s.store.dirty = true
	}
	copy := cloneThread(live)
	s.store.mu.Unlock()
	if err != nil {
		fail(w, 500, "无法保存续接状态")
		return
	}
	a.mu.Lock()
	a.loaded[id] = true
	a.mu.Unlock()
	s.publish(session.Group, event{Type: "threads", DeviceID: device, ThreadID: id})
	writeJSON(w, 200, copy)
}
func (s *Server) deleteThreadEndpoint(w http.ResponseWriter, r *http.Request, session browserSession) {
	key := threadKey(r.PathValue("device"), r.PathValue("thread"))
	rt := s.runtime(r.PathValue("device"))
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	s.store.mu.Lock()
	t := s.store.data.Threads[key]
	if t == nil || !s.groupAllowed(session.Group, t.Group) {
		s.store.mu.Unlock()
		fail(w, 404, "会话不存在")
		return
	}
	if t.Status != "idle" && t.Status != "history" && t.Status != "failed" && t.Status != "interrupted" {
		s.store.mu.Unlock()
		fail(w, 409, "请先停止正在执行或状态未确认的会话")
		return
	}
	tombstone := session.Group + "/" + key
	delete(s.store.data.Threads, key)
	delete(s.store.data.HistoryHashes, key)
	s.store.data.HiddenThreads[tombstone] = true
	s.store.dirty = true
	if err := s.store.saveLocked(); err != nil {
		s.store.data.Threads[key] = t
		delete(s.store.data.HiddenThreads, tombstone)
		s.store.dirty = true
		s.store.mu.Unlock()
		fail(w, 500, "无法保存会话删除状态")
		return
	}
	s.store.mu.Unlock()
	s.removeImages(session.Group, t.DeviceID, t.ID)
	s.publish(session.Group, event{Type: "threads", DeviceID: t.DeviceID, ThreadID: t.ID})
	writeJSON(w, 200, map[string]bool{"ok": true})
}
