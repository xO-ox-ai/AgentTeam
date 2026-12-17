package control

import (
	"context"
	"errors"
	"strings"
	"time"
)

func (s *Server) executeCollaborationTurn(ctx context.Context, turn collaborationTurn) (collaborationTurnResult, error) {
	stopping := func() bool { return turn.StopRequested != nil && turn.StopRequested() }
	if stopping() {
		return collaborationTurnResult{Stopped: true}, nil
	}
	d, exists := s.device(turn.Group, turn.DeviceID)
	if !exists || !collaborationDeviceSupported(&d) {
		return collaborationTurnResult{}, errors.New("协作终端不可用")
	}
	if err := validateCollaborationModel(&d, turn.ModelSelection); err != nil {
		return collaborationTurnResult{}, err
	}
	var toolSet roleToolSet
	if scope := turn.tools; scope != nil {
		toolSet = scope.set
		defer func() {
			if scope.release != nil {
				scope.release()
			}
		}()
	}
	threadID := turn.ThreadID
	if threadID == "" {
		createCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
		thread, err := s.startManagedThreadWithAccess(createCtx, turn.Group, turn.DeviceID, turn.ProjectID, turn.FullAccess, toolSet)
		if toolSet != 0 && dynamicToolsRejected(err) && createCtx.Err() == nil && !stopping() {
			turn.Input = turn.tools.legacyInput
			turn.tools = nil
			thread, err = s.startManagedThreadWithAccess(createCtx, turn.Group, turn.DeviceID, turn.ProjectID, turn.FullAccess, 0)
		}
		cancel()
		if err != nil {
			return collaborationTurnResult{}, err
		}
		threadID = thread.ID
	}
	result := collaborationTurnResult{ThreadID: threadID}
	if turn.OnThread != nil {
		turn.OnThread(threadID)
	}
	if stopping() {
		result.Stopped = true
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	files, images := turn.codexInputs()
	request, _, err := s.submitThreadMessage(ctx, turn.Group, turn.DeviceID, threadID, threadMessageInput{
		Input: turn.Input, Files: files, Images: images, RequestID: turn.RequestID, ModelSelection: turn.ModelSelection.codex(),
	}, time.Now().UTC(), threadMessagePolicy{tools: turn.tools, collaboration: true, readOnly: turn.ReadOnly, fullAccess: turn.FullAccess, officeTitle: turn.OfficeTitle})
	if err != nil {
		// If the thread vanished after submission, there can still be a durable
		// receipt even though the caller did not receive it.
		observed, _, _ := s.observeCollaborationTurn(turn, threadID)
		result.Unknown = observed.Status != "" && observed.Status != "rejected" && observed.TurnStatus == ""
		return result, err
	}

	tick := time.NewTicker(350 * time.Millisecond)
	defer tick.Stop()
	var stopSentAt time.Time
	for {
		observed, threadStatus, answer := s.observeCollaborationTurn(turn, threadID)
		if observed.ID != "" {
			request = observed
		}
		switch request.TurnStatus {
		case "completed":
			if answer == "" {
				return result, errors.New("会话已结束，但没有可用的助手结果")
			}
			result.TurnID = request.TurnID
			result.Text = answer
			if turn.tools != nil {
				s.store.mu.Lock()
				result.PlanProposal = turn.tools.proposal
				s.store.mu.Unlock()
			}
			return result, nil
		case "interrupted":
			if stopping() {
				result.Stopped = true
				return result, nil
			}
			return result, errors.New("协作轮次已停止")
		case "failed":
			return result, errors.New("协作轮次失败或已停止")
		}
		if request.Status == "rejected" {
			return result, errors.New("Codex 拒绝启动协作轮次")
		}
		if request.Status == "unknown" || threadStatus == "unknown" || threadStatus == "" {
			result.Unknown = true
			return result, errors.New("协作轮次状态待确认")
		}
		if stopping() {
			if stopSentAt.IsZero() {
				stopSentAt = time.Now()
				if err := s.stopCollaborationTurn(ctx, turn, threadID, request.TurnID); err != nil {
					result.Unknown = true
					return result, err
				}
			} else if time.Since(stopSentAt) >= 12*time.Second {
				result.Unknown = true
				return result, errors.New("中断请求已提交，等待终端确认轮次结束")
			}
		}
		select {
		case <-ctx.Done():
			result.Unknown = true
			return result, ctx.Err()
		case <-tick.C:
		}
	}
}

func (s *Server) stopCollaborationTurn(ctx context.Context, turn collaborationTurn, threadID, turnID string) error {
	if turnID == "" {
		return errors.New("暂未取得可中断的轮次编号")
	}
	rt := s.runtime(turn.DeviceID)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	if _, ok := s.device(turn.Group, turn.DeviceID); !ok {
		return errors.New("终端已移除")
	}
	rt.mu.Lock()
	a := rt.app
	rt.mu.Unlock()
	if a == nil {
		return errors.New("终端已断开，请重新连接后核对")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	// The runtime validates both IDs. A late stop cannot interrupt a newer turn.
	_, err := a.call(ctx, "turn/interrupt", map[string]string{"threadId": threadID, "turnId": turnID})
	return err
}

func (s *Server) observeCollaborationTurn(turn collaborationTurn, threadID string) (Request, string, string) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	key := threadKey(turn.DeviceID, threadID)
	request := s.store.data.Requests[turn.Group+"/"+turn.RequestID]
	thread := s.store.data.Threads[key]
	d := s.store.data.Devices[turn.DeviceID]
	if request.ThreadID != key {
		return Request{}, "", ""
	}
	if d == nil || d.Revoked || d.Group != turn.Group || thread == nil || thread.Group != turn.Group {
		return request, "", ""
	}
	if request.TurnStatus == "completed" && request.TurnID != "" {
		// Intermediate updates are also agentMessage items. Use the final
		// message from this exact turn as the result.
		for index := len(thread.Messages) - 1; index >= 0; index-- {
			message := thread.Messages[index]
			if message.Role == "assistant" && message.TurnID == request.TurnID && strings.TrimSpace(message.Text) != "" {
				return request, thread.Status, strings.TrimSpace(message.Text)
			}
		}
	}
	return request, thread.Status, ""
}
