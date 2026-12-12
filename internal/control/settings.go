package control

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"agentteam/internal/relay"
)

type executionSettings struct {
	ModelSelection json.RawMessage `json:"modelSelection,omitempty"`
	RuntimeMode    string          `json:"runtimeMode"`
	Revision       string          `json:"revision"`
	sourceApp      string
}

type nativeSettings struct {
	Model           string          `json:"model"`
	Effort          string          `json:"effort"`
	ReasoningEffort string          `json:"reasoningEffort"`
	ApprovalPolicy  json.RawMessage `json:"approvalPolicy"`
	Sandbox         struct {
		Type string `json:"type"`
	} `json:"sandbox"`
	SandboxPolicy struct {
		Type string `json:"type"`
	} `json:"sandboxPolicy"`
}

func executionSettingsFromNative(raw json.RawMessage, source string) *executionSettings {
	var n nativeSettings
	if json.Unmarshal(raw, &n) != nil || n.Model == "" {
		return nil
	}
	if n.Effort == "" {
		n.Effort = n.ReasoningEffort
	}
	selection, _ := json.Marshal(modelSelection{Model: n.Model, Effort: n.Effort})
	mode := "custom"
	sandbox := n.Sandbox.Type
	if sandbox == "" {
		sandbox = n.SandboxPolicy.Type
	}
	if sandbox == "dangerFullAccess" && string(n.ApprovalPolicy) == `"never"` {
		mode = "full-access"
	} else if sandbox == "workspaceWrite" && string(n.ApprovalPolicy) == `"on-request"` {
		mode = "approval-required"
	} else if sandbox == "readOnly" {
		mode = "read-only"
	}
	return &executionSettings{ModelSelection: selection, RuntimeMode: mode, sourceApp: source}
}

func (s *Server) recordExecutionSettings(d Device, id string, settings *executionSettings) *executionSettings {
	if settings == nil {
		return nil
	}
	settings.Revision = hashToken(string(settings.ModelSelection) + "\x00" + settings.RuntimeMode)
	s.store.mu.Lock()
	t := s.store.data.Threads[threadKey(d.ID, id)]
	if t == nil || !s.groupAllowed(d.Group, t.Group) {
		s.store.mu.Unlock()
		return nil
	}
	previous := t.ExecutionSettings
	t.ExecutionSettings = settings
	if previous == nil || previous.Revision != settings.Revision {
		t.UpdatedAt = time.Now().UTC()
	}
	s.store.dirty = true
	s.store.mu.Unlock()
	if previous == nil || previous.Revision != settings.Revision {
		s.publish(d.Group, event{Type: "settings", DeviceID: d.ID, ThreadID: id})
	}
	return settings
}

func (s *Server) readNativeSettings(ctx context.Context, d Device, id string, a *app) (*executionSettings, error) {
	t, ok := s.thread(d.Group, d.ID, id)
	if !ok {
		return nil, errors.New("会话已移除")
	}
	if t.ExecutionSettings != nil && t.ExecutionSettings.sourceApp == a.id {
		return t.ExecutionSettings, nil
	}
	raw, err := a.call(ctx, "thread/resume", map[string]any{"threadId": id, "excludeTurns": true})
	if err != nil {
		return nil, err
	}
	current, ok := s.thread(d.Group, d.ID, id)
	if !ok {
		return nil, errors.New("会话已移除")
	}
	if current.ExecutionSettings != nil && current.ExecutionSettings.sourceApp == a.id {
		return current.ExecutionSettings, nil
	}
	settings := s.recordExecutionSettings(d, id, executionSettingsFromNative(raw, a.id))
	if settings == nil {
		return nil, errors.New("终端未返回会话设置")
	}
	return settings, nil
}

func (s *Server) threadSettings(w http.ResponseWriter, r *http.Request, session browserSession) {
	id, deviceID := r.PathValue("thread"), r.PathValue("device")
	d, ok := s.device(session.Group, deviceID)
	if !ok {
		fail(w, 404, "终端不存在")
		return
	}
	t, exists := s.thread(session.Group, deviceID, id)
	if !exists {
		fail(w, 404, "会话不存在")
		return
	}
	var body struct {
		ChangeID         string          `json:"change_id"`
		ExpectedRevision string          `json:"expected_revision"`
		ModelSelection   json.RawMessage `json:"model_selection,omitempty"`
		RuntimeMode      string          `json:"runtime_mode,omitempty"`
	}
	write := r.Method == http.MethodPatch
	if write {
		if !decode(w, r, &body) {
			return
		}
		if len(body.ChangeID) != 36 || (len(body.ModelSelection) == 0) == (body.RuntimeMode == "") || (body.RuntimeMode != "" && body.RuntimeMode != "approval-required" && body.RuntimeMode != "full-access") {
			fail(w, 400, "无效的会话设置变更")
			return
		}
		if t.Status != "idle" && t.Status != "history" && t.Status != "failed" && t.Status != "interrupted" {
			fail(w, 409, "请在当前任务结束后修改设置")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	a, err := s.getApp(ctx, d)
	if err != nil {
		s.executionFail(w, deviceID, err)
		return
	}
	rt := s.runtime(deviceID)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	current, err := s.readNativeSettings(ctx, d, id, a)
	if err != nil {
		s.executionFail(w, deviceID, err)
		return
	}
	if !write {
		writeJSON(w, 200, current)
		return
	}
	params := map[string]any{"threadId": id}
	var selection modelSelection
	if len(body.ModelSelection) > 0 {
		if json.Unmarshal(body.ModelSelection, &selection) != nil || !selection.valid() {
			fail(w, 400, "模型设置无效")
			return
		}
		params["model"] = selection.Model
		if selection.Effort != "" {
			params["effort"] = selection.Effort
		}
	} else if body.RuntimeMode == "full-access" {
		params["approvalPolicy"] = "never"
		params["sandboxPolicy"] = map[string]any{"type": "dangerFullAccess"}
	} else {
		params["approvalPolicy"] = "on-request"
		params["sandboxPolicy"] = map[string]any{"type": "workspaceWrite"}
	}
	if body.ExpectedRevision != "" && body.ExpectedRevision != current.Revision {
		fail(w, 409, "终端设置已变化，请刷新后重试")
		return
	}
	fresh, ok := s.thread(session.Group, deviceID, id)
	if !ok || (fresh.Status != "idle" && fresh.Status != "history" && fresh.Status != "failed" && fresh.Status != "interrupted") {
		fail(w, 409, "会话状态已变化，请刷新后重试")
		return
	}
	_, err = a.call(ctx, "thread/settings/update", params)
	if err != nil {
		var rpc *relay.RPCError
		if errors.As(err, &rpc) && rpc.Code == -32601 {
			fail(w, http.StatusNotImplemented, "当前 Codex 版本不支持会话设置同步，请升级终端")
			return
		}
		s.executionFail(w, deviceID, err)
		return
	}
	beforeRead, _ := s.thread(session.Group, deviceID, id)
	raw, err := a.call(ctx, "thread/resume", map[string]any{"threadId": id, "excludeTurns": true})
	if err != nil {
		s.executionFail(w, deviceID, err)
		return
	}
	var settings *executionSettings
	latest, ok := s.thread(session.Group, deviceID, id)
	if ok && latest.ExecutionSettings != nil && latest.ExecutionSettings.sourceApp == a.id && latest.ExecutionSettings != beforeRead.ExecutionSettings {
		settings = latest.ExecutionSettings
	} else {
		settings = s.recordExecutionSettings(d, id, executionSettingsFromNative(raw, a.id))
	}
	if settings == nil {
		fail(w, 502, "终端未确认设置，请刷新查看")
		return
	}
	writeJSON(w, 200, settings)
}
