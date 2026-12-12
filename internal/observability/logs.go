package observability

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

type Logs struct {
	Runtime                 *slog.Logger
	Access                  *slog.Logger
	runtimeFile, accessFile *rotatingFile
}

// Application logs also go to stderr so docker logs remains usable.
// A disk failure is reported once until a subsequent write succeeds.
type logOutput struct {
	mu             sync.Mutex
	disk           io.Writer
	console        io.Writer
	mirror, warned bool
}

func (w *logOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.disk.Write(p)
	if w.mirror {
		_, _ = w.console.Write(p)
	}
	if err != nil && !w.warned {
		_, _ = fmt.Fprintln(w.console, "AgentTeam log file write failed:", err)
	}
	w.warned = err != nil
	return n, err
}
func Open(dataDir string, maxMB, backups int) (*Logs, error) {
	if maxMB < 1 || maxMB > 1024 || backups < 0 || backups > 100 {
		return nil, errors.New("log_max_mb must be 1..1024 and log_backups must be 0..100")
	}
	root := filepath.Join(dataDir, "logs")
	runtimeFile, err := openRotatingFile(filepath.Join(root, "agentteam.jsonl"), int64(maxMB)*1024*1024, backups)
	if err != nil {
		return nil, err
	}
	accessFile, err := openRotatingFile(filepath.Join(root, "access.jsonl"), int64(maxMB)*1024*1024, backups)
	if err != nil {
		_ = runtimeFile.Close()
		return nil, err
	}
	runtime := slog.New(slog.NewJSONHandler(&logOutput{disk: runtimeFile, console: os.Stderr, mirror: true}, nil))
	access := slog.New(slog.NewJSONHandler(&logOutput{disk: accessFile, console: os.Stderr}, nil))
	return &Logs{Runtime: runtime, Access: access, runtimeFile: runtimeFile, accessFile: accessFile}, nil
}
func (l *Logs) Close() error { return errors.Join(l.runtimeFile.Close(), l.accessFile.Close()) }
