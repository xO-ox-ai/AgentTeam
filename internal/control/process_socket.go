package control

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"agentteam/internal/relay"
)

type processChunk struct {
	Seq    uint64 `json:"seq"`
	Stream string `json:"stream"`
	Chunk  []byte `json:"chunk"`
}

// Raw WebSocket bytes must be lossless. process/read alone cannot guarantee this:
// the official executor evicts output after 1 MiB, even while a reader is polling.
// Subscribe before starting the proxy and merge replay by sequence on reconnect.
type processSocket struct {
	a           *app
	mu          sync.Mutex
	writeMu     sync.Mutex
	wake        chan struct{}
	batching    bool
	batch       []byte
	batchPeer   *relay.Peer
	rd, wd      time.Time
	after       uint64
	pending     map[uint64]processChunk
	buf         []byte
	buffered    int
	gapSince    time.Time
	gapAfter    uint64
	eof         bool
	failure     error
	watched     *relay.Peer
	unsubscribe func()
}

func newProcessSocket(a *app) *processSocket {
	return &processSocket{a: a, pending: map[uint64]processChunk{}, wake: make(chan struct{}, 1)}
}
func (c *processSocket) watch(p *relay.Peer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.watched == p {
		return
	}
	if c.unsubscribe != nil {
		c.unsubscribe()
	}
	c.watched = p
	c.unsubscribe = p.WatchProcess(c.a.id, c.notification)
}
func (c *processSocket) unwatch() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.unsubscribe != nil {
		c.unsubscribe()
		c.unsubscribe = nil
	}
	c.watched = nil
}
func (c *processSocket) notification(msg relay.Message) {
	var chunk processChunk
	if json.Unmarshal(msg.Params, &chunk) != nil {
		c.fail("APP_STREAM_INVALID_CHUNK")
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.add(chunk)
	if msg.Method == "process/closed" {
		c.eof = true
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}
func (c *processSocket) fail(code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failLocked(code)
}
func (c *processSocket) failLocked(code string) {
	if c.failure != nil {
		return
	}
	c.failure = errors.New(code)
	c.a.mu.Lock()
	c.a.stopCode = code
	c.a.readError = true
	c.a.mu.Unlock()
}

// Caller holds mu. stdout and stderr notifications can interleave; preserve the
// global sequence before extracting stdout and ignore replayed duplicates.
func (c *processSocket) add(chunk processChunk) {
	if chunk.Seq <= c.after || c.failure != nil {
		return
	}
	if _, ok := c.pending[chunk.Seq]; ok {
		return
	}
	if len(c.pending) >= 65536 || c.buffered+len(chunk.Chunk) > 64*1024*1024 {
		c.failLocked("APP_STREAM_BUFFER_LIMIT")
		return
	}
	c.pending[chunk.Seq] = chunk
	c.buffered += len(chunk.Chunk)
	for {
		next, ok := c.pending[c.after+1]
		if !ok {
			break
		}
		delete(c.pending, c.after+1)
		c.after++
		if next.Stream == "stdout" {
			c.buf = append(c.buf, next.Chunk...)
		} else {
			c.buffered -= len(next.Chunk)
		}
	}
}
func (c *processSocket) context(deadline time.Time) (context.Context, context.CancelFunc) {
	if deadline.IsZero() {
		return context.WithTimeout(context.Background(), 15*time.Second)
	}
	return context.WithDeadline(context.Background(), deadline)
}
func (c *processSocket) Read(b []byte) (int, error) {
	for {
		c.mu.Lock()
		if c.failure != nil {
			err := c.failure
			c.mu.Unlock()
			return 0, err
		}
		if len(c.buf) > 0 {
			n := copy(b, c.buf)
			c.buf = c.buf[n:]
			c.buffered -= n
			c.mu.Unlock()
			return n, nil
		}
		if c.eof {
			c.mu.Unlock()
			return 0, io.EOF
		}
		deadline, after := c.rd, c.after
		c.mu.Unlock()
		select {
		case <-c.a.done:
			return 0, net.ErrClosed
		default:
		}
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			return 0, os.ErrDeadlineExceeded
		}
		p := c.a.peer()
		if p == nil {
			select {
			case <-c.a.done:
				return 0, net.ErrClosed
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		c.watch(p)
		ctx, cancel := c.context(deadline)
		var result struct {
			Chunks  []processChunk `json:"chunks"`
			Closed  bool           `json:"closed"`
			Failure *string        `json:"failure"`
		}
		err := p.Call(ctx, "process/read", map[string]any{"processId": c.a.id, "afterSeq": after, "maxBytes": 262144, "waitMs": 0}, &result)
		cancel()
		c.a.mu.Lock()
		c.a.readError = err != nil
		if err == nil {
			c.a.lastReadAt = time.Now().UTC()
		}
		c.a.mu.Unlock()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) && deadline.IsZero() {
				c.mu.Lock()
				progress := len(c.buf) > 0 || c.after > after
				c.mu.Unlock()
				if progress {
					continue
				}
			}
			// A resumed peer replays output by sequence; reads may be retried, writes may not.
			if c.a.peer() != p || isPeerClosed(p) {
				continue
			}
			return 0, err
		}
		c.mu.Lock()
		for _, chunk := range result.Chunks {
			c.add(chunk)
		}
		// stdout/stderr producers can publish notifications out of order. Allow
		// them to catch up; never splice a stream across an unrecoverable gap.
		if len(c.pending) > 0 {
			if c.gapSince.IsZero() || c.gapAfter != c.after {
				c.gapSince = time.Now()
				c.gapAfter = c.after
			} else if time.Since(c.gapSince) > 3*time.Second {
				c.failLocked("APP_STREAM_SEQUENCE_GAP")
			}
		} else {
			c.gapSince = time.Time{}
		}
		if result.Failure != nil {
			c.failLocked("APP_PROXY_FAILED")
		}
		if result.Closed && len(result.Chunks) == 0 {
			c.eof = true
		}
		idle := len(c.buf) == 0 && !c.eof && c.failure == nil
		c.mu.Unlock()
		if idle {
			// Output notifications wake the reader immediately. Do not occupy the
			// official executor's single request slot with a long poll: hundreds of
			// masked image writes would otherwise each wait behind that poll.
			select {
			case <-c.a.done:
				return 0, net.ErrClosed
			case <-c.wake:
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
}
func isPeerClosed(p *relay.Peer) bool {
	select {
	case <-p.Done():
		return true
	default:
		return false
	}
}

// A masked WebSocket write arrives in 4 KiB pieces. Coalesce one application
// message into bounded stdin RPCs instead of paying one network round trip per
// piece. The caller serializes application messages; control frames still use
// the WebSocket library's frame lock and the same ordered byte stream.
func (c *processSocket) beginMessage(p *relay.Peer) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.batching, c.batchPeer = true, p
	c.batch = nil
}
func (c *processSocket) endMessage(ctx context.Context, flush bool) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	b, p := c.batch, c.batchPeer
	c.batch, c.batchPeer, c.batching = nil, nil, false
	if !flush || len(b) == 0 {
		return nil
	}
	_, err := c.writeChunks(ctx, p, b)
	return err
}
func (c *processSocket) Write(b []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	select {
	case <-c.a.done:
		return 0, net.ErrClosed
	default:
	}
	p := c.a.peer()
	if c.batching {
		p = c.batchPeer
	}
	if p == nil {
		return 0, errors.New("device offline")
	}
	c.mu.Lock()
	deadline := c.wd
	c.mu.Unlock()
	ctx, cancel := c.context(deadline)
	defer cancel()
	if !c.batching {
		return c.writeChunks(ctx, p, b)
	}
	total := len(b)
	for len(b) > 0 {
		n := min(len(b), 64*1024-len(c.batch))
		c.batch = append(c.batch, b[:n]...)
		b = b[n:]
		if len(c.batch) == 64*1024 {
			if _, err := c.writeChunks(ctx, p, c.batch); err != nil {
				c.batch = nil
				return total - len(b) - n, err
			}
			c.batch = c.batch[:0]
		}
	}
	return total, nil
}
func (c *processSocket) writeChunks(ctx context.Context, p *relay.Peer, b []byte) (int, error) {
	// Preserve byte order, the original deadline and peer. An uncertain write is
	// never retried; the application closes an incomplete WebSocket on failure.
	for offset := 0; offset < len(b); {
		end := min(offset+64*1024, len(b))
		var result struct {
			Status string `json:"status"`
		}
		if err := p.Call(ctx, "process/write", map[string]string{"processId": c.a.id, "chunk": base64.StdEncoding.EncodeToString(b[offset:end]), "writeId": uuid()}, &result); err != nil {
			return offset, err
		}
		if result.Status != "accepted" {
			return offset, errors.New("proxy input was not accepted")
		}
		offset = end
	}
	return len(b), nil
}
func (c *processSocket) Close() error {
	c.a.once.Do(func() { close(c.a.done) })
	c.unwatch()
	return nil
}
func (c *processSocket) LocalAddr() net.Addr  { return processAddr("agentteam") }
func (c *processSocket) RemoteAddr() net.Addr { return processAddr("app-server") }
func (c *processSocket) SetDeadline(t time.Time) error {
	c.mu.Lock()
	c.rd = t
	c.wd = t
	c.mu.Unlock()
	return nil
}
func (c *processSocket) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.rd = t
	c.mu.Unlock()
	return nil
}
func (c *processSocket) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.wd = t
	c.mu.Unlock()
	return nil
}

type processAddr string

func (a processAddr) Network() string { return "exec-server" }
func (a processAddr) String() string  { return string(a) }
