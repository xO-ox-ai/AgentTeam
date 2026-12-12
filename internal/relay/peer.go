package relay

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"agentteam/internal/noise"
	"github.com/coder/websocket"
)

type Message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *RPCError       `json:"error,omitempty"`
}
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("RPC %d: %s", e.Code, e.Message) }

type Peer struct {
	conn            *websocket.Conn
	stream          string
	handshake       *noise.Handshake
	transport       *noise.Transport
	ready           chan error
	done            chan struct{}
	once            sync.Once
	sendMu          sync.Mutex
	mu              sync.Mutex
	nextID          uint64
	sendSeq         uint32
	recvSeq         uint32
	pending         map[string]chan Message
	processHandlers map[string]func(Message)
	reorder         map[uint32][]byte
	buffer          []byte
}

func Open(ctx context.Context, conn *websocket.Conn, environment, registration, stream, grant string, identity *noise.Identity, key noise.PublicKey) (*Peer, error) {
	hs, request, err := noise.Start(identity, key, noise.Prologue(environment, registration, stream), []byte(grant))
	if err != nil {
		return nil, err
	}
	p := &Peer{conn: conn, stream: stream, handshake: hs, ready: make(chan error, 1), done: make(chan struct{}), pending: map[string]chan Message{}, reorder: map[uint32][]byte{}}
	conn.SetReadLimit(256 * 1024)
	go p.read()
	if err = p.writeFrame(ctx, Frame{Stream: stream, Kind: Resume}); err != nil {
		p.Close()
		return nil, err
	}
	if err = p.writeFrame(ctx, Frame{Stream: stream, Kind: Handshake, Payload: request}); err != nil {
		p.Close()
		return nil, err
	}
	select {
	case err = <-p.ready:
		if err != nil {
			p.Close()
			return nil, err
		}
	case <-ctx.Done():
		p.Close()
		return nil, ctx.Err()
	case <-p.done:
		return nil, errors.New("executor disconnected during handshake")
	}
	go p.keepalive()
	return p, nil
}
func (p *Peer) Done() <-chan struct{} { return p.done }
func (p *Peer) Close()                { p.once.Do(func() { close(p.done); p.conn.CloseNow() }) }
func (p *Peer) writeFrame(ctx context.Context, f Frame) error {
	return p.conn.Write(ctx, websocket.MessageBinary, f.Encode())
}
func (p *Peer) keepalive() {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-tick.C:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := p.conn.Ping(ctx)
			cancel()
			if err != nil {
				p.Close()
				return
			}
		}
	}
}
func (p *Peer) read() {
	defer p.Close()
	for {
		kind, b, err := p.conn.Read(context.Background())
		if err != nil {
			return
		}
		if kind != websocket.MessageBinary {
			return
		}
		f, err := Decode(b)
		if err != nil {
			return
		}
		if f.Stream != p.stream {
			continue
		}
		if p.transport == nil {
			if f.Kind == Handshake {
				transport, err := p.handshake.Finish(f.Payload)
				p.transport = transport
				p.ready <- err
				if err != nil {
					return
				}
			} else if f.Kind == Reset || f.Kind == Data {
				return
			}
			continue
		}
		switch f.Kind {
		case Reset:
			return
		case Data:
			if f.Seq < p.recvSeq {
				continue
			}
			if f.Seq-p.recvSeq > 64 {
				return
			}
			if _, exists := p.reorder[f.Seq]; !exists {
				p.reorder[f.Seq] = f.Payload
			}
			for {
				ciphertext, ok := p.reorder[p.recvSeq]
				if !ok {
					break
				}
				delete(p.reorder, p.recvSeq)
				if p.recvSeq == ^uint32(0) {
					return
				}
				p.recvSeq++
				plaintext, err := p.transport.Receive.Open(ciphertext, nil)
				if err != nil || len(plaintext) > 60*1024 {
					return
				}
				p.buffer = append(p.buffer, plaintext...)
				for len(p.buffer) >= 4 {
					size := int(binary.BigEndian.Uint32(p.buffer))
					if size == 0 || size > 64*1024*1024 {
						return
					}
					if len(p.buffer) < size+4 {
						break
					}
					var msg Message
					if json.Unmarshal(p.buffer[4:4+size], &msg) != nil {
						return
					}
					p.buffer = p.buffer[4+size:]
					if len(msg.ID) > 0 && msg.Method == "" {
						p.mu.Lock()
						ch := p.pending[string(msg.ID)]
						p.mu.Unlock()
						if ch != nil {
							select {
							case ch <- msg:
							default:
							}
						}
					} else if msg.Method == "process/output" || msg.Method == "process/exited" || msg.Method == "process/closed" {
						p.dispatchProcess(msg)
					}
				}
			}
		}
	}
}

// WatchProcess installs a nonblocking consumer before process/start, so output is
// streamed without depending on the executor's bounded replay buffer.
func (p *Peer) WatchProcess(id string, fn func(Message)) func() {
	p.mu.Lock()
	if p.processHandlers == nil {
		p.processHandlers = map[string]func(Message){}
	}
	p.processHandlers[id] = fn
	p.mu.Unlock()
	return func() { p.mu.Lock(); delete(p.processHandlers, id); p.mu.Unlock() }
}
func (p *Peer) dispatchProcess(msg Message) {
	var head struct {
		ProcessID string `json:"processId"`
	}
	if json.Unmarshal(msg.Params, &head) != nil {
		return
	}
	p.mu.Lock()
	fn := p.processHandlers[head.ProcessID]
	p.mu.Unlock()
	if fn != nil {
		fn(msg)
	}
}
func (p *Peer) Send(ctx context.Context, msg Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(data) > 64*1024*1024 {
		return errors.New("RPC payload too large")
	}
	framed := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	framed = append(framed, data...)
	p.sendMu.Lock()
	defer p.sendMu.Unlock()
	for len(framed) > 0 {
		select {
		case <-p.done:
			return errors.New("executor offline")
		default:
		}
		size := min(len(framed), 60*1024)
		record, err := p.transport.Send.Seal(framed[:size], nil)
		if err != nil {
			p.Close()
			return err
		}
		if p.sendSeq == ^uint32(0) {
			p.Close()
			return errors.New("relay sequence exhausted")
		}
		f := Frame{Stream: p.stream, Kind: Data, Seq: p.sendSeq, Payload: record}
		p.sendSeq++
		if err = p.writeFrame(ctx, f); err != nil {
			p.Close()
			return err
		}
		framed = framed[size:]
	}
	return nil
}
func (p *Peer) Call(ctx context.Context, method string, params any, out any) error {
	b, err := json.Marshal(params)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.nextID++
	id := fmt.Sprintf("%d", p.nextID)
	ch := make(chan Message, 1)
	p.pending[id] = ch
	p.mu.Unlock()
	defer func() { p.mu.Lock(); delete(p.pending, id); p.mu.Unlock() }()
	if err = p.Send(ctx, Message{ID: json.RawMessage(id), Method: method, Params: b}); err != nil {
		return err
	}
	select {
	case msg := <-ch:
		if msg.Error != nil {
			return msg.Error
		}
		if out != nil {
			return json.Unmarshal(msg.Result, out)
		}
		return nil
	case <-p.done:
		return errors.New("executor disconnected; delivery may be uncertain")
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (p *Peer) Notify(ctx context.Context, method string, params any) error {
	b, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return p.Send(ctx, Message{Method: method, Params: b})
}
