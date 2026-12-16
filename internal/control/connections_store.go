package control

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Sealed records contain both the target and its credential. Authentication
// binds each ciphertext to this installation, owner and immutable record ID.
func (s *Store) connectionCipher() (cipher.AEAD, error) {
	k := hmac.New(sha256.New, s.secret)
	k.Write([]byte("agentteam/connection-library/v1"))
	block, err := aes.NewCipher(k.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s *Store) sealConnection(owner, id string, in connectionInput) (string, error) {
	aead, err := s.connectionCipher()
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	data := aead.Seal(nil, nil, raw, []byte(owner+"\x00"+id))
	return base64.RawStdEncoding.EncodeToString(data), nil
}

func (s *Store) openConnection(owner, id, sealed string) (connectionInput, error) {
	var in connectionInput
	aead, err := s.connectionCipher()
	if err != nil {
		return in, err
	}
	data, err := base64.RawStdEncoding.DecodeString(sealed)
	if err != nil {
		return in, err
	}
	raw, err := aead.Open(nil, nil, data, []byte(owner+"\x00"+id))
	if err != nil {
		return in, err
	}
	if json.Unmarshal(raw, &in) != nil || in.Secret == "" || in.Version < 1 || !in.normalize() {
		return connectionInput{}, errors.New("invalid connection record")
	}
	return in, nil
}

func (in connectionInput) view(id string) connectionView {
	return connectionView{connectionTarget: in.connectionTarget, ID: id, Name: in.Name, ReadOnly: in.ReadOnly == nil || *in.ReadOnly, Version: in.Version}
}

func (s *Store) modifyConnectionsLocked(owner, action string, cmd connectionCommand) (connectionResult, connectionProblem) {
	var result connectionResult
	records := s.data.Connections[owner]
	if action == "list" {
		for id, sealed := range records {
			in, err := s.openConnection(owner, id, sealed)
			if err != nil {
				return result, unavailableConnection
			}
			result.Connections = append(result.Connections, in.view(id))
		}
		slices.SortFunc(result.Connections, func(a, b connectionView) int { return strings.Compare(a.Name, b.Name) })
		return result, ""
	}
	id := cmd.ID
	if action == "create" {
		if len(records) >= connectionLimit {
			return result, busyConnection
		}
		id = uuid()
	} else if records[id] == "" {
		return result, missingConnection
	}
	next := maps.Clone(records)
	if next == nil {
		next = make(map[string]string)
	}
	if action == "delete" {
		delete(next, id)
	} else {
		if cmd.Input == nil || (action != "create" && action != "update") {
			return result, invalidConnection
		}
		in := *cmd.Input
		if action == "update" {
			old, err := s.openConnection(owner, id, records[id])
			if err != nil {
				return result, unavailableConnection
			}
			if old.Version != in.Version {
				return result, staleConnection
			}
			// Changing the endpoint or scope requires a new grant. Never
			// allow a retained password to be redirected to another server.
			if old.connectionTarget != in.connectionTarget {
				return result, invalidConnection
			}
			if in.Secret == "" {
				in.Secret, in.Passphrase = old.Secret, old.Passphrase
			}
		}
		if !in.normalize() || in.Secret == "" {
			return result, invalidConnection
		}
		in.Version++
		sealed, err := s.sealConnection(owner, id, in)
		if err != nil {
			return result, unavailableConnection
		}
		next[id] = sealed
		view := in.view(id)
		result.Connection = &view
	}
	if s.data.Connections == nil {
		s.data.Connections = make(map[string]map[string]string)
	}
	s.data.Connections[owner] = next
	if len(next) == 0 {
		delete(s.data.Connections, owner)
	}
	if err := s.saveLocked(); err != nil {
		if records == nil {
			delete(s.data.Connections, owner)
		} else {
			s.data.Connections[owner] = records
		}
		return connectionResult{}, unavailableConnection
	}
	return result, ""
}

// No backlog and no unbounded goroutines. One outbound operation per owner,
// four for the whole instance. Store locks are never held across network I/O.
type connectionGate struct {
	mu     sync.Mutex
	owners map[string]bool
}

func (g *connectionGate) acquire(owner string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.owners == nil {
		g.owners = map[string]bool{}
	}
	if g.owners[owner] || len(g.owners) >= 4 {
		return false
	}
	g.owners[owner] = true
	return true
}
func (g *connectionGate) release(owner string) {
	g.mu.Lock()
	delete(g.owners, owner)
	g.mu.Unlock()
}

func (s *Server) connectionCall(ctx context.Context, principal browserSession, action string, cmd connectionCommand) (connectionResult, connectionProblem) {
	owner := principal.Group
	var empty connectionResult
	if owner == "" {
		return empty, missingConnection
	}
	if action != "inspect" && action != "publish" {
		s.store.mu.Lock()
		defer s.store.mu.Unlock()
		return s.store.modifyConnectionsLocked(owner, action, cmd)
	}
	if !s.connectionOps.acquire(owner) {
		return empty, busyConnection
	}
	defer s.connectionOps.release(owner)
	s.store.mu.Lock()
	sealed := s.store.data.Connections[owner][cmd.ID]
	s.store.mu.Unlock()
	if sealed == "" {
		return empty, missingConnection
	}
	in, err := s.store.openConnection(owner, cmd.ID, sealed)
	if err != nil {
		return empty, unavailableConnection
	}
	if in.Version != cmd.Version {
		return empty, staleConnection
	}
	if action == "publish" && (in.ReadOnly == nil || *in.ReadOnly) {
		return empty, readOnlyConnection
	}
	if action == "publish" && (cmd.Delivery == nil || !connectionDeliveryKey.MatchString(cmd.Delivery.Key) ||
		len(cmd.Delivery.Text) == 0 || len(cmd.Delivery.Text) > connectionByteLimit) || action == "inspect" && cmd.Delivery != nil {
		return empty, invalidConnection
	}
	ctx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()
	addr, problem := connectionAddress(ctx, in)
	if problem != "" {
		return empty, problem
	}
	s.store.mu.Lock()
	current := s.store.data.Connections[owner][cmd.ID]
	s.store.mu.Unlock()
	if current != sealed {
		return empty, staleConnection
	}
	items, err := runConnection(ctx, addr, in, cmd.Delivery)
	if cmd.Delivery != nil {
		if err != nil {
			return empty, uncertainDelivery
		}
		return connectionResult{Key: cmd.Delivery.Key}, ""
	}
	if err != nil {
		return empty, unavailableConnection
	}
	return connectionResult{Items: connectionItems(in, items)}, ""
}
