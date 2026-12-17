package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"agentteam/internal/relay"
)

func threadKey(device, thread string) string { return device + "/" + thread }
func cloneThread(t *Thread) Thread {
	copy := *t
	copy.Messages = append([]ChatMessage{}, t.Messages...)
	return copy
}
func (s *Server) thread(group, device, id string) (Thread, bool) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t, ok := s.store.data.Threads[threadKey(device, id)]
	if !ok || !s.groupAllowed(group, t.Group) {
		return Thread{}, false
	}
	copy := cloneThread(t)
	for _, req := range s.store.data.Requests {
		if req.ThreadID == threadKey(device, id) {
			copy.Deliveries = append(copy.Deliveries, req)
		}
	}
	sort.Slice(copy.Deliveries, func(i, j int) bool { return copy.Deliveries[i].ReceivedAt.Before(copy.Deliveries[j].ReceivedAt) })
	return copy, true
}
func (s *Server) listThreads(w http.ResponseWriter, r *http.Request, session browserSession) {
	out := []Thread{}
	s.store.mu.Lock()
	// Removed devices have no executable session entries. Metadata and uncertain
	// delivery records stay in state for bookkeeping; PC history is untouched.
	for _, t := range s.store.data.Threads {
		d := s.store.data.Devices[t.DeviceID]
		if !s.groupAllowed(session.Group, t.Group) || d == nil || d.Group != t.Group {
			continue
		}
		copy := *t
		copy.Messages = nil
		out = append(out, copy)
	}
	s.store.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	writeJSON(w, 200, out)
}
func (s *Server) createThread(w http.ResponseWriter, r *http.Request, session browserSession) {
	var body struct {
		DeviceID  string `json:"device_id"`
		ProjectID string `json:"project_id"`
	}
	if !decode(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	thread, err := s.startManagedThread(ctx, session.Group, body.DeviceID, body.ProjectID)
	if err != nil {
		s.writeThreadError(w, body.DeviceID, err)
		return
	}
	writeJSON(w, http.StatusCreated, thread)
}

func (s *Server) startManagedThread(ctx context.Context, group, deviceID, projectID string) (Thread, error) {
	return s.startManagedThreadWithAccess(ctx, group, deviceID, projectID, false, 0)
}

func (s *Server) startManagedThreadWithAccess(ctx context.Context, group, deviceID, projectID string, fullAccess bool, tools roleToolSet) (Thread, error) {
	d, ok := s.device(group, deviceID)
	if !ok {
		return Thread{}, &threadOperationError{404, "终端不存在"}
	}
	params := map[string]any{"ephemeral": false, "historyMode": "legacy"}
	if tools != 0 {
		params["dynamicTools"] = tools.definitions()
	}
	if fullAccess {
		params["approvalPolicy"] = "never"
		params["sandbox"] = "danger-full-access"
	}
	if projectID != "" {
		var project *Project
		for i := range d.Projects {
			if d.Projects[i].ID == projectID {
				project = &d.Projects[i]
				break
			}
		}
		if project == nil {
			return Thread{}, &threadOperationError{400, "项目不属于此终端"}
		}
		params["cwd"] = project.Path
	}
	a, err := s.getApp(ctx, d)
	if err != nil {
		return Thread{}, err
	}
	rt := s.runtime(d.ID)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	current, exists := s.device(d.Group, d.ID)
	if !exists || current.TokenHash != d.TokenHash {
		return Thread{}, &threadOperationError{409, "终端已移除或连接凭据已重置"}
	}
	raw, err := a.call(ctx, "thread/start", params)
	if err != nil {
		return Thread{}, err
	}
	var result struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Thread.ID == "" {
		return Thread{}, &threadOperationError{502, "Codex 返回了无效的会话"}
	}
	t := &Thread{RoleTools: tools, ID: result.Thread.ID, Group: d.Group, DeviceID: d.ID, ProjectID: projectID, Title: "新会话", Status: "idle", Messages: []ChatMessage{}, UpdatedAt: time.Now().UTC()}
	a.mu.Lock()
	a.loaded[t.ID] = true
	a.mu.Unlock()
	s.store.mu.Lock()
	device := s.store.data.Devices[d.ID]
	if device == nil || device.Group != group || device.TokenHash != d.TokenHash || device.Revoked {
		s.store.mu.Unlock()
		return Thread{}, &threadOperationError{409, "终端已移除或连接凭据已重置"}
	}
	s.store.data.Threads[threadKey(d.ID, t.ID)] = t
	s.store.dirty = true
	err = s.store.saveLocked()
	copy := cloneThread(t)
	if err != nil {
		delete(s.store.data.Threads, threadKey(d.ID, t.ID))
	}
	s.store.mu.Unlock()
	if err != nil {
		return Thread{}, &threadOperationError{500, "无法保存会话索引"}
	}
	s.publish(group, event{Type: "threads", DeviceID: d.ID, ThreadID: t.ID})
	return copy, nil
}
func (a *app) ensureLoaded(ctx context.Context, id string) error {
	a.mu.Lock()
	loaded := a.loaded[id]
	a.mu.Unlock()
	if loaded {
		return nil
	}
	if _, err := a.call(ctx, "thread/resume", map[string]any{"threadId": id}); err != nil {
		return err
	}
	a.mu.Lock()
	a.loaded[id] = true
	a.mu.Unlock()
	return nil
}
func canSendThread(t *Thread) bool {
	return t.Status == "idle" || t.Status == "failed" || t.Status == "interrupted" || t.Status == "running" || t.Status == "approval" || (t.External && (t.Status == "history" || t.Status == "external_running"))
}

type threadOperationError struct {
	status  int
	message string
}

func (e *threadOperationError) Error() string { return e.message }

func (s *Server) writeThreadError(w http.ResponseWriter, deviceID string, err error) {
	var inputErr *threadOperationError
	if errors.As(err, &inputErr) {
		fail(w, inputErr.status, inputErr.message)
	} else {
		s.executionFail(w, deviceID, err)
	}
}

type threadMessageInput struct {
	ModelSelection *modelSelection `json:"model_selection,omitempty"`
	Images         []imageInput    `json:"images,omitempty"`
	Files          []fileInput     `json:"files,omitempty"`
	Input          string          `json:"input"`
	ClientSentAt   string          `json:"client_sent_at"`
	RequestID      string          `json:"request_id"`
}

// Retry only a rejected thread/start with an unsupported optional field.
// A transport failure or timeout is ambiguous and must never be retried.
func dynamicToolsRejected(err error) bool {
	var rejected *relay.RPCError
	if !errors.As(err, &rejected) || rejected.Code != -32602 {
		return false
	}
	msg := strings.ToLower(rejected.Message)
	return (strings.Contains(msg, "dynamictools") || strings.Contains(msg, "dynamic_tools")) &&
		(strings.Contains(msg, "unknown field") || strings.Contains(msg, "not supported") || strings.Contains(msg, "unsupported"))
}

type threadMessagePolicy struct {
	tools         *roleToolScope
	collaboration bool
	readOnly      bool
	fullAccess    bool
	officeTitle   string
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request, session browserSession) {
	receivedAt := time.Now().UTC()
	deviceID, id := r.PathValue("device"), r.PathValue("thread")
	var input threadMessageInput
	if !decode(w, r, &input) {
		return
	}
	result, replay, err := s.submitThreadMessage(context.Background(), session.Group, deviceID, id, input, receivedAt, threadMessagePolicy{})
	if err != nil {
		s.writeThreadError(w, deviceID, err)
		return
	}
	status := http.StatusAccepted
	if replay {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}

func (s *Server) submitThreadMessage(ctx context.Context, group, deviceID, id string, body threadMessageInput, receivedAt time.Time, policy threadMessagePolicy) (Request, bool, error) {
	t, ok := s.thread(group, deviceID, id)
	if !ok {
		return Request{}, false, &threadOperationError{404, "会话不存在"}
	}
	d, ok := s.device(group, deviceID)
	if !ok {
		return Request{}, false, &threadOperationError{404, "终端不存在"}
	}
	if !body.ModelSelection.validForTurn(policy.collaboration) {
		return Request{}, false, &threadOperationError{400, "模型或推理强度无效"}
	}
	if (strings.TrimSpace(body.Input) == "" && len(body.Images) == 0 && len(body.Files) == 0) || len(body.Input) > 64000 || len(body.RequestID) < 8 || len(body.RequestID) > 100 {
		return Request{}, false, &threadOperationError{400, "请输入内容并提供有效请求 ID"}
	}
	if body.ClientSentAt != "" {
		if _, err := time.Parse(time.RFC3339Nano, body.ClientSentAt); err != nil || len(body.ClientSentAt) > 64 {
			return Request{}, false, &threadOperationError{400, "发送时间格式无效"}
		}
	}
	key := threadKey(deviceID, id)
	requestKey := group + "/" + body.RequestID
	payloadHash := hashToken(key + "\x00" + body.Input)
	if policy.collaboration {
		payloadHash = hashToken(fmt.Sprintf("%s:collaboration:%t", payloadHash, policy.readOnly))
		if policy.fullAccess {
			payloadHash = hashToken(payloadHash + ":full-access")
		}
	}
	if len(body.Images) > 0 {
		raw, _ := json.Marshal(body.Images)
		payloadHash = hashToken(key + "\x00" + body.Input + "\x00" + string(raw))
	}
	if len(body.Files) > 0 {
		raw, _ := json.Marshal(body.Files)
		payloadHash = hashToken(payloadHash + "\x00" + string(raw))
	}
	if body.ModelSelection != nil {
		raw, _ := json.Marshal(body.ModelSelection)
		payloadHash = hashToken(payloadHash + "\x00" + string(raw))
	}
	s.store.mu.Lock()
	if prev, exists := s.store.data.Requests[requestKey]; exists {
		s.store.mu.Unlock()
		if prev.PayloadHash != payloadHash {
			return Request{}, false, &threadOperationError{409, "请求 ID 已用于不同内容"}
		}
		return prev, true, nil
	}
	live := s.store.data.Threads[key]
	if live == nil || live.Group != group {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{404, "会话已移除"}
	}
	if !canSendThread(live) {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{409, "上一次发送尚未确认，请先确认执行状态"}
	}
	s.store.mu.Unlock()
	fileLimit := attachmentCount
	if policy.collaboration {
		fileLimit = 8
	}
	if err := validateFileBatch(body.Files, fileLimit); err != nil {
		return Request{}, false, &threadOperationError{400, err.Error()}
	}
	images, inputs, err := s.prepareImages(d, id, body.Images)
	if err != nil {
		return Request{}, false, &threadOperationError{400, err.Error()}
	}
	// Prepare the app before marking submission. The reservation below is checked
	// again under the store lock so concurrent tabs cannot start two turns.
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	a, err := s.getApp(ctx, d)
	if err == nil {
		if t.External && !policy.collaboration {
			err = s.prepareHistorySend(ctx, a, d, t.ID)
		} else {
			err = a.ensureLoaded(ctx, t.ID)
		}
	}
	if err != nil {
		return Request{}, false, err
	}
	rt := s.runtime(d.ID)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	current, exists := s.device(d.Group, d.ID)
	if !exists || current.TokenHash != d.TokenHash {
		return Request{}, false, &threadOperationError{409, "终端已移除或连接凭据已重置"}
	}
	s.store.mu.Lock()
	live = s.store.data.Threads[key]
	if prev, exists := s.store.data.Requests[requestKey]; exists {
		s.store.mu.Unlock()
		if prev.PayloadHash != payloadHash {
			return Request{}, false, &threadOperationError{409, "请求 ID 已用于不同内容"}
		}
		return prev, true, nil
	}
	if live == nil || live.Group != group {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{404, "会话已移除"}
	}
	if !canSendThread(live) {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{409, "上一次发送尚未确认，请先确认执行状态"}
	}
	if policy.collaboration && (live.External || live.Status != "idle" || live.ActiveTurnID != "") {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{409, "协作必须使用空闲且已接入的会话"}
	}
	steering := live.Status == "running" || live.Status == "approval" || live.Status == "external_running"
	if steering && body.ModelSelection != nil {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{409, "当前任务执行中，请在下一轮切换模型"}
	}
	activeTurn := live.ActiveTurnID
	if steering && activeTurn == "" {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{409, "当前执行轮次尚未同步，请稍候重试；消息未发送"}
	}
	var removeFiles func()
	keepFiles := false
	outgoingText := body.Input
	if len(body.Files) > 0 {
		initialStatus := live.Status
		s.store.mu.Unlock()
		fileText, cleanup, err := a.stageFiles(ctx, body.Files)
		if err != nil {
			return Request{}, false, &threadOperationError{422, err.Error()}
		}
		removeFiles = cleanup
		defer func() {
			if !keepFiles {
				removeFiles()
			}
		}()
		if strings.TrimSpace(outgoingText) != "" {
			outgoingText += "\n\n"
		}
		outgoingText += fileText
		s.store.mu.Lock()
		if prev, exists := s.store.data.Requests[requestKey]; exists {
			s.store.mu.Unlock()
			if prev.PayloadHash != payloadHash {
				return Request{}, false, &threadOperationError{409, "请求 ID 已用于不同内容"}
			}
			return prev, true, nil
		}
		live = s.store.data.Threads[key]
		if live == nil || live.Group != group || live.Status != initialStatus || live.ActiveTurnID != activeTurn {
			s.store.mu.Unlock()
			return Request{}, false, &threadOperationError{422, "上传期间会话状态已变化，消息未发送"}
		}
	}
	if strings.TrimSpace(outgoingText) != "" {
		inputs = append([]any{map[string]any{"type": "text", "text": outgoingText, "text_elements": []any{}}}, inputs...)
	}
	req := Request{ID: body.RequestID, ClientSentAt: body.ClientSentAt, ReceivedAt: receivedAt, ThreadID: key, Status: "submitting", PayloadHash: payloadHash}
	s.store.data.Requests[requestKey] = req
	oldThread := cloneThread(live)
	if steering {
		req.Mode = "steer"
		req.TurnID = activeTurn
		s.store.data.Requests[requestKey] = req
	} else {
		live.Status = "submitting"
	}
	live.UpdatedAt = time.Now().UTC()
	live.Messages = append(live.Messages, ChatMessage{ID: body.RequestID, Role: "user", Text: outgoingText, Attachments: nativeFileRefs([]nativeContent{{Type: "text", Text: outgoingText}}), Images: images, TurnID: activeTurn, CreatedAt: receivedAt, UpdatedAt: receivedAt})
	if live.Title == "新会话" && policy.collaboration && policy.officeTitle != "" {
		live.Title = policy.officeTitle
	} else if live.Title == "新会话" && strings.TrimSpace(body.Input) != "" {
		live.Title = string([]rune(body.Input)[:min(len([]rune(body.Input)), 40)])
	}
	s.store.dirty = true
	if err = s.store.saveLocked(); err != nil {
		delete(s.store.data.Requests, requestKey)
		*live = oldThread
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{500, "无法保存任务，请稍后再试"}
	}
	s.store.mu.Unlock()
	s.publish(group, event{Type: "threads", DeviceID: deviceID, ThreadID: id})
	s.store.mu.Lock()
	req = s.store.data.Requests[requestKey]
	req.ForwardedAt = time.Now().UTC()
	s.store.data.Requests[requestKey] = req
	s.store.dirty = true
	s.store.mu.Unlock()
	method := "turn/start"
	params := map[string]any{"threadId": id, "input": inputs}
	if policy.collaboration {
		params["approvalPolicy"] = "on-request"
		if policy.fullAccess {
			params["approvalPolicy"] = "never"
			params["sandboxPolicy"] = map[string]any{"type": "dangerFullAccess"}
		} else if policy.readOnly {
			params["approvalPolicy"] = "never"
			params["sandboxPolicy"] = map[string]any{"type": "readOnly"}
		} else {
			params["sandboxPolicy"] = map[string]any{"type": "workspaceWrite"}
		}
	}
	if body.ModelSelection != nil {
		if body.ModelSelection.Model != "" {
			params["model"] = body.ModelSelection.Model
		}
		if body.ModelSelection.Effort != "" {
			params["effort"] = body.ModelSelection.Effort
		}
	}
	if steering {
		method = "turn/steer"
		params["expectedTurnId"] = activeTurn
	}
	if policy.collaboration && !steering {
		policy.tools.bind(a, id)
	}
	raw, err := a.call(ctx, method, params)
	var rejected *relay.RPCError
	keepFiles = !errors.As(err, &rejected)
	var result struct {
		TurnID string `json:"turnId"`
		Turn   struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if err == nil {
		decodeErr := json.Unmarshal(raw, &result)
		if steering {
			result.Turn.ID = result.TurnID
		}
		if decodeErr != nil || result.Turn.ID == "" || (steering && result.Turn.ID != activeTurn) {
			err = errors.New("Codex returned no valid turn ID; delivery may be uncertain")
		}
	}
	s.store.mu.Lock()
	req = s.store.data.Requests[requestKey]
	live = s.store.data.Threads[key]
	if live == nil {
		s.store.mu.Unlock()
		return Request{}, false, &threadOperationError{409, "会话已移除，发送结果请在 PC 确认"}
	}
	if err != nil {
		req.Status = "unknown"
		req.Error = err.Error()
		req.ErrorCode, req.RPCCode = requestFailure(err)
		req.ErrorStage = "app_server"
		var rpcErr *relay.RPCError
		if errors.As(err, &rpcErr) {
			req.Status = "rejected"
			if !steering {
				live.Status = "failed"
			}
		} else if live.Status == "submitting" || (steering && live.ActiveTurnID == activeTurn && (live.Status == "running" || live.Status == "approval")) {
			live.Status = "unknown"
		}
	} else {
		if req.TurnID != "" && req.TurnID != result.Turn.ID {
			req.CompletedAt = time.Time{}
			req.FirstResponseAt = time.Time{}
			req.TurnStatus, req.ErrorCode, req.ErrorStage, req.Error = "", "", "", ""
		}
		req.Status = "accepted"
		req.AcceptedAt = time.Now().UTC()
		req.TurnID = result.Turn.ID
		if live.Status == "submitting" {
			live.Status = "running"
			live.ActiveTurnID = result.Turn.ID
		}
	}
	s.store.data.Requests[requestKey] = req
	s.store.dirty = true
	s.store.mu.Unlock()
	s.publish(group, event{Type: "threads", DeviceID: deviceID, ThreadID: id})
	// Report uncertain delivery as data with the same request ID. Clients must not
	// blindly retry with a new ID after losing the HTTP response.
	return req, false, nil
}
func (s *Server) interrupt(w http.ResponseWriter, r *http.Request, session browserSession) {
	deviceID, id := r.PathValue("device"), r.PathValue("thread")
	if _, ok := s.thread(session.Group, deviceID, id); !ok {
		fail(w, 404, "会话不存在")
		return
	}
	var body struct {
		TurnID string `json:"turn_id"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.TurnID == "" {
		fail(w, 400, "缺少正在执行的轮次 ID")
		return
	}
	rt := s.runtime(deviceID)
	rt.mu.Lock()
	a := rt.app
	rt.mu.Unlock()
	if a == nil {
		fail(w, 409, "会话当前未连接")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := a.call(ctx, "turn/interrupt", map[string]string{"threadId": id, "turnId": body.TurnID}); err != nil {
		fail(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func setChatMessage(t *Thread, id, role, text, turn string, appendText bool) {
	for i := range t.Messages {
		m := &t.Messages[i]
		if m.ID == id {
			m.UpdatedAt = time.Now().UTC()
			if appendText {
				if len(m.Text)+len(text) <= 4*1024*1024 {
					m.Text += text
				}
			} else {
				m.Text = text
			}
			if turn != "" {
				m.TurnID = turn
			}
			return
		}
	}
	if len(t.Messages) < 5000 {
		t.Messages = append(t.Messages, ChatMessage{ID: id, Role: role, Text: text, TurnID: turn, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	}
}
func (s *Server) appEvent(d Device, source *app, msg relay.Message) {
	runtime := s.runtime(d.ID)
	runtime.mu.Lock()
	current := runtime.app
	runtime.mu.Unlock()
	if current != source {
		return
	}
	if msg.Method == "item/tool/call" && len(msg.ID) > 0 {
		s.dispatchRoleTool(d, source, msg)
		return
	}
	if msg.Method == "thread/settings/updated" {
		var settings struct {
			ThreadID string          `json:"threadId"`
			Settings json.RawMessage `json:"threadSettings"`
		}
		if json.Unmarshal(msg.Params, &settings) == nil {
			s.recordExecutionSettings(d, settings.ThreadID, executionSettingsFromNative(settings.Settings, source.id))
		}
		return
	}
	var p struct {
		ThreadID   string        `json:"threadId"`
		TurnID     string        `json:"turnId"`
		TokenUsage reportedUsage `json:"tokenUsage"`
		ItemID     string        `json:"itemId"`
		Delta      string        `json:"delta"`
		Turn       struct {
			ID     string          `json:"id"`
			Status string          `json:"status"`
			Error  json.RawMessage `json:"error"`
		} `json:"turn"`
		Item nativeItem `json:"item"`
	}
	_ = json.Unmarshal(msg.Params, &p)
	if len(msg.ID) > 0 && msg.Method != "" {
		a := source
		supported := msg.Method == "item/commandExecution/requestApproval" || msg.Method == "item/fileChange/requestApproval" || msg.Method == "item/tool/requestUserInput"
		if !supported {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = a.write(ctx, relay.Message{ID: msg.ID, Error: &relay.RPCError{Code: -32601, Message: "AgentTeam does not support this client request"}})
			cancel()
			return
		}
		s.store.mu.Lock()
		t := s.store.data.Threads[threadKey(d.ID, p.ThreadID)]
		if t == nil || !s.groupAllowed(d.Group, t.Group) {
			s.store.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = a.write(ctx, relay.Message{ID: msg.ID, Error: &relay.RPCError{Code: -32600, Message: "thread is not managed by AgentTeam"}})
			cancel()
			return
		}
		runtime.mu.Lock()
		if runtime.app != source {
			runtime.mu.Unlock()
			s.store.mu.Unlock()
			return
		}
		approval := approval{ID: uuid(), Group: d.Group, DeviceID: d.ID, ThreadID: p.ThreadID, Message: msg, App: a, CreatedAt: time.Now().UTC()}
		s.mu.Lock()
		s.approvals[approval.ID] = approval
		s.mu.Unlock()
		t.Status = "approval"
		s.store.dirty = true
		runtime.mu.Unlock()
		s.store.mu.Unlock()
		s.publish(d.Group, event{Type: "approvals", DeviceID: d.ID, ThreadID: p.ThreadID})
		return
	}
	s.store.mu.Lock()
	runtime.mu.Lock()
	stale := runtime.app != source
	runtime.mu.Unlock()
	if stale {
		s.store.mu.Unlock()
		return
	}
	t := s.store.data.Threads[threadKey(d.ID, p.ThreadID)]
	if t != nil {
		t.UpdatedAt = time.Now().UTC()
		// This event already supplied live state. Reconcile only after an event gap.
		t.LastSyncedAt = t.UpdatedAt
		for key, req := range s.store.data.Requests {
			if req.ThreadID != threadKey(d.ID, p.ThreadID) || req.Status == "rejected" {
				continue
			}
			turn := p.TurnID
			if turn == "" {
				turn = p.Turn.ID
			}
			if turn == "" || (req.TurnID != "" && req.TurnID != turn) {
				continue
			}
			if req.TurnID == "" && req.Status != "submitting" {
				continue
			}
			if msg.Method == "thread/tokenUsage/updated" && req.TurnID != "" && t.Group == d.Group && (t.ActiveTurnID == "" || t.ActiveTurnID == turn) {
				t.observeUsage(&req, p.TokenUsage)
			}
			if msg.Method == "turn/started" {
				req.TurnID = turn
			}
			if (msg.Method == "item/agentMessage/delta" || msg.Method == "item/completed" && p.Item.Type == "agentMessage") && req.FirstResponseAt.IsZero() {
				req.FirstResponseAt = t.UpdatedAt
			}
			if msg.Method == "turn/completed" {
				req.TurnStatus = p.Turn.Status
				req.CompletedAt = t.UpdatedAt
				if p.Turn.Status == "failed" {
					req.ErrorCode = "CODEX_TURN_FAILED"
					req.ErrorStage = "app_server"
					req.Error = string(p.Turn.Error)
				}
			}
			s.store.data.Requests[key] = req
		}
		switch msg.Method {
		case "turn/started":
			t.ActiveTurnID = p.Turn.ID
			t.Status = "running"
			for i := len(t.Messages) - 1; i >= 0; i-- {
				if t.Messages[i].Role == "user" {
					t.Messages[i].TurnID = p.Turn.ID
					break
				}
			}
		case "turn/completed":
			if t.ActiveTurnID != "" && t.ActiveTurnID != p.Turn.ID {
				break
			}
			t.ActiveTurnID = ""
			t.Status = "idle"
			if p.Turn.Status == "failed" || p.Turn.Status == "interrupted" {
				t.Status = p.Turn.Status
			}
			if len(p.Turn.Error) > 0 && string(p.Turn.Error) != "null" {
				setChatMessage(t, "error-"+p.Turn.ID, "system", string(p.Turn.Error), p.Turn.ID, false)
			}
		case "item/agentMessage/delta":
			setChatMessage(t, p.ItemID, "assistant", p.Delta, p.TurnID, true)
		case "item/completed":
			switch p.Item.Type {
			case "fileChange":
				if files := createdOutputFiles(p.Item, p.TurnID); len(files) > 0 {
					setChatMessage(t, p.Item.ID, "assistant", "", p.TurnID, false)
					for i := range t.Messages {
						if t.Messages[i].ID == p.Item.ID {
							t.Messages[i].Attachments = files
							break
						}
					}
				}
			case "agentMessage":
				setChatMessage(t, p.Item.ID, "assistant", p.Item.Text, p.TurnID, false)
			case "commandExecution":
				setChatMessage(t, p.Item.ID, "tool", p.Item.Command+"\n"+p.Item.Output, p.TurnID, false)
			case "userMessage":
				parts := []string{}
				for _, c := range p.Item.Content {
					if c.Type == "text" {
						parts = append(parts, c.Text)
					}
				}
				text := strings.Join(parts, "\n")
				found := false
				for i := range t.Messages {
					m := &t.Messages[i]
					if m.Role == "user" && m.TurnID == p.TurnID && m.Text == text {
						m.ID = p.Item.ID
						if len(m.Images) == 0 {
							m.Images = contentImages(p.Item.Content)
						}
						found = true
						break
					}
				}
				if !found {
					setChatMessage(t, p.Item.ID, "user", text, p.TurnID, false)
					for i := range t.Messages {
						if t.Messages[i].ID == p.Item.ID {
							t.Messages[i].Images = contentImages(p.Item.Content)
							break
						}
					}
				}
			}
		case "error":
			setChatMessage(t, "error-"+uuid(), "system", string(msg.Params), p.TurnID, false)
		}
		s.store.dirty = true
	}
	if msg.Method == "agentteam/appStopped" {
		for _, t := range s.store.data.Threads {
			if t.DeviceID == d.ID && (t.Status == "running" || t.Status == "approval" || t.Status == "submitting") {
				t.Status = "unknown"
				s.store.dirty = true
			}
		}
	}
	s.store.mu.Unlock()

	if msg.Method == "turn/completed" || msg.Method == "agentteam/appStopped" {
		s.mu.Lock()
		for id, a := range s.approvals {
			if a.App == source && a.DeviceID == d.ID && (a.ThreadID == p.ThreadID || msg.Method == "agentteam/appStopped") {
				delete(s.approvals, id)
			}
		}
		s.mu.Unlock()
	}
	s.publish(d.Group, event{Type: "codex", DeviceID: d.ID, ThreadID: p.ThreadID, Method: msg.Method, Params: eventMetadata(msg.Params)})
}
func (s *Server) publish(group string, e event) {
	e.Group = group
	s.mu.Lock()
	defer s.mu.Unlock()
	for subscriber, channels := range s.subscribers {
		if !s.groupAllowed(subscriber, group) {
			continue
		}
		for ch := range channels {
			select {
			case ch <- e:
			default:
				delete(channels, ch)
				close(ch)
			}
		}
	}
}
func (s *Server) events(w http.ResponseWriter, r *http.Request, session browserSession) {
	_, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "streaming unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := make(chan event, 128)
	s.mu.Lock()
	if s.subscribers[session.Group] == nil {
		s.subscribers[session.Group] = map[chan event]struct{}{}
	}
	s.subscribers[session.Group][ch] = struct{}{}
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.subscribers[session.Group], ch); s.mu.Unlock() }()
	if writeEvent(w, "event: connected\ndata: {}\n\n") != nil {
		return
	}
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			if !s.streamSessionActive(r, session) {
				return
			}
			if !s.groupAllowed(session.Group, e.Group) {
				continue
			}
			b, _ := json.Marshal(e)
			if err := writeEvent(w, fmt.Sprintf("data: %s\n\n", b)); err != nil {
				return
			}
		case <-tick.C:
			if !s.streamSessionActive(r, session) || s.refreshIdentity(r.Context(), session) != nil {
				return
			}
			if err := writeEvent(w, "event: heartbeat\ndata: {}\n\n"); err != nil {
				return
			}
		}
	}
}
func (s *Server) listApprovals(w http.ResponseWriter, r *http.Request, session browserSession) {
	out := []map[string]any{}
	s.mu.Lock()
	for _, a := range s.approvals {
		if s.groupAllowed(session.Group, a.Group) {
			out = append(out, map[string]any{"id": a.ID, "device_id": a.DeviceID, "thread_id": a.ThreadID, "method": a.Message.Method, "params": a.Message.Params, "created_at": a.CreatedAt})
		}
	}
	s.mu.Unlock()
	writeJSON(w, 200, out)
}
func (s *Server) replyApproval(w http.ResponseWriter, r *http.Request, session browserSession) {
	var body struct {
		Decision string `json:"decision"`
		Answers  map[string]struct {
			Answers []string `json:"answers"`
		} `json:"answers"`
	}
	if !decode(w, r, &body) {
		return
	}
	id := r.PathValue("approval")
	s.mu.Lock()
	a, ok := s.approvals[id]
	if !ok || !s.groupAllowed(session.Group, a.Group) {
		s.mu.Unlock()
		fail(w, 404, "审批已结束或不存在")
		return
	}
	s.mu.Unlock()
	var result any
	if a.Message.Method == "item/tool/requestUserInput" {
		if len(body.Answers) == 0 {
			fail(w, 400, "请填写回答")
			return
		}
		result = map[string]any{"answers": body.Answers}
	} else {
		if body.Decision != "accept" && body.Decision != "decline" && body.Decision != "cancel" {
			fail(w, 400, "无效审批决定")
			return
		}
		result = map[string]string{"decision": body.Decision}
	}
	rt := s.runtime(a.DeviceID)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	s.mu.Lock()
	current, exists := s.approvals[id]
	if !exists || current.App != a.App {
		s.mu.Unlock()
		fail(w, 404, "审批已结束或不存在")
		return
	}
	delete(s.approvals, id)
	s.mu.Unlock()
	b, _ := json.Marshal(result)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.App.write(ctx, relay.Message{ID: a.Message.ID, Result: b}); err != nil {
		s.store.mu.Lock()
		if t := s.store.data.Threads[threadKey(a.DeviceID, a.ThreadID)]; t != nil && t.Status == "approval" {
			t.Status = "unknown"
			s.store.dirty = true
		}
		s.store.mu.Unlock()
		s.publish(session.Group, event{Type: "approvals", DeviceID: a.DeviceID, ThreadID: a.ThreadID})
		fail(w, 502, "审批发送状态未知，请刷新查看")
		return
	}
	s.store.mu.Lock()
	if t := s.store.data.Threads[threadKey(a.DeviceID, a.ThreadID)]; t != nil && t.Status == "approval" {
		t.Status = "running"
		s.store.dirty = true
	}
	s.store.mu.Unlock()
	s.publish(session.Group, event{Type: "approvals", DeviceID: a.DeviceID, ThreadID: a.ThreadID})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func writeEvent(w http.ResponseWriter, frame string) error {
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
	defer controller.SetWriteDeadline(time.Time{})
	if _, err := fmt.Fprint(w, frame); err != nil {
		return err
	}
	return controller.Flush()
}
func (s *Server) streamSessionActive(r *http.Request, session browserSession) bool {
	cookie, err := r.Cookie("agentteam_session")
	if err != nil {
		return false
	}
	s.mu.Lock()
	live, ok := s.sessions[hashToken(cookie.Value)]
	s.mu.Unlock()
	return ok && live.Group == session.Group && live.CSRF == session.CSRF && time.Now().Before(live.Expires)
}
