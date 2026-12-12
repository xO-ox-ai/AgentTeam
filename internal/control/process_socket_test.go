package control

import (
	"bytes"
	"encoding/json"
	"testing"

	"agentteam/internal/relay"
)

func TestProcessStreamPreservesLargeBurstAndReplay(t *testing.T) {
	a := &app{done: make(chan struct{})}
	c := newProcessSocket(a)
	expected := bytes.Repeat([]byte("history-body"), 220000)
	seq := uint64(0)
	// Deliver more than the official executor's 1 MiB replay window before reading.
	for offset := 0; offset < len(expected); offset += 16384 {
		seq++
		end := min(offset+16384, len(expected))
		chunk := processChunk{Seq: seq, Stream: "stdout", Chunk: expected[offset:end]}
		raw, _ := json.Marshal(chunk)
		c.notification(relay.Message{Method: "process/output", Params: raw})
		c.mu.Lock()
		c.add(chunk)
		c.mu.Unlock() // overlapping process/read replay
	}
	got := make([]byte, len(expected))
	offset := 0
	for offset < len(got) {
		n, err := c.Read(got[offset:min(offset+32768, len(got))])
		if err != nil {
			t.Fatal(err)
		}
		offset += n
	}
	if !bytes.Equal(got, expected) {
		t.Fatal("large burst lost or duplicated bytes")
	}
	if c.buffered != 0 {
		t.Fatal("consumed bytes remain accounted")
	}
}
func TestProcessStreamOrdersConcurrentStreams(t *testing.T) {
	c := newProcessSocket(&app{done: make(chan struct{})})
	c.add(processChunk{Seq: 3, Stream: "stdout", Chunk: []byte("b")})
	c.add(processChunk{Seq: 1, Stream: "stdout", Chunk: []byte("a")})
	c.add(processChunk{Seq: 2, Stream: "stderr", Chunk: []byte("diagnostic")})
	if string(c.buf) != "ab" || c.after != 3 {
		t.Fatal("streams were not merged in sequence")
	}
	c.add(processChunk{Seq: 1, Stream: "stdout", Chunk: []byte("a")})
	if string(c.buf) != "ab" {
		t.Fatal("duplicate replay appended")
	}
}
