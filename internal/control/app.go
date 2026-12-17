package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"agentteam/internal/relay"
	"github.com/coder/websocket"
)

type app struct {
	roleScopes      map[string]*roleToolScope
	toolWorkers     int
	codexHome       string
	platformFamily  string
	ws              *websocket.Conn
	lastReadAt      time.Time
	readError       bool
	stopCode        string
	filteredHistory bool
	stream          *processSocket
	id              string
	peer            func() *relay.Peer
	onEvent         func(*app, relay.Message)
	writeMu         sync.Mutex
	mu              sync.Mutex
	next            uint64
	pending         map[string]chan relay.Message
	loaded          map[string]bool
	done            chan struct{}
	once            sync.Once
}

func fileURI(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	if len(path) > 1 && path[1] == ':' {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}
func startApp(ctx context.Context, d Device, environment executorEnvironmentInfo, peer func() *relay.Peer, event func(*app, relay.Message)) (*app, error) {
	if environment.OS == "windows" || strings.HasSuffix(strings.ToLower(d.CodexPath), ".exe") {
		probe, cancel := context.WithTimeout(ctx, 12*time.Second)
		// The bridge only needs a valid startup directory. Project paths may have moved.
		a, err := startAppTransport(probe, d, peer, event, true, environment.CWD)
		cancel()
		if err == nil {
			return a, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	probe, cancel := context.WithTimeout(ctx, 4*time.Second)
	a, err := startAppTransport(probe, d, peer, event, false, "")
	cancel()
	if err == nil {
		return a, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, fmt.Errorf("%w: 请退出桌面后通过共享启动脚本重新启动，再连接 AgentTeam。不会创建独立运行时。", errSharedRuntimeUnavailable)
}

var errSharedRuntimeUnavailable = errors.New("SHARED_RUNTIME_UNAVAILABLE")

func startAppTransport(ctx context.Context, d Device, peer func() *relay.Peer, event func(*app, relay.Message), windowsSocket bool, cwd string) (*app, error) {
	if cwd == "" {
		if len(d.Projects) == 0 {
			return nil, errors.New("执行器未上报工作目录，请在高级设置中填写项目路径")
		}
		cwd = fileURI(d.Projects[0].Path)
	}
	p := peer()
	if p == nil {
		return nil, errors.New("device offline")
	}
	env := map[string]string{}
	if d.CodexHome != "" {
		env["CODEX_HOME"] = d.CodexHome
	}
	a := &app{lastReadAt: time.Now().UTC(), id: "agentteam-" + uuid(), peer: peer, onEvent: event, pending: map[string]chan relay.Message{}, loaded: map[string]bool{}, done: make(chan struct{})}
	argv := []string{d.CodexPath, "app-server", "proxy"}
	if windowsSocket {
		argv = windowsSocketArgv()
		// Keep the embedded helper outside the Windows command-line size limit.
		env["AGENTTEAM_HISTORY_BRIDGE_SOURCE"] = historyBridgeSource
	}
	params := map[string]any{"processId": a.id, "argv": argv,
		"cwd": cwd, "env": env, "tty": false, "pipeStdin": true, "arg0": nil,
		"envPolicy": map[string]any{"inherit": "all", "ignoreDefaultExcludes": false, "exclude": []string{}, "set": map[string]string{}, "includeOnly": []string{}}}
	a.filteredHistory = windowsSocket
	a.stream = newProcessSocket(a)
	a.stream.watch(p)
	if err := p.Call(ctx, "process/start", params, nil); err != nil {
		a.close()
		return nil, err
	}
	{
		stream := a.stream
		client := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return stream, nil }}}
		var err error
		a.ws, _, err = websocket.Dial(ctx, "ws://localhost/rpc", &websocket.DialOptions{HTTPClient: client})
		if err != nil {
			a.stop()
			return nil, err
		}
		a.ws.SetReadLimit(64 * 1024 * 1024)
	}
	go a.read()
	raw, err := a.call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "agentteam", "title": "AgentTeam", "version": Version},
		"capabilities": map[string]any{"experimentalApi": true, "requiredHumanApproval": true}})
	if err != nil {
		a.stop()
		return nil, err
	}
	var host struct {
		CodexHome      string `json:"codexHome"`
		PlatformFamily string `json:"platformFamily"`
	}
	if json.Unmarshal(raw, &host) == nil {
		a.codexHome, a.platformFamily = host.CodexHome, host.PlatformFamily
	}
	if err = a.write(ctx, relay.Message{Method: "initialized", Params: json.RawMessage(`{}`)}); err != nil {
		a.stop()
		return nil, err
	}
	return a, nil
}
func (a *app) close() {
	a.once.Do(func() { close(a.done) })
	if a.stream != nil {
		a.stream.unwatch()
	}
	if a.ws != nil {
		_ = a.ws.CloseNow()
	}
}
func (a *app) stop() {
	a.close()
	if p := a.peer(); p != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = p.Call(ctx, "process/terminate", map[string]string{"processId": a.id}, nil)
	}
}
func (a *app) write(ctx context.Context, msg relay.Message) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	select {
	case <-a.done:
		return errors.New("app-server stopped")
	default:
	}
	p := a.peer()
	if p == nil {
		return errors.New("device offline")
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if a.ws == nil {
		return errors.New("shared runtime is not connected")
	}
	if a.stream == nil {
		return a.ws.Write(ctx, websocket.MessageText, b)
	}
	a.stream.beginMessage(p)
	err = a.ws.Write(ctx, websocket.MessageText, b)
	flushErr := a.stream.endMessage(ctx, err == nil)
	if err == nil {
		err = flushErr
	}
	if err != nil {
		a.close()
	}
	return err
}

func (a *app) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	b, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.next++
	id := fmt.Sprintf("%d", a.next)
	ch := make(chan relay.Message, 1)
	a.pending[id] = ch
	a.mu.Unlock()
	defer func() { a.mu.Lock(); delete(a.pending, id); a.mu.Unlock() }()
	if err = a.write(ctx, relay.Message{ID: json.RawMessage(id), Method: method, Params: b}); err != nil {
		return nil, err
	}
	select {
	case msg := <-ch:
		if msg.Error != nil {
			return nil, msg.Error
		}
		return msg.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-a.done:
		return nil, a.stoppedError()
	}
}
func (a *app) stoppedError() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopCode != "" {
		return fmt.Errorf("app-server stopped (%s)", a.stopCode)
	}
	return errors.New("app-server stopped")
}
func (a *app) read() {
	defer func() {
		a.close()
		a.onEvent(a, relay.Message{Method: "agentteam/appStopped", Params: json.RawMessage(`{}`)})
	}()
	if a.ws == nil {
		return
	}
	for {
		_, b, err := a.ws.Read(context.Background())
		if err != nil {
			a.mu.Lock()
			if a.stopCode == "" {
				a.stopCode = "APP_STREAM_READ_FAILED"
				if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
					a.stopCode = "APP_STREAM_TIMEOUT"
				}
				if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
					a.stopCode = "APP_STREAM_CLOSED"
				}
				if websocket.CloseStatus(err) == websocket.StatusMessageTooBig {
					a.stopCode = "APP_MESSAGE_TOO_LARGE"
				}
			}
			a.mu.Unlock()
			return
		}
		a.mu.Lock()
		a.lastReadAt = time.Now().UTC()
		a.readError = false
		a.mu.Unlock()
		var msg relay.Message
		if json.Unmarshal(b, &msg) != nil {
			a.mu.Lock()
			a.stopCode = "APP_INVALID_JSON"
			a.mu.Unlock()
			return
		}
		a.dispatch(msg)
	}
}

func (a *app) dispatch(msg relay.Message) {
	if len(msg.ID) > 0 && msg.Method == "" {
		a.mu.Lock()
		ch := a.pending[string(msg.ID)]
		a.mu.Unlock()
		if ch != nil {
			select {
			case ch <- msg:
			default:
			}
		}
	} else {
		a.onEvent(a, msg)
	}
}
