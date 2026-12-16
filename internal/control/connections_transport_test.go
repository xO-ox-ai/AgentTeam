package control

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestConnectionWebDAVOnlySelectedFolder(t *testing.T) {
	var writes atomic.Int32
	endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		if u != "user" || p != "temporary-app-password" {
			t.Error("authentication lost")
		}
		switch r.Method {
		case "PROPFIND":
			if r.URL.Path != "/fixture/" || r.Header.Get("Depth") != "1" {
				t.Error("wrong scope")
			}
			w.WriteHeader(207)
			io.WriteString(w, `<multistatus xmlns="DAV:"><response><href>/fixture/report.txt</href></response><response><href>/other/hidden</href></response></multistatus>`)
		case "PUT":
			content, _ := io.ReadAll(r.Body)
			if r.URL.Path != "/fixture/delivery-"+strings.Repeat("a", 32)+".txt" || r.Header.Get("If-None-Match") != "*" || string(content) != "approved" {
				t.Error("unscoped write")
			}
			if writes.Add(1) > 1 {
				w.WriteHeader(412)
				return
			}
			w.WriteHeader(201)
		default:
			t.Error("unexpected method")
		}
	}))
	defer endpoint.Close()
	file := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: endpoint.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTTEAM_CONNECTION_CA_FILE", file)
	in := connectionInput{connectionTarget: connectionTarget{Kind: "webdav", Host: "127.0.0.1", Scope: "/fixture", Username: "user"}, Secret: "temporary-app-password", Name: "Drive"}
	if !in.normalize() {
		t.Fatal("invalid fixture")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	addr := endpoint.Listener.Addr().String()
	rows, err := runConnection(ctx, addr, in, nil)
	if err != nil || len(rows) != 1 || rows[0] != "report.txt" {
		t.Fatal("scoped read failed", rows, err)
	}
	out := &connectionDelivery{Key: strings.Repeat("a", 32), Text: "approved"}
	if _, err = runConnection(ctx, addr, in, out); err == nil || writes.Load() != 0 {
		t.Fatal("read-only access wrote")
	}
	*in.ReadOnly = false
	if _, err = runConnection(ctx, addr, in, out); err != nil || writes.Load() != 1 {
		t.Fatal("approved creation failed")
	}
	if _, err = runConnection(ctx, addr, in, out); err == nil || writes.Load() != 2 {
		t.Fatal("overwrite accepted")
	}
}

func TestConnectionSSHChecksIdentityBeforeLogin(t *testing.T) {
	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.MarshalPrivateKeyWithPassphrase(privateKey, "fixture", []byte("fixture-only"))
	if err != nil {
		t.Fatal(err)
	}
	var passwordLogins atomic.Int32
	config := &ssh.ServerConfig{
		PasswordCallback: func(meta ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			passwordLogins.Add(1)
			if meta.User() == "reports" && string(p) == "temporary-fixture" {
				return nil, nil
			}
			return nil, errConnection
		},
		PublicKeyCallback: func(meta ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			expected, _ := ssh.NewPublicKey(privateKey.Public())
			if meta.User() == "reports" && ssh.FingerprintSHA256(k) == ssh.FingerprintSHA256(expected) {
				return nil, nil
			}
			return nil, errConnection
		},
	}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fs := sftp.InMemHandler()
		for _, dir := range []string{"/srv", "/srv/reports"} {
			if err := fs.FileCmd.Filecmd(sftp.NewRequest("Mkdir", dir)); err != nil {
				t.Error(err)
				return
			}
		}
		for range 5 {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			raw.SetDeadline(time.Now().Add(5 * time.Second))
			conn, channels, requests, err := ssh.NewServerConn(raw, config)
			if err != nil {
				raw.Close()
				continue
			}
			go ssh.DiscardRequests(requests)
			ch, ok := <-channels
			if !ok {
				conn.Close()
				continue
			}
			c, r, err := ch.Accept()
			if err != nil {
				conn.Close()
				continue
			}
			req := <-r
			if req != nil && req.Type == "subsystem" {
				var sub struct{ Name string }
				if ssh.Unmarshal(req.Payload, &sub) != nil || sub.Name != "sftp" {
					t.Error("unexpected SSH subsystem")
					conn.Close()
					return
				}
				req.Reply(true, nil)
				srv := sftp.NewRequestServer(c, fs)
				if err := srv.Serve(); err != nil && err != io.EOF {
					t.Error(err)
				}
				srv.Close()
				conn.Close()
				continue
			}
			var command struct{ Command string }
			if req == nil || req.Type != "exec" || ssh.Unmarshal(req.Payload, &command) != nil || !strings.Contains(command.Command, "nice -n 10") ||
				!strings.Contains(command.Command, "timeout 3") || !strings.HasSuffix(command.Command, "df -Pk '/srv/reports'") {
				t.Error("unbounded SSH operation")
				conn.Close()
				return
			}
			req.Reply(true, nil)
			io.WriteString(c, "Linux fixture\n/srv/reports 4%")
			c.SendRequest("exit-status", false, ssh.Marshal(struct{ Exit uint32 }{0}))
			c.Close()
			conn.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	in := connectionInput{connectionTarget: connectionTarget{Kind: "ssh", Host: "server.example.org", Username: "reports", Scope: "/srv/reports", Fingerprint: "SHA256:" + strings.Repeat("a", 43)}, Name: "Fixture", Secret: "temporary-fixture"}
	if !in.normalize() {
		t.Fatal("invalid fixture")
	}
	addr := listener.Addr().String()
	if _, err = runConnection(ctx, addr, in, nil); err == nil || passwordLogins.Load() != 0 {
		t.Fatal("password disclosed to host before pinning")
	}
	in.Fingerprint = ssh.FingerprintSHA256(signer.PublicKey())
	if rows, err := runConnection(ctx, addr, in, nil); err != nil || len(rows) != 2 || passwordLogins.Load() != 1 {
		t.Fatal("password login or probe failed", err)
	}
	in.Auth, in.Secret, in.Passphrase = "key", string(pem.EncodeToMemory(key)), "fixture-only"
	if rows, err := runConnection(ctx, addr, in, nil); err != nil || len(rows) != 2 || passwordLogins.Load() != 1 {
		t.Fatal("encrypted private key login failed", err)
	}
	*in.ReadOnly = false
	out := &connectionDelivery{Key: strings.Repeat("a", 32), Text: "approved text"}
	if _, err := runConnection(ctx, addr, in, out); err != nil {
		t.Fatal("SFTP could not create a new delivery", err)
	}
	if _, err := runConnection(ctx, addr, in, out); err == nil {
		t.Fatal("SFTP replaced an existing delivery")
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("SSH fixture timed out")
	}
}
