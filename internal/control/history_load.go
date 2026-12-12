package control

import (
	"agentteam/internal/relay"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

type historyReadError struct {
	RequestID string    `json:"request_id,omitempty"`
	Code      string    `json:"code"`
	Stage     string    `json:"stage"`
	Message   string    `json:"message"`
	RPCCode   int       `json:"rpc_code,omitempty"`
	At        time.Time `json:"at"`
}
type historyRead struct {
	done chan struct{}
	err  error
}

func (s *Server) beginHistory(d Device, id string, force bool) *historyRead {
	rt := s.runtime(d.ID)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.historyReads == nil {
		rt.historyReads = map[string]*historyRead{}
	}
	if rt.historyErrors == nil {
		rt.historyErrors = map[string]*historyReadError{}
	}
	if read := rt.historyReads[id]; read != nil {
		return read
	}
	if last := rt.historyErrors[id]; last != nil && !force && time.Since(last.At) < 30*time.Second {
		return nil
	}
	if len(rt.historyReads) >= 2 {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.background.Add(1)
	s.mu.Unlock()
	delete(rt.historyErrors, id)
	read := &historyRead{done: make(chan struct{})}
	rt.historyReads[id] = read
	go func() {
		defer s.background.Done()
		ctx, cancel := context.WithTimeout(s.lifetime, 90*time.Second)
		defer cancel()
		expected, _ := s.thread(d.Group, d.ID, id)
		n, err := s.readNative(ctx, d, id)
		// Reading is idempotent. Reopen a stopped proxy once; never retry turns here.
		if err != nil && ctx.Err() == nil && s.runtime(d.ID).currentPeer() != nil {
			rt.mu.Lock()
			a := rt.app
			rt.mu.Unlock()
			if a != nil {
				select {
				case <-a.done:
					n, err = s.readNative(ctx, d, id)
				default:
				}
			}
		}
		if err == nil && !s.importNativeSnapshot(d, n, true, &expected) {
			err = errors.New("会话状态已变化，请重新打开")
		}
		var failure *historyReadError
		if err != nil {
			failure = s.historyError(d.ID, err)
		}
		rt.mu.Lock()
		read.err = err
		if failure != nil {
			rt.historyErrors[id] = failure
		} else {
			delete(rt.historyErrors, id)
		}
		delete(rt.historyReads, id)
		close(read.done)
		rt.mu.Unlock()
		s.publish(d.Group, event{Type: "threads", DeviceID: d.ID, ThreadID: id})
	}()
	return read
}
func (s *Server) loadHistory(ctx context.Context, d Device, id string) error {
	read := s.beginHistory(d, id, true)
	if read == nil {
		return errors.New("PC 历史读取繁忙")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-read.done:
		return read.err
	}
}
func (s *Server) historyError(device string, err error) *historyReadError {
	code, message := "PC_HISTORY_READ_FAILED", "PC 会话正文读取失败，请重试"
	if s.runtime(device).currentPeer() == nil {
		code = "EXEC_DISCONNECTED"
		message = "终端离线，显示已有缓存"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		code = "PC_HISTORY_TIMEOUT"
		message = "PC 会话正文读取超时，请重试"
	}
	h := s.deviceHealth(device)
	if h.Code != "" && h.Stage == "app_server" {
		code = h.Code
		message = "上次正文读取失败；当前连接状态见诊断，可重试读取"
	}
	result := &historyReadError{Code: code, Stage: "pc_history", Message: message, At: time.Now().UTC()}
	var rpc *relay.RPCError
	if errors.As(err, &rpc) {
		result.Code = "PC_HISTORY_RPC_REJECTED"
		result.RPCCode = rpc.Code
	}
	slog.Warn("PC history read failed", "device", device, "code", result.Code, "rpc_code", result.RPCCode)
	return result
}
func (s *Server) getThread(w http.ResponseWriter, r *http.Request, session browserSession) {
	t, ok := s.thread(session.Group, r.PathValue("device"), r.PathValue("thread"))
	if !ok {
		fail(w, 404, "会话不存在")
		return
	}
	force := r.URL.Query().Get("refresh") == "1"
	{
		d, exists := s.device(session.Group, t.DeviceID)
		if exists {
			if t.External && t.LastSyncedAt.IsZero() {
				if cached, hit := s.views.load(r.Context(), t, "latest"); hit && !cached.SyncedAt.IsZero() {
					s.store.mu.Lock()
					live := s.store.data.Threads[threadKey(t.DeviceID, t.ID)]
					if live != nil && live.External && live.Group == d.Group {
						live.Messages = cached.Messages
						live.LastSyncedAt = cached.SyncedAt
						s.store.dirty = true
					}
					s.store.mu.Unlock()
					t, _ = s.thread(session.Group, t.DeviceID, t.ID)
				}
			}
			stale := force || t.LastSyncedAt.IsZero() || t.UpdatedAt.After(t.LastSyncedAt) || time.Since(t.LastSyncedAt) >= 10*time.Second
			if stale && s.runtime(d.ID).currentPeer() != nil {
				s.beginHistory(d, t.ID, force)
			}
			rt := s.runtime(d.ID)
			rt.mu.Lock()
			t.HistoryLoading = rt.historyReads[t.ID] != nil
			if last := rt.historyErrors[t.ID]; last != nil {
				copy := *last
				t.HistoryError = &copy
			}
			rt.mu.Unlock()
			if stale && !t.HistoryLoading && rt.currentPeer() == nil {
				t.HistoryError = s.historyError(d.ID, errors.New("offline"))
			}
		}
	}
	if t.HistoryError != nil {
		t.HistoryError.RequestID = w.Header().Get("X-Request-ID")
	}
	s.writeThreadView(w, r, t)
}
