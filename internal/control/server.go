package control

import (
	"agentteam/internal/connect"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"agentteam/internal/l10n"
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"agentteam/internal/noise"
	"agentteam/internal/observability"
	"agentteam/internal/relay"
	"github.com/coder/websocket"
)

type Config struct {
	Database                        DatabaseConfig
	DataDir, PublicURL, ExecutorURL string
	PairingCA                       string
	Redis                           RedisConfig
	Web                             http.Handler
	AccessLogger                    *slog.Logger
}
type browserSession struct {
	Group, CSRF string
	AccountID   string
	Email       string
	Expires     time.Time
	Remember    bool
}
type registration struct {
	ID, DeviceID, Ticket string
	Key                  noise.PublicKey
}
type runtimeDevice struct {
	sharedError   bool
	historyMu     sync.Mutex
	historyReads  map[string]*historyRead
	historyErrors map[string]*historyReadError
	health        deviceHealth
	mu            sync.Mutex
	startMu       sync.Mutex
	peer          *relay.Peer
	app           *app
	sessionID     string
	info          json.RawMessage
	reg           registration
}
type approval struct {
	ID, Group, DeviceID, ThreadID string
	Message                       relay.Message
	App                           *app
	CreatedAt                     time.Time
}
type event struct {
	Group    string          `json:"-"`
	Type     string          `json:"type"`
	DeviceID string          `json:"device_id,omitempty"`
	ThreadID string          `json:"thread_id,omitempty"`
	Method   string          `json:"method,omitempty"`
	Params   json.RawMessage `json:"params,omitempty"`
}
type Server struct {
	workBuddy         workBuddyService
	connectionOps     connectionGate
	filing            sync.Map
	passwordWorkers   chan struct{}
	lifetime          context.Context
	cancel            context.CancelFunc
	background        sync.WaitGroup
	collaborationWake chan struct{}
	closed            bool
	mediaMu           sync.Mutex
	mediaTransfers    chan struct{}
	mediaPruned       time.Time
	audit             *usageStore
	views             *viewCache
	cfg               Config
	store             *Store
	mu                sync.Mutex
	sessions          map[string]browserSession
	devices           map[string]*runtimeDevice
	grants            map[string]struct {
		Registration string
		Key          noise.PublicKey
		Expires      time.Time
	}
	approvals   map[string]approval
	subscribers map[string]map[chan event]struct{}
	attempts    map[string][]time.Time
	handler     http.Handler
}

func parseOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Path != "" && u.Path != "/" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("public URL must be an absolute origin")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", errors.New("public URL must use HTTP or HTTPS / 服务地址必须使用 HTTP 或 HTTPS")
	}
	return strings.TrimRight(raw, "/"), nil
}

func New(cfg Config) (*Server, error) {
	var err error
	cfg.PublicURL, err = parseOrigin(cfg.PublicURL)
	if err != nil {
		return nil, err
	}
	if cfg.ExecutorURL == "" {
		cfg.ExecutorURL = cfg.PublicURL
	} else if cfg.ExecutorURL, err = parseOrigin(cfg.ExecutorURL); err != nil {
		return nil, err
	}
	store, err := openStore(cfg.DataDir, cfg.Database)
	if err != nil {
		return nil, err
	}
	helperCert, publicCert, err := connect.Identity(store.secret)
	if err == nil {
		err = os.WriteFile(filepath.Join(store.root, "connect-root.pem"), publicCert, 0644)
	}
	if err != nil {
		store.records.db.Close()
		return nil, fmt.Errorf("connection helper certificate: %w", err)
	}
	s := &Server{passwordWorkers: make(chan struct{}, 4), cfg: cfg, store: store, sessions: map[string]browserSession{}, devices: map[string]*runtimeDevice{}, grants: map[string]struct {
		Registration string
		Key          noise.PublicKey
		Expires      time.Time
	}{}, approvals: map[string]approval{}, subscribers: map[string]map[chan event]struct{}{}, attempts: map[string][]time.Time{}}
	s.lifetime, s.cancel = context.WithCancel(context.Background())
	s.mediaTransfers = make(chan struct{}, 4)
	s.collaborationWake = make(chan struct{}, 1)
	s.store.records.db.SetMaxIdleConns(1)
	if cfg.ExecutorURL != cfg.PublicURL {
		s.cfg.PairingCA = ""
	}
	s.views, err = newViewCache(cfg.Redis, string(store.secret)+cfg.PublicURL)
	if err != nil {
		s.cancel()
		store.records.db.Close()
		return nil, err
	}
	s.audit, err = openUsage(cfg.DataDir)
	if err != nil {
		store.records.db.Close()
		if s.views.redis != nil {
			_ = s.views.redis.Close()
		}
		s.cancel()
		return nil, err
	}
	for key, reply := range s.store.data.CLIReplies {
		if reply.State == "running" {
			reply.State = "unknown"
			reply.Text = "Service restarted. Check the terminal before retrying / 服务已重启，请核对终端执行状态"
			s.store.data.CLIReplies[key] = reply
			s.store.dirty = true
		}
	}
	s.restoreBrowserSessions()
	s.recoverCollaborations()
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+connect.Path, connect.Handler(helperCert, s, s.lifetime))
	mux.HandleFunc("GET /api/device-binding", s.authorized(s.bindingOptions))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"status": "ok", "version": Version})
	})
	mux.HandleFunc("GET /api/options", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"auth_mode": "local", "version": Version})
	})
	mux.HandleFunc("POST /api/login", s.accountLogin(false))
	mux.HandleFunc("PUT /api/collaboration/catalog/preference", s.authorized(s.saveCatalogPreference))
	mux.HandleFunc("POST /api/collaboration/teams/preview", s.authorized(s.fixedTeams))
	mux.HandleFunc("PATCH /api/collaboration/teams/{id}", s.authorized(s.fixedTeams))
	for _, method := range []string{"GET", "POST", "PUT"} {
		mux.HandleFunc(method+" /api/collaboration/teams", s.authorized(s.fixedTeams))
	}
	s.registerConnections(mux)
	mux.HandleFunc("GET /api/collaboration/pool", s.authorized(s.collaborationPool))
	mux.HandleFunc("PUT /api/collaboration/pool", s.authorized(s.collaborationPool))
	mux.HandleFunc("GET /api/collaboration/share/{kind}/{id}", s.authorized(s.communityShare))
	for _, route := range []string{"GET /api/collaboration/roles", "POST /api/collaboration/roles", "PATCH /api/collaboration/roles/{id}", "DELETE /api/collaboration/roles/{id}"} {
		mux.HandleFunc(route, s.authorized(s.roleTemplateCatalog))
	}
	mux.HandleFunc("GET /api/collaborations/{id}/artifacts/{key}", s.authorized(s.collaborationArchiveDownload))
	mux.HandleFunc("PUT /api/collaborations/{id}/role-template", s.authorized(s.assignRoleTemplate))
	mux.HandleFunc("GET /api/collaboration/templates", s.authorized(s.listCollaborationTemplates))
	mux.HandleFunc("GET /api/collaborations", s.authorized(s.collaborations))
	mux.HandleFunc("POST /api/collaborations", s.authorized(s.collaborations))
	mux.HandleFunc("GET /api/collaborations/{id}", s.authorized(s.collaboration))
	mux.HandleFunc("POST /api/collaborations/{id}/office/members", s.authorized(s.addOfficeMember))
	mux.HandleFunc("PUT /api/collaborations/{id}/office/members/{member}", s.authorized(s.editOfficeMember))
	mux.HandleFunc("DELETE /api/collaborations/{id}/office/members/{member}", s.authorized(s.dismissOfficeMember))
	mux.HandleFunc("POST /api/collaborations/{id}/office/messages", s.authorized(s.sendOfficeMessage))
	mux.HandleFunc("PUT /api/collaborations/{id}/office/board/{card}", s.authorized(s.saveOfficeCard))
	mux.HandleFunc("POST /api/collaborations/{id}/office/library", s.authorized(s.officeLibrary))
	mux.HandleFunc("PUT /api/collaborations/{id}/office/timer", s.authorized(s.officeTimer))
	mux.HandleFunc("PUT /api/collaborations/{id}/office/review", s.authorized(s.reviewOfficeDelivery))
	mux.HandleFunc("GET /api/office-exchange", s.authorized(s.officeExchange))
	mux.HandleFunc("GET /api/office-exchange/visits/{visit}", s.authorized(s.visitOffice))
	mux.HandleFunc("GET /api/office-exchange/visits/{visit}/media/{key}", s.authorized(s.visitOfficeMedia))
	mux.HandleFunc("PUT /api/office-exchange/pool", s.authorized(s.saveOfficePool))
	mux.HandleFunc("PUT /api/office-exchange/rooms/{id}", s.authorized(s.setOfficeVisibility))
	mux.HandleFunc("PUT /api/office-exchange/rooms/{id}/tasks/{task}", s.authorized(s.delegateFlowTask))
	mux.HandleFunc("POST /api/office-exchange/offers", s.authorized(s.offerOfficeSession))
	mux.HandleFunc("POST /api/office-exchange/offers/{id}", s.authorized(s.officeLoanAction))
	mux.HandleFunc("PATCH /api/collaborations/{id}", s.authorized(s.collaboration))
	mux.HandleFunc("DELETE /api/collaborations/{id}", s.authorized(s.deleteCollaboration))
	mux.HandleFunc("POST /api/collaborations/{id}/revise", s.authorized(s.reviseCollaboration))
	mux.HandleFunc("POST /api/collaborations/{id}/start", s.authorized(s.startCollaboration))
	mux.HandleFunc("POST /api/collaborations/{id}/gate", s.authorized(s.chooseCollaborationGate))
	mux.HandleFunc("POST /api/collaborations/{id}/operations/{operation}", s.authorized(s.collaborationOperation))
	mux.HandleFunc("GET /api/signoffs", s.authorized(s.signInbox))
	mux.HandleFunc("POST /api/signoffs/{id}", s.authorized(s.signStep))
	mux.HandleFunc("GET /api/signoffs/{id}/{version}/files/{key}", s.authorized(s.signDownload))
	mux.HandleFunc("POST /api/collaborations/{id}/decisions", s.authorized(s.recordProjectDecision))
	mux.HandleFunc("GET /api/devices/{device}/cli", s.authorized(s.terminalCLI))
	mux.HandleFunc("POST /api/devices/{device}/cli", s.authorized(s.terminalCLI))
	mux.HandleFunc("POST /api/collaborations/{id}/continue", s.authorized(s.continueCollaboration))
	mux.HandleFunc("POST /api/collaborations/{id}/action", s.authorized(s.collaborationAction))
	mux.HandleFunc("POST /api/logout", s.authorized(s.logout))
	mux.HandleFunc("POST /api/register", s.accountLogin(true))
	mux.HandleFunc("GET /api/session", s.authorized(s.session))
	mux.HandleFunc("GET /api/workbuddy/callback", workBuddyReturn)
	mux.HandleFunc("GET /api/workbuddy", s.authorized(s.workBuddyAPI))
	mux.HandleFunc("POST /api/workbuddy/{action}", s.authorized(s.workBuddyAPI))
	mux.HandleFunc("PUT /api/session/history-range", s.authorized(s.saveHistoryRange))
	mux.HandleFunc("GET /api/devices", s.authorized(s.listDevices))
	mux.HandleFunc("POST /api/devices", s.authorized(s.addDevice))
	mux.HandleFunc("POST /api/binding-stage/{stage}", s.authorized(s.browserBindingStage))
	mux.HandleFunc("POST /cloud/environment/{device}/binding-stage/{stage}", s.localBindingStage)
	mux.HandleFunc("PATCH /api/devices/{device}", s.authorized(s.renameDevice))
	mux.HandleFunc("DELETE /api/devices/{device}", s.authorized(s.removeDevice))
	mux.HandleFunc("POST /api/devices/{device}/probe", s.authorized(s.probeEndpoint))
	mux.HandleFunc("GET /api/devices/{device}/models", s.authorized(s.listModels))
	mux.HandleFunc("GET /api/devices/{device}/skills", s.authorized(s.listSkills))
	mux.HandleFunc("POST /api/devices/{device}/recovery", s.authorized(s.recoverDevice))
	mux.HandleFunc("POST /api/devices/{device}/sync", s.authorized(s.syncHistoryEndpoint))
	mux.HandleFunc("DELETE /api/threads/{device}/{thread}", s.authorized(s.deleteThreadEndpoint))
	mux.HandleFunc("POST /api/threads/{device}/{thread}/resume", s.authorized(s.resumeHistoryEndpoint))
	mux.HandleFunc("GET /api/threads/{device}/{thread}/files/{file}", s.authorized(s.getMedia))
	mux.HandleFunc("GET /api/threads/{device}/{thread}/images/{image}", s.authorized(s.getImage))
	mux.HandleFunc("GET /api/threads", s.authorized(s.listThreads))
	mux.HandleFunc("POST /api/threads", s.authorized(s.createThread))
	mux.HandleFunc("GET /api/threads/{device}/{thread}", s.authorized(s.getThread))
	mux.HandleFunc("GET /api/threads/{device}/{thread}/settings", s.authorized(s.threadSettings))
	mux.HandleFunc("PATCH /api/threads/{device}/{thread}/settings", s.authorized(s.threadSettings))
	mux.HandleFunc("POST /api/threads/{device}/{thread}/messages", s.authorized(s.sendMessage))
	mux.HandleFunc("POST /api/threads/{device}/{thread}/interrupt", s.authorized(s.interrupt))
	mux.HandleFunc("GET /api/approvals", s.authorized(s.listApprovals))
	mux.HandleFunc("POST /api/approvals/{approval}", s.authorized(s.replyApproval))
	mux.HandleFunc("GET /api/events", s.authorized(s.events))
	mux.HandleFunc("GET /cloud/environment/{device}/status", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.executorDevice(r); !ok {
			fail(w, 401, "invalid device credential")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /cloud/environment/{device}/recovery-ready", s.recoveryReady)
	mux.HandleFunc("POST /cloud/environment/{device}/register", s.register)
	mux.HandleFunc("POST /cloud/environment/{device}/validate", s.validate)
	mux.HandleFunc("GET /relay/{device}", s.executorSocket)
	if cfg.Web != nil {
		for _, route := range []string{"/{$}", "/index.html", "/en/messages.json", "/zh-CN/messages.json", "/browser.js", "/i18n.js", "/app.js", "/workbuddy.js", "/workbuddy-return.js", "/workbuddy.css", "/interactive.js", "/interactive.css", "/skill-picker.js", "/chart-frame.html", "/codex-viewer-notice.txt", "/clients.js", "/launcher.js", "/connection-library.js", "/collaboration.js", "/collaboration-office.js", "/collaboration-review.js", "/collaboration-desk.js", "/collaboration-operations.js", "/collaboration-board.js", "/collaboration-scope.js", "/collaboration-tags.js", "/collaboration-uploads.js", "/collaboration-exchange.js", "/collaboration-office.css", "/collaboration-desk.css", "/collaboration-exchange.css", "/collaboration-chat.js", "/collaboration-json.js", "/collaboration-catalog.js", "/collaboration-pixels.js", "/collaboration-workflow.js", "/collaboration.css", "/windows-bind.json", "/en/windows-bind.json", "/zh-CN/windows-bind.json", "/style.css", "/brand/{asset}"} {
			mux.Handle("GET "+route, cfg.Web)
		}
	}
	s.handler = s.headers(publicHTTP(mux))
	if cfg.AccessLogger != nil {
		s.handler = observability.Access(cfg.AccessLogger, s.handler)
	}
	return s, nil
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }
func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Language", l10n.Language(r))
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self' https://api.github.com/repos/xO-ox-ai/AgentTeam/contents/community/; img-src 'self' data: blob:; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) {
	msg = l10n.ErrorMessage(w.Header().Get("Content-Language"), msg)
	writeJSON(w, code, map[string]any{"error": msg, "code": "HTTP_" + strconv.Itoa(code), "http_status": code, "server_time": time.Now().UTC()})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(30 * time.Second))
	defer controller.SetReadDeadline(time.Time{})
	limit := int64(128 * 1024)
	if strings.HasPrefix(r.URL.Path, "/api/collaboration/teams") {
		limit = 512 * 1024
	}
	if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/threads/") && strings.HasSuffix(r.URL.Path, "/messages") {
		// At most 4 MiB of images and 8 MiB of files before base64 encoding.
		limit = 17 * 1024 * 1024
	}
	if _, ok := v.(*officePost); ok {
		// Only this request may carry up to 8 MiB before base64 encoding.
		limit = 12 * 1024 * 1024
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		rejectHTTP(w, http.StatusBadRequest)
		return false
	}
	if d.Decode(&struct{}{}) != io.EOF {
		rejectHTTP(w, http.StatusBadRequest)
		return false
	}
	return true
}
func (s *Server) originOK(r *http.Request) bool {
	if origin := connect.Origin(r); origin != "" {
		return r.Header.Get("Origin") == "" || r.Header.Get("Origin") == origin
	}
	return r.Header.Get("Origin") == "" || r.Header.Get("Origin") == s.cfg.PublicURL
}

type authed func(http.ResponseWriter, *http.Request, browserSession)

func (s *Server) authorized(fn authed) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("agentteam_session")
		if err != nil {
			rejectHTTP(w, http.StatusUnauthorized)
			return
		}
		s.mu.Lock()
		session, ok := s.sessions[hashToken(c.Value)]
		s.mu.Unlock()
		if !ok || time.Now().After(session.Expires) {
			rejectHTTP(w, http.StatusUnauthorized)
			return
		}
		if !s.originOK(r) || (r.Method != "GET" || r.URL.Path == "/api/admin/stats") &&
			!hmac.Equal([]byte(r.Header.Get("X-CSRF-Token")), []byte(session.CSRF)) {
			rejectHTTP(w, http.StatusForbidden)
			return
		}
		// SSE stays a streaming channel; API traffic statistics exclude its long-lived frames.
		if r.URL.Path == "/api/events" {
			fn(w, r, session)
			return
		}
		started := time.Now()
		observed := &usageResponse{ResponseWriter: w, status: 200}
		defer func() { s.audit.request(session, r.URL.Path, observed.status, observed.bytes, time.Since(started)) }()
		fn(observed, r, session)
	}
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request, session browserSession) {
	c, _ := r.Cookie("agentteam_session")
	if err := s.revokeBrowserSession(hashToken(c.Value)); err != nil {
		fail(w, 500, "无法保存退出状态，请重试")
		return
	}
	s.mu.Lock()
	delete(s.sessions, hashToken(c.Value))
	s.mu.Unlock()
	s.audit.loginEvent(session, "logout")
	http.SetCookie(w, &http.Cookie{Name: "agentteam_session", Path: "/", HttpOnly: true, Secure: strings.HasPrefix(s.cfg.PublicURL, "https:"), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) session(w http.ResponseWriter, r *http.Request, session browserSession) {
	writeJSON(w, 200, s.sessionData(session))
}
func (s *Server) runtime(id string) *runtimeDevice {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := s.devices[id]
	if rt == nil {
		rt = &runtimeDevice{}
		s.devices[id] = rt
	}
	return rt
}
func (rt *runtimeDevice) currentPeer() *relay.Peer {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.peer
}

func (rt *runtimeDevice) online() bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.peer != nil
}
func (s *Server) device(group, id string) (Device, bool) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	d, ok := s.store.data.Devices[id]
	if !ok || d.Revoked || !s.groupAllowed(group, d.Group) {
		return Device{}, false
	}
	copy := *d
	copy.Projects = append([]Project{}, d.Projects...)
	return copy, true
}
func (s *Server) listDevices(w http.ResponseWriter, r *http.Request, session browserSession) {
	s.store.mu.Lock()
	devices := []Device{}
	for _, d := range s.store.data.Devices {
		if !d.Revoked && s.groupAllowed(session.Group, d.Group) {
			copy := *d
			copy.Projects = append([]Project{}, d.Projects...)
			devices = append(devices, copy)
		}
	}
	s.store.mu.Unlock()
	sort.Slice(devices, func(i, j int) bool { return devices[i].CreatedAt.Before(devices[j].CreatedAt) })
	out := []map[string]any{}
	for _, d := range devices {
		rt := s.runtime(d.ID)
		health := s.deviceHealth(d.ID)
		out = append(out, map[string]any{"id": d.ID, "assistant_cli": d.AssistantCLI, "kind": d.Kind, "name": d.Name, "projects": d.Projects, "codex_path": d.CodexPath, "codex_install_dir": d.CodexInstallDir, "codex_home": d.CodexHome, "online": rt.online(), "can_control": rt.online(), "collaboration_ready": true, "collaboration_full_access": true, "created_at": d.CreatedAt, "health": health, "environment_info": json.RawMessage(s.environmentInfo(d.ID))})
	}
	writeJSON(w, 200, out)
}
func (s *Server) addDevice(w http.ResponseWriter, r *http.Request, session browserSession) {
	var body struct {
		AssistantCLI    string    `json:"assistant_cli"`
		Name            string    `json:"name"`
		CodexPath       string    `json:"codex_path"`
		CodexInstallDir string    `json:"codex_install_dir"`
		CodexHome       string    `json:"codex_home"`
		Projects        []Project `json:"projects"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.AssistantCLI != "" && terminalCLIs[body.AssistantCLI] == "" {
		fail(w, 400, "Unsupported CLI / 未知的 CLI")
		return
	}
	if len(body.Name) > 100 || len(body.Projects) > 32 {
		fail(w, 400, "终端名称过长或项目数量过多")
		return
	}
	if body.CodexPath == "" {
		body.CodexPath = "codex"
	}
	if strings.ContainsAny(body.CodexPath+body.CodexInstallDir, "\r\n\x00") || len(body.CodexPath) > 4096 || len(body.CodexInstallDir) > 4096 || len(body.CodexHome) > 4096 {
		fail(w, 400, "Codex 路径无效")
		return
	}
	for i := range body.Projects {
		p := &body.Projects[i]
		if len(p.Path) > 4096 || strings.ContainsAny(p.Path, "\r\n\x00") || !(strings.HasPrefix(p.Path, "/") || len(p.Path) > 2 && p.Path[1] == ':' && (p.Path[2] == '\\' || p.Path[2] == '/')) {
			fail(w, 400, "项目必须使用执行终端上的绝对路径")
			return
		}
		p.ID = uuid()
		if p.Name == "" {
			p.Name = p.Path
		}
	}
	group := session.Group
	token := randomToken()
	deviceID := uuid()
	if strings.TrimSpace(body.Name) == "" {
		name := "Codex"
		if body.AssistantCLI != "" {
			name = terminalCLIs[body.AssistantCLI]
		}
		body.Name = name + " PC · " + deviceID[:6]
	}
	d := &Device{AssistantCLI: body.AssistantCLI, ID: deviceID, Group: group, CodexAuto: body.CodexPath == "codex", Name: body.Name, TokenHash: hashToken(token), CodexPath: body.CodexPath, CodexInstallDir: body.CodexInstallDir, CodexHome: body.CodexHome, Projects: body.Projects, CreatedAt: time.Now().UTC()}
	s.store.mu.Lock()
	s.store.data.Devices[d.ID] = d
	s.store.dirty = true
	err := s.store.saveLocked()
	if err != nil {
		delete(s.store.data.Devices, d.ID)
	}
	s.store.mu.Unlock()
	if err != nil {
		fail(w, 500, "无法保存终端配置")
		return
	}
	s.publish(group, event{Type: "devices"})
	s.audit.bindingEvent(group, d.ID, "bind_generated")
	writeJSON(w, 201, map[string]any{"assistant_cli": d.AssistantCLI, "device_id": d.ID, "device_token": token, "server_url": s.executorOrigin(r), "pairing_ca": s.pairingCA(r), "projects": d.Projects, "codex_home": d.CodexHome, "codex_path": d.CodexPath, "codex_install_dir": d.CodexInstallDir, "codex_auto": d.CodexAuto})
}
func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request, session browserSession) {
	id := r.PathValue("device")
	_, ok := s.device(session.Group, id)
	if !ok {
		fail(w, 404, "终端不存在")
		return
	}
	rt := s.runtime(id)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	if _, ok := s.device(session.Group, id); !ok {
		fail(w, 404, "终端不存在")
		return
	}
	s.store.mu.Lock()
	removed := s.store.data.Devices[id]
	if removed == nil {
		s.store.mu.Unlock()
		fail(w, 404, "终端不存在")
		return
	}
	statuses := map[*Thread]string{}
	cachedMessages := map[*Thread][]ChatMessage{}
	cachedHashes := map[string]map[string]string{}
	cacheThreads := []Thread{}
	delete(s.store.data.Devices, id)
	for key, t := range s.store.data.Threads {
		if t.DeviceID == id && t.Group == removed.Group {
			cacheThreads = append(cacheThreads, *t)
			cachedMessages[t] = t.Messages
			t.Messages = nil
			if hashes := s.store.data.HistoryHashes[key]; hashes != nil {
				cachedHashes[key] = hashes
				delete(s.store.data.HistoryHashes, key)
			}
		}
		if t.DeviceID == id && (t.Status == "running" || t.Status == "submitting" || t.Status == "approval") {
			statuses[t] = t.Status
			t.Status = "unknown"
		}
	}
	s.store.dirty = true
	err := s.store.saveLocked()
	if err != nil {
		s.store.data.Devices[id] = removed
		for t, messages := range cachedMessages {
			t.Messages = messages
		}
		for key, hashes := range cachedHashes {
			s.store.data.HistoryHashes[key] = hashes
		}
		for t, status := range statuses {
			t.Status = status
		}
		s.store.dirty = true
	}
	s.store.mu.Unlock()
	if err != nil {
		fail(w, 500, "无法保存终端变更")
		return
	}
	rt.mu.Lock()
	a, p := rt.app, rt.peer
	rt.app = nil
	rt.peer = nil
	rt.reg = registration{}
	rt.sessionID = ""
	rt.mu.Unlock()
	if a != nil {
		a.close()
		if p != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = p.Call(ctx, "process/terminate", map[string]string{"processId": a.id}, nil)
			cancel()
		}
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
	s.removeImages(removed.Group, id, "")
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 2*time.Second)
	cleanupErr := s.views.dropDevice(cleanupCtx, removed.Group, id, cacheThreads)
	cleanupCancel()
	if cleanupErr != nil {
		slog.Warn("device cache cleanup deferred", "device", id)
	}
	s.publish(session.Group, event{Type: "devices"})
	writeJSON(w, 200, map[string]bool{"ok": true, "cache_cleanup_pending": cleanupErr != nil})
}
func (s *Server) executorDevice(r *http.Request) (Device, bool) {
	id := r.PathValue("device")
	token, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !bearer || token == "" {
		return Device{}, false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	d, ok := s.store.data.Devices[id]
	if !ok || !hmac.Equal([]byte(d.TokenHash), []byte(hashToken(token))) {
		return Device{}, false
	}
	return *d, true
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	d, ok := s.executorDevice(r)
	if !ok {
		fail(w, 401, "invalid device credential")
		return
	}
	var body struct {
		Profile string          `json:"security_profile"`
		Key     noise.PublicKey `json:"executor_public_key"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Profile != noise.Profile {
		fail(w, 400, "unsupported security profile")
		return
	}
	if _, _, err := body.Key.Decode(); err != nil {
		fail(w, 400, "invalid executor public key")
		return
	}
	reg := registration{ID: uuid(), DeviceID: d.ID, Ticket: randomToken(), Key: body.Key}
	rt := s.runtime(d.ID)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	d, ok = s.executorDevice(r)
	if !ok {
		fail(w, 401, "invalid device credential")
		return
	}
	rt.mu.Lock()
	old, oldApp := rt.peer, rt.app
	rt.reg = reg
	rt.health.State = "registering"
	rt.health.Stage = "executor"
	rt.health.Code = ""
	rt.peer = nil
	rt.app = nil
	rt.sessionID = ""
	rt.mu.Unlock()
	if oldApp != nil {
		oldApp.close()
	}
	if old != nil {
		old.Close()
	}
	s.store.mu.Lock()
	for _, thread := range s.store.data.Threads {
		if thread.DeviceID == d.ID && (thread.Status == "running" || thread.Status == "submitting" || thread.Status == "approval") {
			thread.Status = "unknown"
			s.store.dirty = true
		}
	}
	s.store.mu.Unlock()
	s.mu.Lock()
	for id, approval := range s.approvals {
		if approval.DeviceID == d.ID {
			delete(s.approvals, id)
		}
	}
	s.mu.Unlock()
	s.publish(d.Group, event{Type: "devices", DeviceID: d.ID})
	s.audit.bindingEvent(d.Group, d.ID, "bind_registered")
	wsURL := strings.Replace(s.executorOrigin(r), "http", "ws", 1) + "/relay/" + d.ID + "?registration=" + url.QueryEscape(reg.ID) + "&ticket=" + url.QueryEscape(reg.Ticket)
	writeJSON(w, 200, map[string]string{"environment_id": d.ID, "url": wsURL, "security_profile": noise.Profile, "executor_registration_id": reg.ID})
}
func (s *Server) validate(w http.ResponseWriter, r *http.Request) {
	d, ok := s.executorDevice(r)
	if !ok {
		fail(w, 401, "invalid device credential")
		return
	}
	var body struct {
		Registration  string          `json:"executor_registration_id"`
		Key           noise.PublicKey `json:"harness_public_key"`
		Authorization string          `json:"harness_key_authorization"`
	}
	if !decode(w, r, &body) {
		return
	}
	rt := s.runtime(d.ID)
	rt.mu.Lock()
	reg := rt.reg
	rt.mu.Unlock()
	s.mu.Lock()
	grant, ok := s.grants[body.Authorization]
	s.mu.Unlock()
	valid := ok && grant.Registration == body.Registration && reg.ID == body.Registration && grant.Key == body.Key && time.Now().Before(grant.Expires)
	writeJSON(w, 200, map[string]bool{"valid": valid})
}
func (s *Server) executorSocket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("device")
	s.mu.Lock()
	rt := s.devices[id]
	s.mu.Unlock()
	if rt == nil {
		fail(w, 409, "registration expired")
		return
	}
	rt.mu.Lock()
	reg := rt.reg
	rt.mu.Unlock()
	if reg.ID == "" || reg.ID != r.URL.Query().Get("registration") || !hmac.Equal([]byte(reg.Ticket), []byte(r.URL.Query().Get("ticket"))) {
		fail(w, 409, "registration expired")
		return
	}
	s.store.mu.Lock()
	d, exists := s.store.data.Devices[id]
	var group string
	if exists {
		group = d.Group
	}
	s.store.mu.Unlock()
	if !exists {
		fail(w, 401, "device revoked")
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{})
	if err != nil {
		return
	}
	identity, err := noise.NewIdentity()
	if err != nil {
		conn.CloseNow()
		return
	}
	grantToken := randomToken()
	s.mu.Lock()
	s.grants[grantToken] = struct {
		Registration string
		Key          noise.PublicKey
		Expires      time.Time
	}{reg.ID, identity.Public(), time.Now().Add(time.Minute)}
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.grants, grantToken); s.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	peer, err := relay.Open(ctx, conn, id, reg.ID, uuid(), grantToken, identity, reg.Key)
	cancel()
	if err != nil {
		s.audit.bindingEvent(group, id, "bind_handshake_failed")
		s.executorFailure(id, reg.ID, "handshake", "EXEC_HANDSHAKE_FAILED", err)
		s.publish(group, event{Type: "devices", DeviceID: id})
		slog.Warn("executor handshake failed", "device", id, "error", err)
		conn.CloseNow()
		return
	}
	rt.mu.Lock()
	sessionID := rt.sessionID
	rt.mu.Unlock()
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	var init struct {
		SessionID string          `json:"sessionId"`
		Info      json.RawMessage `json:"environmentInfo"`
	}
	var resume any
	if sessionID != "" {
		resume = sessionID
	}
	err = peer.Call(ctx, "initialize", map[string]any{"clientName": "agentteam", "resumeSessionId": resume}, &init)
	if err == nil {
		err = peer.Notify(ctx, "initialized", map[string]any{})
	}
	cancel()
	if err != nil {
		peer.Close()
		s.audit.bindingEvent(group, id, "bind_initialize_failed")
		s.executorFailure(id, reg.ID, "executor", "EXEC_INITIALIZE_FAILED", err)
		s.publish(group, event{Type: "devices", DeviceID: id})
		slog.Warn("executor initialize failed", "device", id, "error", err)
		return
	}
	rt.mu.Lock()
	if rt.reg.ID != reg.ID {
		rt.mu.Unlock()
		peer.Close()
		return
	}
	old := rt.peer
	rt.peer = peer
	rt.sessionID = init.SessionID
	rt.info = init.Info
	rt.health = deviceHealth{State: "online", ConnectedAt: time.Now().UTC(), LastResponseAt: time.Now().UTC(), CheckedAt: time.Now().UTC()}
	rt.mu.Unlock()
	if old != nil {
		old.Close()
	}
	s.audit.bindingEvent(group, id, "bind_online")
	s.autoDeviceInfo(id, init.Info)
	s.publish(group, event{Type: "devices", DeviceID: id})
	slog.Info("executor online", "device", id)
	historyCtx, stopHistory := context.WithCancel(s.lifetime)
	go s.syncConnectedHistory(historyCtx, group, id, peer)
	go func() {
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-peer.Done():
				return
			case <-tick.C:
				if rt.currentPeer() != peer {
					return
				}
				s.probeDevice(context.Background(), id)
				s.publish(group, event{Type: "devices", DeviceID: id})
			}
		}
	}()
	<-peer.Done()
	stopHistory()
	rt.mu.Lock()
	if rt.peer == peer {
		rt.peer = nil
		rt.health.State = "offline"
		rt.health.Stage = "executor"
		rt.health.Code = "EXEC_DISCONNECTED"
		rt.health.DisconnectedAt = time.Now().UTC()
	}
	rt.mu.Unlock()
	s.publish(group, event{Type: "devices", DeviceID: id})
	slog.Info("executor disconnected", "device", id)
}
func (s *Server) syncConnectedHistory(ctx context.Context, group, id string, peer *relay.Peer) {
	rt := s.runtime(id)
	tick := time.NewTicker(90 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil && rt.currentPeer() == peer {
		d, ok := s.device(group, id)
		if !ok {
			return
		}
		if rt.historyMu.TryLock() {
			scanCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
			_, _, err := s.scanDeviceHistory(scanCtx, d, defaultHistoryDays)
			cancel()
			rt.historyMu.Unlock()
			if err != nil && ctx.Err() == nil {
				slog.Debug("background history sync failed", "device", id, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) getApp(ctx context.Context, d Device) (*app, error) {
	rt := s.runtime(d.ID)
	rt.startMu.Lock()
	defer rt.startMu.Unlock()
	current, exists := s.device(d.Group, d.ID)
	if !exists || current.TokenHash != d.TokenHash {
		return nil, errors.New("终端已移除或连接凭据已重置")
	}
	if rt.currentPeer() == nil {
		return nil, errors.New("终端离线")
	}
	rt.mu.Lock()
	a := rt.app
	var environment executorEnvironmentInfo
	_ = json.Unmarshal(rt.info, &environment)
	rt.mu.Unlock()
	if a != nil {
		select {
		case <-a.done:
		default:
			return a, nil
		}
	}
	a, err := startApp(ctx, d, environment, rt.currentPeer, func(source *app, msg relay.Message) { s.appEvent(d, source, msg) })
	rt.mu.Lock()
	rt.sharedError = errors.Is(err, errSharedRuntimeUnavailable)
	rt.mu.Unlock()
	if err == nil {
		rt.mu.Lock()
		rt.app = a
		rt.mu.Unlock()
	}
	return a, err
}
func (s *Server) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = s.store.Flush()
			return
		case <-s.collaborationWake:
			s.dispatchCollaborations()
		case <-tick.C:
			s.dispatchCollaborations()
			s.views.prune()
			s.pruneImages(false)
			if err := s.audit.flush(false); err != nil {
				slog.Error("statistics persistence failed")
			}
			if err := s.store.Flush(); err != nil {
				slog.Error("state persistence failed", "error", err)
			}
			s.mu.Lock()
			now := time.Now()
			for k, v := range s.sessions {
				if now.After(v.Expires) {
					delete(s.sessions, k)
				}
			}
			for k, v := range s.grants {
				if now.After(v.Expires) {
					delete(s.grants, k)
				}
			}
			for k, ts := range s.attempts {
				if len(ts) == 0 || now.Sub(ts[len(ts)-1]) > time.Minute {
					delete(s.attempts, k)
				}
			}
			s.mu.Unlock()
			s.store.mu.Lock()
			for hash, session := range s.store.data.Sessions {
				if now.After(session.Expires) {
					delete(s.store.data.Sessions, hash)
					s.store.dirty = true
				}
			}
			s.store.mu.Unlock()
		}
	}
}
func (s *Server) Close() error {
	s.mu.Lock()
	s.closed = true
	s.cancel()
	s.mu.Unlock()
	s.mu.Lock()
	devices := make([]*runtimeDevice, 0, len(s.devices))
	for _, rt := range s.devices {
		devices = append(devices, rt)
	}
	s.mu.Unlock()
	for _, rt := range devices {
		rt.mu.Lock()
		p, a := rt.peer, rt.app
		rt.mu.Unlock()
		if a != nil {
			a.close()
		}
		if p != nil {
			p.Close()
		}
	}
	s.background.Wait()
	if s.views.redis != nil {
		_ = s.views.redis.Close()
	}
	defer s.store.records.db.Close()
	if err := s.audit.flush(true); err != nil {
		return err
	}
	return s.store.Flush()
}

func (s *Server) executorOrigin(r *http.Request) string {
	if local := connect.Origin(r); local != "" {
		return local
	}
	return s.cfg.ExecutorURL
}
func (s *Server) bindingOptions(w http.ResponseWriter, r *http.Request, _ browserSession) {
	endpoint := s.executorOrigin(r)
	u, _ := url.Parse(endpoint)
	method := "helper"
	switch {
	case connect.Origin(r) != "":
		method = "connected"
	case u.Scheme == "https":
		method = "https"
		if s.pairingCA(r) != "" {
			method = "ca"
		}
	case u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback():
		method = "loopback"
	}
	writeJSON(w, 200, map[string]string{"method": method, "endpoint": endpoint})
}

func (s *Server) pairingCA(r *http.Request) string {
	if connect.Origin(r) != "" {
		return ""
	}
	return s.cfg.PairingCA
}
