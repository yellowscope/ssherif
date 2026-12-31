// Package audit appends AI command audit records as JSON Lines.
package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry is one audited AI command attempt and its result.
type Entry struct {
	Time          time.Time `json:"time"`
	ServerID      string    `json:"serverId,omitempty"`
	Server        string    `json:"server,omitempty"`
	Target        string    `json:"target,omitempty"`
	Session       string    `json:"session,omitempty"`
	Command       string    `json:"command"`
	Status        string    `json:"status"`
	DurationMS    int64     `json:"durationMs"`
	Output        string    `json:"output,omitempty"`
	Error         string    `json:"error,omitempty"`
	Truncated     bool      `json:"truncated,omitempty"`
	OriginalBytes int       `json:"originalBytes,omitempty"`
}

// Logger appends entries to one JSONL file. A nil Logger is a no-op.
type Logger struct {
	path string
	mu   sync.Mutex
}

// NewLogger returns a logger writing to path.
func NewLogger(path string) *Logger {
	return &Logger{path: path}
}

// Path returns the destination file path.
func (l *Logger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Log appends one entry as a single JSON line. The file is created with 0600
// permissions and its directory with 0700 permissions.
func (l *Logger) Log(entry Entry) error {
	if l == nil || l.path == "" {
		return nil
	}
	if entry.Time.IsZero() {
		entry.Time = time.Now().UTC()
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode audit entry: %w", err)
	}
	data = append(data, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()
	if dir := filepath.Dir(l.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create audit log directory: %w", err)
		}
	}
	file, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open audit log: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	return nil
}
