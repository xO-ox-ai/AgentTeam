package control

import (
	"context"
	"encoding/json"
	"errors"
)

var errThreadBusy = errors.New("会话正在其他客户端执行，请等待当前轮次完成后再发送")

func (s *Server) prepareHistorySend(ctx context.Context, a *app, d Device, id string) error {
	// Resume does not submit a model turn. Concurrent sends still meet the existing
	// request-ID and startMu reservation before turn/start, so only one can send.
	raw, err := a.call(ctx, "thread/resume", map[string]any{"threadId": id, "approvalPolicy": "on-request", "sandbox": "workspace-write"})
	if err != nil {
		return err
	}
	var result struct {
		Thread nativeThread `json:"thread"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Thread.ID != id {
		return errors.New("Codex 会话标识不匹配")
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	live := s.store.data.Threads[threadKey(d.ID, id)]
	device := s.store.data.Devices[d.ID]
	if live == nil || device == nil || device.Group != d.Group || device.TokenHash != d.TokenHash {
		return errors.New("终端或会话状态已变化")
	}
	if !live.External {
		return nil
	}
	busy := result.Thread.Status.Type == "active"
	activeTurn := ""
	for _, turn := range result.Thread.Turns {
		if turn.Status == "inProgress" {
			busy = true
			activeTurn = turn.ID
		}
	}
	live.Messages = mergeNativeMessages(live.Messages, result.Thread)
	if busy && activeTurn == "" {
		return errThreadBusy
	}
	live.External = false
	live.Status = "idle"
	live.ActiveTurnID = ""
	if busy {
		live.Status = "running"
		live.ActiveTurnID = activeTurn
	}
	s.store.dirty = true
	a.mu.Lock()
	a.loaded[id] = true
	a.mu.Unlock()
	return nil
}
func eventMetadata(raw json.RawMessage) json.RawMessage {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil {
		return json.RawMessage(`{}`)
	}
	out := map[string]json.RawMessage{}
	for _, key := range []string{"threadId", "turnId", "itemId"} {
		if v := value[key]; v != nil {
			out[key] = v
		}
	}
	for _, key := range []string{"turn", "item"} {
		var item map[string]json.RawMessage
		if json.Unmarshal(value[key], &item) == nil {
			small := map[string]json.RawMessage{}
			for _, field := range []string{"id", "type", "status"} {
				if v := item[field]; v != nil {
					small[field] = v
				}
			}
			out[key], _ = json.Marshal(small)
		}
	}
	result, _ := json.Marshal(out)
	return result
}
