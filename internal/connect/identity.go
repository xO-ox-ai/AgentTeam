package connect

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"time"
)

// Each deployment's data volume already contains a random 256-bit secret.
// Domain separation gives the helper a stable, deployment-specific identity.
func Identity(secret []byte) (tls.Certificate, []byte, error) {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("local connection helper / tls identity / v1"))
	key := ed25519.NewKeyFromSeed(mac.Sum(nil))
	pub := key.Public().(ed25519.PublicKey)
	serial := new(big.Int).SetBytes(pub[:16])
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: ServerName}, DNSNames: []string{ServerName}, NotBefore: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2055, 1, 1, 0, 0, 0, 0, time.UTC), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}
func Trust(public []byte) (*tls.Config, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(public) {
		return nil, errors.New("invalid connect-root.pem / 助手证书无效")
	}
	return &tls.Config{RootCAs: pool, ServerName: ServerName, MinVersion: tls.VersionTLS13}, nil
}
