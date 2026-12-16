package control

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var errConnection = errors.New("connection operation failed")

// Resolve exactly once and dial a pinned address. TLS still verifies the
// user's host. No redirect, proxy, link-local or metadata endpoint is allowed.
func permittedConnectionIP(ip netip.Addr, cidrs string) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.Zone() != "" {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "168.63.129.16/32", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "::/96", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2001:db8::/32", "2002::/16"} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	if strings.TrimSpace(cidrs) == "" {
		return !ip.IsPrivate()
	}
	allowed := false
	for _, value := range strings.Split(cidrs, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err != nil {
			return false
		}
		allowed = allowed || p.Contains(ip)
	}
	return allowed
}

func connectionAddress(ctx context.Context, in connectionInput) (string, connectionProblem) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", in.Host)
	if err != nil || len(addresses) == 0 {
		return "", unavailableConnection
	}
	cidrs := os.Getenv("AGENTTEAM_CONNECTION_CIDRS")
	for _, ip := range addresses {
		if !permittedConnectionIP(ip, cidrs) {
			return "", blockedConnection
		}
	}
	return net.JoinHostPort(addresses[0].Unmap().String(), strconv.Itoa(in.Port)), ""
}

// The absolute deadline also covers SSH handshake, SFTP and driver calls
// that do not themselves take a context.
type pinnedConnection struct {
	ctx     context.Context
	address string
}

func (d pinnedConnection) Dial(_, _ string) (net.Conn, error) { return d.open() }
func (d pinnedConnection) DialTimeout(_, _ string, _ time.Duration) (net.Conn, error) {
	return d.open()
}
func (d pinnedConnection) DialContext(_ context.Context, _, _ string) (net.Conn, error) {
	return d.open()
}
func (d pinnedConnection) open() (net.Conn, error) {
	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(d.ctx, "tcp", d.address)
	if err != nil {
		return nil, err
	}
	if deadline, ok := d.ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	context.AfterFunc(d.ctx, func() { _ = conn.Close() })
	return conn, nil
}

func runConnection(ctx context.Context, address string, in connectionInput, out *connectionDelivery) ([]string, error) {
	if out != nil && (in.ReadOnly == nil || *in.ReadOnly) {
		return nil, errConnection
	}
	dial := pinnedConnection{ctx, address}
	switch in.Kind {
	case "webdav":
		return webDAVConnection(ctx, dial, in, out)
	case "ssh":
		return sshConnection(dial, in, out)
	case "postgres", "mysql":
		return databaseConnection(ctx, dial, in, out)
	}
	return nil, errConnection
}

func connectionItems(in connectionInput, items []string) []string {
	result := []string{}
	left := connectionByteLimit
	for _, item := range items {
		for _, secret := range []string{in.Secret, in.Passphrase, base64.StdEncoding.EncodeToString([]byte(in.Username + ":" + in.Secret))} {
			if secret != "" {
				item = strings.ReplaceAll(item, secret, "[redacted]")
			}
		}
		if strings.Contains(item, "PRIVATE KEY-----") {
			continue
		}
		item = trimCollaborationText(strings.ToValidUTF8(item, ""), min(384, left))
		if item == "" {
			continue
		}
		result = append(result, item)
		left -= len(item)
		if len(result) >= connectionRowLimit || left == 0 {
			break
		}
	}
	return result
}

func sshConnection(dial pinnedConnection, in connectionInput, out *connectionDelivery) ([]string, error) {
	var method ssh.AuthMethod
	if in.Auth == "key" {
		var signer ssh.Signer
		var err error
		if in.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(in.Secret), []byte(in.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(in.Secret))
		}
		if err != nil {
			return nil, errConnection
		}
		method = ssh.PublicKeys(signer)
	} else {
		method = ssh.Password(in.Secret)
	}
	cfg := &ssh.ClientConfig{User: in.Username, Auth: []ssh.AuthMethod{method},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if subtle.ConstantTimeCompare([]byte(ssh.FingerprintSHA256(key)), []byte(in.Fingerprint)) != 1 {
				return errConnection
			}
			return nil
		}}
	raw, err := dial.open()
	if err != nil {
		return nil, errConnection
	}
	defer raw.Close()
	conn, channels, reqs, err := ssh.NewClientConn(raw, dial.address, cfg)
	if err != nil {
		return nil, errConnection
	}
	client := ssh.NewClient(conn, channels, reqs)
	defer client.Close()
	if out != nil {
		sc, err := sftp.NewClient(client, sftp.UseConcurrentWrites(false))
		if err != nil {
			return nil, errConnection
		}
		defer sc.Close()
		file, err := sc.OpenFile(path.Join(in.Scope, "delivery-"+out.Key+".txt"), os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if err != nil {
			return nil, errConnection
		}
		_, err = io.WriteString(file, out.Text)
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			return nil, errConnection
		}
		return nil, nil
	}
	session, err := client.NewSession()
	if err != nil {
		return nil, errConnection
	}
	defer session.Close()
	stdout, err := session.StdoutPipe()
	if err != nil {
		return nil, errConnection
	}
	// Only fixed, bounded probes. The stored path is a single quoted operand.
	scope := "'" + strings.ReplaceAll(in.Scope, "'", "'\\''") + "'"
	cmd := "LC_ALL=C; export LC_ALL; run(){ if command -v nice >/dev/null; then set -- nice -n 10 \"$@\"; fi; if command -v timeout >/dev/null; then set -- timeout 3 \"$@\"; fi; \"$@\"; }; run uname -srm && run uptime && run df -Pk " + scope
	if session.Start(cmd) != nil {
		return nil, errConnection
	}
	rawResult, err := io.ReadAll(io.LimitReader(stdout, connectionByteLimit+1))
	if err != nil || len(rawResult) > connectionByteLimit || session.Wait() != nil {
		return nil, errConnection
	}
	return strings.Split(string(rawResult), "\n"), nil
}

// Optional administrator-supplied roots for internal services. The path is
// never accepted from the browser. Keep hostname checks enabled.
func connectionTLS(host string) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
	if file := os.Getenv("AGENTTEAM_CONNECTION_CA_FILE"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, errConnection
		}
		cfg.RootCAs = x509.NewCertPool()
		if !cfg.RootCAs.AppendCertsFromPEM(data) {
			return nil, errConnection
		}
	}
	return cfg, nil
}

func webDAVConnection(ctx context.Context, dial pinnedConnection, in connectionInput, out *connectionDelivery) ([]string, error) {
	cfg, err := connectionTLS(in.Host)
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{DialContext: dial.DialContext, DisableKeepAlives: true, DisableCompression: true,
		TLSClientConfig:     cfg,
		TLSHandshakeTimeout: 3 * time.Second, ResponseHeaderTimeout: 4 * time.Second, MaxResponseHeaderBytes: 16384}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: connectionTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	target := url.URL{Scheme: "https", Host: net.JoinHostPort(in.Host, strconv.Itoa(in.Port)), Path: in.Scope + "/"}
	method, body := "PROPFIND", `<?xml version="1.0"?><propfind xmlns="DAV:"><prop><displayname/><resourcetype/></prop></propfind>`
	if out != nil {
		method, body = "PUT", out.Text
		target.Path += "delivery-" + out.Key + ".txt"
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), strings.NewReader(body))
	if err != nil {
		return nil, errConnection
	}
	req.SetBasicAuth(in.Username, in.Secret)
	if out == nil {
		req.Header.Set("Depth", "1")
		req.Header.Set("Content-Type", "application/xml")
	} else {
		req.Header.Set("If-None-Match", "*")
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errConnection
	}
	defer resp.Body.Close()
	if out != nil {
		if resp.StatusCode != http.StatusCreated {
			return nil, errConnection
		}
		return nil, nil
	}
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, errConnection
	}
	return webDAVNames(resp.Body, in.Scope)
}

func webDAVNames(body io.Reader, scope string) ([]string, error) {
	decoder := xml.NewDecoder(io.LimitReader(body, 128*1024))
	var items []string
	seen := false
	for {
		tok, err := decoder.Token()
		if err == io.EOF && seen {
			return items, nil
		}
		if err != nil {
			return nil, errConnection
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Space != "DAV:" {
			continue
		}
		if start.Name.Local == "multistatus" {
			seen = true
		}
		if start.Name.Local != "href" {
			continue
		}
		var href string
		if decoder.DecodeElement(&href, &start) != nil {
			return nil, errConnection
		}
		u, err := url.Parse(href)
		if err != nil {
			continue
		}
		name := path.Clean(u.Path)
		if name != scope && path.Dir(name) == scope {
			items = append(items, path.Base(name))
			if len(items) >= connectionRowLimit {
				return items, nil
			}
		}
	}
}
