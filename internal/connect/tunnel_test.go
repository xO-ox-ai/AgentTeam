package connect

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDeploymentCertificateAndLoopback(t *testing.T) {
	cert, public, err := Identity(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	_, again, err := Identity(bytes.Repeat([]byte{1}, 32))
	if err != nil || !bytes.Equal(public, again) {
		t.Fatal("identity changed across restarts")
	}
	_, other, err := Identity(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(Handler(cert, http.NotFoundHandler(), context.Background()))
	defer upstream.Close()
	trust, err := Trust(other)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if c, err := Dial(ctx, upstream.URL, trust); err == nil {
		c.Close()
		t.Fatal("different deployment accepted")
	}
	for _, host := range []string{"example.org:18281", "127.0.0.1.attacker.invalid:18281", "192.168.1.10:18281", "127.0.0.1:0", "127.0.0.1:65536"} {
		if localOrigin(host) != "" {
			t.Fatal(host)
		}
	}
}
