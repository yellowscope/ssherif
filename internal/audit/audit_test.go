package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLoggerAppendsJSONLinesWithSafePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "ai-audit.log")
	logger := NewLogger(path)
	if err := logger.Log(Entry{
		ServerID: "web", Server: "Web box", Target: "deploy@example",
		Session: "ssherif-ai-web", Command: "df -h", Status: "ok",
		Output: "Filesystem Use%",
	}); err != nil {
		t.Fatalf("Log: %v", err)
	}
	if err := logger.Log(Entry{Command: "rm -rf /tmp/x", Status: "denied"}); err != nil {
		t.Fatalf("Log second: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("permissions = %o, want 600", perm)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	var entries []Entry
	for scanner.Scan() {
		var entry Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			t.Fatalf("invalid JSON line %q: %v", scanner.Text(), err)
		}
		entries = append(entries, entry)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].ServerID != "web" || entries[0].Command != "df -h" || entries[0].Time.IsZero() {
		t.Fatalf("first entry = %#v", entries[0])
	}
	if entries[1].Status != "denied" {
		t.Fatalf("second entry = %#v", entries[1])
	}
}

func TestNilLoggerIsNoOp(t *testing.T) {
	var logger *Logger
	if err := logger.Log(Entry{Command: "ls", Status: "ok"}); err != nil {
		t.Fatalf("nil logger: %v", err)
	}
	if logger.Path() != "" {
		t.Fatalf("nil path = %q", logger.Path())
	}
}

func TestLoggerConcurrentWritesStayValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai-audit.log")
	logger := NewLogger(path)
	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := logger.Log(Entry{Command: "echo " + string(rune('a'+i)), Status: "ok"}); err != nil {
				t.Errorf("Log: %v", err)
			}
		}(i)
	}
	wg.Wait()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	count := 0
	for scanner.Scan() {
		var entry Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			t.Fatalf("invalid JSON line %q: %v", scanner.Text(), err)
		}
		count++
	}
	if count != n {
		t.Fatalf("entries = %d, want %d", count, n)
	}
}
