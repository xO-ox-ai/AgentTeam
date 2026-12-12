package control

import (
	"context"
	"crypto/sha256"

	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	mediaDownloadLimit = 1 << 30
	mediaChunkSize     = 512 << 10
	mediaReadTimeout   = 35 * time.Second
)

type mediaRangeRead func(context.Context, int64, int) ([]byte, error)

type mediaRangeReader struct {
	ctx         context.Context
	read        mediaRangeRead
	size        int64
	position    int64
	bufferStart int64
	buffer      []byte
	failure     error
}

func (reader *mediaRangeReader) load(limit int64) error {
	ctx, cancel := context.WithTimeout(reader.ctx, mediaReadTimeout)
	defer cancel()
	length := int(min(reader.size-reader.position, limit))
	reader.buffer = nil
	data, err := reader.read(ctx, reader.position, length)
	if err != nil {
		return err
	}
	if len(data) != length {
		return io.ErrUnexpectedEOF
	}
	reader.bufferStart, reader.buffer = reader.position, data
	return nil
}

func (reader *mediaRangeReader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	if err := reader.ctx.Err(); err != nil {
		reader.failure = err
		return 0, err
	}
	if reader.position == reader.size {
		return 0, io.EOF
	}
	at := reader.position - reader.bufferStart
	if at < 0 || at >= int64(len(reader.buffer)) {
		if err := reader.load(mediaChunkSize); err != nil {
			reader.failure = err
			return 0, err
		}
		at = 0
	}
	n := copy(dst, reader.buffer[at:])
	reader.position += int64(n)
	return n, nil
}

func (reader *mediaRangeReader) Seek(offset int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = reader.position
	case io.SeekEnd:
		base = reader.size
	default:
		return 0, errors.New("invalid attachment seek origin")
	}
	if offset < -base || offset > reader.size-base {
		return 0, errors.New("attachment seek outside file")
	}
	reader.position = base + offset
	return reader.position, nil
}

func serveMediaStream(w http.ResponseWriter, r *http.Request, id, name, version string, size int64, read mediaRangeRead) {
	reader := &mediaRangeReader{ctx: r.Context(), read: read, size: size}
	if size > 0 {
		if err := reader.load(512); err != nil {
			if r.Context().Err() == nil {
				fail(w, http.StatusBadGateway, "无法读取附件，请确认终端在线且文件未被移动或修改")
			}
			return
		}
	}
	if version != "" {
		w.Header().Set("ETag", fmt.Sprintf("\"%x\"", sha256.Sum256([]byte(id+"\x00"+version))))
	}
	setMediaHeaders(w, r, name, reader.buffer[:min(len(reader.buffer), 512)])
	http.ServeContent(w, r, id, time.Time{}, reader)
	if reader.failure != nil && r.Context().Err() == nil {
		// ServeContent has committed its headers. Interrupt the response so
		// browsers can detect a partial download and retry the missing range.
		panic(http.ErrAbortHandler)
	}
}

func (s *Server) acquireMediaTransfer(w http.ResponseWriter, r *http.Request) (func(), bool) {
	select {
	case s.mediaTransfers <- struct{}{}:
		return func() { <-s.mediaTransfers }, true
	case <-r.Context().Done():
		return nil, false
	default:
		fail(w, http.StatusServiceUnavailable, "附件传输繁忙，请稍后重试")
		return nil, false
	}
}
