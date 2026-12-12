// Package noise implements the initiator for Codex's noise_hybrid_ik_v1.
// The wire contract is pinned in docs/protocol.md. Cryptographic primitives
// come from Go's standard library; no plaintext executor fallback is allowed.
package noise

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const Suite = "Noise_hybridIK_X25519+MLKEM768_AESGCM_SHA256"
const Profile = "noise_hybrid_ik_v1"

type PublicKey struct {
	Suite  string `json:"suite"`
	X25519 string `json:"x25519_public_key"`
	MLKEM  string `json:"mlkem768_public_key"`
}

func (p PublicKey) Decode() (*ecdh.PublicKey, *mlkem.EncapsulationKey768, error) {
	if p.Suite != Suite {
		return nil, nil, errors.New("unsupported Noise suite")
	}
	x, err := base64.StdEncoding.DecodeString(p.X25519)
	if err != nil {
		return nil, nil, err
	}
	dh, err := ecdh.X25519().NewPublicKey(x)
	if err != nil {
		return nil, nil, err
	}
	k, err := base64.StdEncoding.DecodeString(p.MLKEM)
	if err != nil {
		return nil, nil, err
	}
	kem, err := mlkem.NewEncapsulationKey768(k)
	return dh, kem, err
}

type Identity struct {
	dh  *ecdh.PrivateKey
	kem *mlkem.DecapsulationKey768
}

func NewIdentity() (*Identity, error) {
	dh, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	kem, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, err
	}
	return &Identity{dh, kem}, nil
}
func (i *Identity) Public() PublicKey {
	return PublicKey{Suite, base64.StdEncoding.EncodeToString(i.dh.PublicKey().Bytes()), base64.StdEncoding.EncodeToString(i.kem.EncapsulationKey().Bytes())}
}
func Prologue(environment, registration, stream string) []byte {
	var result []byte
	for _, s := range []string{"codex-exec-server-relay-noise/v1", environment, registration, stream} {
		result = binary.BigEndian.AppendUint64(result, uint64(len(s)))
		result = append(result, []byte(s)...)
	}
	return result
}

type symmetric struct {
	h, ck [32]byte
	c     *Cipher
}

func newSymmetric(prologue []byte, remote PublicKey) (*symmetric, error) {
	dh, kem, err := remote.Decode()
	if err != nil {
		return nil, err
	}
	// Codex's registry suite tag says X25519, but clatter's DH component name
	// in the actual Noise transcript is "25519". These names are not aliases.
	h := sha256.Sum256([]byte("Noise_hybridIK_25519+MLKEM768_AESGCM_SHA256"))
	s := &symmetric{h: h, ck: h}
	s.hash(prologue)
	s.hash(dh.Bytes())
	s.hash(kem.Bytes())
	return s, nil
}
func (s *symmetric) hash(b []byte) {
	h := sha256.New()
	h.Write(s.h[:])
	h.Write(b)
	copy(s.h[:], h.Sum(nil))
}
func mac(key, data []byte) []byte { m := hmac.New(sha256.New, key); m.Write(data); return m.Sum(nil) }
func derive(ck, ikm []byte, n int) [][]byte {
	prk := mac(ck, ikm)
	out := make([][]byte, 0, n)
	var prev []byte
	for i := 1; i <= n; i++ {
		prev = mac(prk, append(append([]byte{}, prev...), byte(i)))
		out = append(out, prev)
	}
	return out
}
func (s *symmetric) mix(ikm []byte, hash bool) {
	n := 2
	if hash {
		n = 3
	}
	v := derive(s.ck[:], ikm, n)
	copy(s.ck[:], v[0])
	if hash {
		s.hash(v[1])
	}
	s.c = newCipher(v[n-1])
}
func (s *symmetric) encrypt(p []byte) ([]byte, error) {
	out := append([]byte{}, p...)
	var err error
	if s.c != nil {
		out, err = s.c.Seal(p, s.h[:])
		if err != nil {
			return nil, err
		}
	}
	s.hash(out)
	return out, nil
}
func (s *symmetric) decrypt(p []byte) ([]byte, error) {
	out := append([]byte{}, p...)
	var err error
	if s.c != nil {
		out, err = s.c.Open(p, s.h[:])
		if err != nil {
			return nil, err
		}
	}
	s.hash(p)
	return out, nil
}

type Handshake struct {
	s         *symmetric
	identity  *Identity
	ephemeral *Identity
	finished  bool
}

func Start(identity *Identity, remote PublicKey, prologue, payload []byte) (*Handshake, []byte, error) {
	if len(payload) > 4096 {
		return nil, nil, errors.New("authorization too large")
	}
	s, err := newSymmetric(prologue, remote)
	if err != nil {
		return nil, nil, err
	}
	remoteDH, remoteKEM, _ := remote.Decode()
	ep, err := NewIdentity()
	if err != nil {
		return nil, nil, err
	}
	// -> skem, e, es, s, ss, payload. Static DH and KEM keys are separate fields.
	shared, ct := remoteKEM.Encapsulate()
	out, err := s.encrypt(ct)
	if err != nil {
		return nil, nil, err
	}
	s.mix(shared, true)
	e := ep.dh.PublicKey().Bytes()
	s.hash(e)
	out = append(out, e...)
	ek := ep.kem.EncapsulationKey().Bytes()
	s.hash(ek)
	out = append(out, ek...)
	shared, err = ep.dh.ECDH(remoteDH)
	if err != nil {
		return nil, nil, err
	}
	s.mix(shared, false)
	x, err := s.encrypt(identity.dh.PublicKey().Bytes())
	if err != nil {
		return nil, nil, err
	}
	out = append(out, x...)
	k, err := s.encrypt(identity.kem.EncapsulationKey().Bytes())
	if err != nil {
		return nil, nil, err
	}
	out = append(out, k...)
	shared, err = identity.dh.ECDH(remoteDH)
	if err != nil {
		return nil, nil, err
	}
	s.mix(shared, false)
	p, err := s.encrypt(payload)
	if err != nil {
		return nil, nil, err
	}
	out = append(out, p...)
	return &Handshake{s: s, identity: identity, ephemeral: ep}, out, nil
}

type Transport struct{ Send, Receive *Cipher }

func (h *Handshake) Finish(response []byte) (*Transport, error) {
	if h.finished {
		return nil, errors.New("handshake already consumed")
	}
	h.finished = true
	// <- ekem, skem, e, ee, se, payload.
	const minLen = 1088 + 1104 + 32 + 1184 + 16
	if len(response) < minLen || len(response) > 65535 {
		return nil, errors.New("invalid handshake response length")
	}
	s := h.s
	offset := 0
	take := func(n int) []byte { p := response[offset : offset+n]; offset += n; return p }
	ct := take(1088)
	shared, err := h.ephemeral.kem.Decapsulate(ct)
	if err != nil {
		return nil, err
	}
	s.hash(ct)
	s.mix(shared, false)
	ct, err = s.decrypt(take(1104))
	if err != nil {
		return nil, fmt.Errorf("static KEM ciphertext: %w", err)
	}
	shared, err = h.identity.kem.Decapsulate(ct)
	if err != nil {
		return nil, err
	}
	s.mix(shared, true)
	reBytes := take(32)
	s.hash(reBytes)
	re, err := ecdh.X25519().NewPublicKey(reBytes)
	if err != nil {
		return nil, err
	}
	s.hash(take(1184))
	shared, err = h.ephemeral.dh.ECDH(re)
	if err != nil {
		return nil, err
	}
	s.mix(shared, false)
	shared, err = h.identity.dh.ECDH(re)
	if err != nil {
		return nil, err
	}
	s.mix(shared, false)
	payload, err := s.decrypt(response[offset:])
	if err != nil {
		return nil, fmt.Errorf("handshake authentication: %w", err)
	}
	if len(payload) != 0 {
		return nil, errors.New("executor rejected Noise authorization")
	}
	keys := derive(s.ck[:], nil, 2)
	return &Transport{newCipher(keys[0]), newCipher(keys[1])}, nil
}

type Cipher struct {
	aead  cipher.AEAD
	nonce uint64
}

func newCipher(k []byte) *Cipher {
	block, err := aes.NewCipher(k)
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return &Cipher{aead: aead}
}
func (c *Cipher) next() ([]byte, error) {
	if c.nonce == math.MaxUint64 {
		return nil, errors.New("Noise nonce exhausted")
	}
	var n [12]byte
	binary.BigEndian.PutUint64(n[4:], c.nonce)
	c.nonce++
	return n[:], nil
}
func (c *Cipher) Seal(p, ad []byte) ([]byte, error) {
	if len(p) > 65519 {
		return nil, errors.New("Noise record too large")
	}
	n, err := c.next()
	if err != nil {
		return nil, err
	}
	return c.aead.Seal(nil, n, p, ad), nil
}
func (c *Cipher) Open(p, ad []byte) ([]byte, error) {
	if len(p) > 65535 || len(p) < 16 {
		return nil, errors.New("invalid Noise record")
	}
	n, err := c.next()
	if err != nil {
		return nil, err
	}
	return c.aead.Open(nil, n, p, ad)
}
