// Package connect carries authenticated TLS through a deployment's existing WebSocket port.
package connect

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const Path = "/connect/tunnel"
const ServerName = "device-helper.internal"

type localOriginKey struct{}

func Origin(r *http.Request) string {
	origin, _ := r.Context().Value(localOriginKey{}).(string)
	return origin
}

// The request Host must still match the helper's numeric loopback listener.
// In particular, a DNS name resolving to loopback does not qualify.
func localOrigin(host string) string {
	ip, port, err := net.SplitHostPort(host)
	n, e := strconv.Atoi(port)
	if err != nil || e != nil || ip != "127.0.0.1" || n < 1024 || n > 65535 || strconv.Itoa(n) != port {
		return ""
	}
	return "http://" + host
}

type singleListener struct {
	net.Conn
	accepted bool
	done     chan struct{}
	once     sync.Once
}

func (l *singleListener) Accept() (net.Conn, error) {
	if !l.accepted {
		l.accepted = true
		return l, nil
	}
	<-l.done
	return nil, net.ErrClosed
}
func (l *singleListener) Addr() net.Addr { return l.LocalAddr() }
func (l *singleListener) Close() error {
	l.once.Do(func() { l.Conn.Close(); close(l.done) })
	return nil
}

func Handler(cert tls.Certificate, app http.Handler, lifetime context.Context) http.HandlerFunc {
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	slots := make(chan struct{}, 128)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "Forbidden", 403)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			http.Error(w, "Busy", 503)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		conn := tls.Server(websocket.NetConn(lifetime, ws, websocket.MessageBinary), cfg)
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		err = conn.HandshakeContext(ctx)
		cancel()
		if err != nil {
			return
		}
		// net/http briefly interrupts a background read when hijacking a WebSocket.
		// Keep those deadlines local to the HTTP stream; a TLS record read cannot be resumed after a timeout.
		appSide, tunnelSide := net.Pipe()
		go Forward(tunnelSide, conn)
		listener := &singleListener{Conn: appSide, done: make(chan struct{})}
		defer listener.Close()
		inner := &http.Server{ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 32768, Handler: http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
			origin := localOrigin(req.Host)
			if origin == "" || req.URL.Path == Path || strings.HasPrefix(req.URL.Path, "/bridge/") || strings.HasPrefix(req.URL.Path, "/h3d/") || (req.Header.Get("Origin") != "" && req.Header.Get("Origin") != origin) || req.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(rw, "Forbidden", 403)
				return
			}
			req.RemoteAddr = r.RemoteAddr
			app.ServeHTTP(rw, req.WithContext(context.WithValue(req.Context(), localOriginKey{}, origin)))
		})}
		_ = inner.Serve(listener)
	}
}

func Dial(ctx context.Context, endpoint string, cfg *tls.Config) (net.Conn, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("invalid server address / 服务地址无效")
	}
	u.Scheme = map[string]string{"http": "ws", "https": "wss"}[u.Scheme]
	u.Path = Path
	ws, _, err := websocket.Dial(ctx, u.String(), &websocket.DialOptions{HTTPClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}})
	if err != nil {
		return nil, err
	}
	conn := tls.Client(websocket.NetConn(context.Background(), ws, websocket.MessageBinary), cfg)
	if err := conn.HandshakeContext(ctx); err != nil {
		ws.CloseNow()
		return nil, err
	}
	return conn, nil
}

// Forward copies a single loopback connection. Each new connection verifies the server afresh.
func Forward(local, remote net.Conn) {
	defer local.Close()
	defer remote.Close()
	done := make(chan struct{})
	go func() { io.Copy(remote, local); remote.Close(); close(done) }()
	io.Copy(local, remote)
	local.Close()
	<-done
}
