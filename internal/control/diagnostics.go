package control

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"agentteam/internal/relay"
)

type deviceHealth struct {
	RuntimeMode    string    `json:"runtime_mode"`
	State          string    `json:"state"`
	Stage          string    `json:"stage,omitempty"`
	Code           string    `json:"code,omitempty"`
	RPCCode        int       `json:"rpc_code,omitempty"`
	ConnectedAt    time.Time `json:"connected_at,omitempty"`
	DisconnectedAt time.Time `json:"disconnected_at,omitempty"`
	LastResponseAt time.Time `json:"last_response_at,omitempty"`
	CheckedAt      time.Time `json:"checked_at,omitempty"`
	AppState       string    `json:"app_state"`
}

func (s *Server) deviceHealth(id string) deviceHealth {
	rt := s.runtime(id)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	h := rt.health
	if h.State == "" {
		h.State = "not_connected"
		h.Stage = "executor"
		h.Code = "EXEC_NOT_CONNECTED"
	}
	h.AppState = "not_started"
	h.RuntimeMode = "not_started"
	if rt.app != nil {
		h.RuntimeMode = "shared_local"
		h.AppState = "running"
		rt.app.mu.Lock()
		if rt.app.readError && time.Since(rt.app.lastReadAt) > 15*time.Second {
			h.AppState = "unresponsive"
		}
		rt.app.mu.Unlock()
		select {
		case <-rt.app.done:
			h.AppState = "stopped"
			rt.app.mu.Lock()
			h.Code = rt.app.stopCode
			rt.app.mu.Unlock()
		default:
		}
	}
	if h.State == "online" && (h.AppState == "unresponsive" || h.AppState == "stopped") {
		h.Stage = "app_server"
		if h.Code == "" {
			h.Code = "APP_" + strings.ToUpper(h.AppState)
		}
	}
	if rt.sharedError && h.State == "online" {
		h.State = "degraded"
		h.Stage = "app_server"
		h.Code = "SHARED_RUNTIME_UNAVAILABLE"
		h.AppState = "not_connected"
	}
	return h
}

// Only classify observed failures; this does not claim to know the PC's network state.
func (s *Server) executorFailure(id, registration, stage, code string, err error) {
	rt := s.runtime(id)
	rt.mu.Lock()
	if rt.reg.ID != registration || rt.peer != nil {
		rt.mu.Unlock()
		return
	}
	rt.health.State = "degraded"
	rt.health.Stage = stage
	rt.health.Code = code
	rt.health.CheckedAt = time.Now().UTC()
	var rpc *relay.RPCError
	rt.health.RPCCode = 0
	if errors.As(err, &rpc) {
		rt.health.RPCCode = rpc.Code
	}
	rt.mu.Unlock()
}

func (s *Server) probeDevice(ctx context.Context, id string) deviceHealth {
	rt := s.runtime(id)
	peer := rt.currentPeer()
	if peer == nil {
		return s.deviceHealth(id)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	// Official read-only RPC tests the encrypted request/response path, not just TCP.
	err := peer.Call(ctx, "environment/info", map[string]any{}, nil)
	rt.mu.Lock()
	if rt.peer == peer {
		rt.health.CheckedAt = time.Now().UTC()
		if err == nil {
			rt.health.State = "online"
			rt.health.Stage = ""
			rt.health.Code = ""
			rt.health.RPCCode = 0
			rt.health.LastResponseAt = rt.health.CheckedAt
		} else {
			rt.health.State = "degraded"
			rt.health.Stage = "executor"
			rt.health.Code = "EXEC_RPC_UNRESPONSIVE"
			var rpc *relay.RPCError
			if errors.As(err, &rpc) {
				rt.health.RPCCode = rpc.Code
			}
		}
	}
	rt.mu.Unlock()
	return s.deviceHealth(id)
}

func (s *Server) probeEndpoint(w http.ResponseWriter, r *http.Request, session browserSession) {
	id := r.PathValue("device")
	_, ok := s.device(session.Group, id)
	if !ok {
		fail(w, 404, "终端不存在")
		return
	}
	h := s.probeDevice(r.Context(), id)
	s.publish(session.Group, event{Type: "devices", DeviceID: id})
	writeJSON(w, 200, h)
}

// Explicit recovery rotates the device credential; plaintext is returned once.
// Model-provider credentials and the stable device/account identity are untouched.
func (s *Server) recoverDevice(w http.ResponseWriter, r *http.Request, session browserSession) {
	id := r.PathValue("device")
	rt := s.runtime(id)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	_, ok := s.device(session.Group, id)
	if !ok {
		fail(w, 404, "终端不存在")
		return
	}
	token := randomToken()
	s.store.mu.Lock()
	stored := s.store.data.Devices[id]
	old := stored.TokenHash
	stored.TokenHash = hashToken(token)
	statuses := map[*Thread]string{}
	for _, t := range s.store.data.Threads {
		if t.DeviceID == id && (t.Status == "running" || t.Status == "submitting" || t.Status == "approval") {
			statuses[t] = t.Status
			t.Status = "unknown"
		}
	}
	s.store.dirty = true
	err := s.store.saveLocked()
	if err != nil {
		stored.TokenHash = old
		for t, status := range statuses {
			t.Status = status
		}
		s.store.dirty = true
	}
	path := stored.CodexPath
	home := stored.CodexHome
	installDir := stored.CodexInstallDir
	provider := stored.AssistantCLI
	auto := stored.CodexAuto
	s.store.mu.Unlock()
	if err != nil {
		fail(w, 500, "无法保存恢复凭据")
		return
	}
	rt.mu.Lock()
	p, a := rt.peer, rt.app
	rt.peer = nil
	rt.app = nil
	rt.reg = registration{}
	rt.sessionID = ""
	rt.health.State = "offline"
	rt.health.Stage = "executor"
	rt.health.Code = "EXEC_RESTART_REQUIRED"
	rt.health.DisconnectedAt = time.Now().UTC()
	rt.mu.Unlock()
	if a != nil {
		a.close()
	}
	if p != nil {
		p.Close()
	}
	s.mu.Lock()
	for key, approval := range s.approvals {
		if approval.DeviceID == id {
			delete(s.approvals, key)
		}
	}
	s.mu.Unlock()
	s.publish(session.Group, event{Type: "devices", DeviceID: id})
	writeJSON(w, 200, map[string]any{"assistant_cli": provider, "device_id": id, "device_token": token, "server_url": s.executorOrigin(r), "pairing_ca": s.pairingCA(r), "codex_home": home, "codex_path": path, "codex_install_dir": installDir, "codex_auto": auto})
}

func requestFailure(err error) (string, int) {
	var rpc *relay.RPCError
	if errors.As(err, &rpc) {
		return "CODEX_RPC_REJECTED", rpc.Code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "CODEX_RESPONSE_TIMEOUT", 0
	}
	return "CODEX_DELIVERY_UNKNOWN", 0
}

func (s *Server) executionFail(w http.ResponseWriter, id string, err error) {
	code, stage := "APP_RPC_FAILED", "app_server"
	status := http.StatusBadGateway
	if s.runtime(id).currentPeer() == nil {
		code = "EXEC_DISCONNECTED"
		stage = "executor"
		status = http.StatusServiceUnavailable
	} else if errors.Is(err, context.DeadlineExceeded) {
		code = "APP_RESPONSE_TIMEOUT"
	}
	if errors.Is(err, errThreadBusy) {
		code = "THREAD_BUSY"
		status = http.StatusConflict
	}
	if errors.Is(err, errSharedRuntimeUnavailable) {
		code = "SHARED_RUNTIME_UNAVAILABLE"
		stage = "app_server"
		// This is a missing PC configuration, not a failed HTTP gateway.
		// Some proxies replace 502 bodies and hide the actionable error.
		status = http.StatusConflict
	}
	result := map[string]any{"error": err.Error(), "code": code, "stage": stage, "http_status": status, "server_time": time.Now().UTC()}
	var rpc *relay.RPCError
	rpcCode := 0
	if errors.As(err, &rpc) {
		result["rpc_code"] = rpc.Code
		rpcCode = rpc.Code
	}
	// Keep arbitrary RPC text and message bodies out of persistent logs.
	slog.Warn("execution request failed", "device", id, "request_id", w.Header().Get("X-Request-ID"), "stage", stage, "code", code, "http_status", status, "rpc_code", rpcCode)
	writeJSON(w, status, result)
}
