package logfx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/utils/configfx"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("invalid handle")
}

func TestFileAndConsoleWriterIgnoresConsoleFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := &fileAndConsoleWriter{file: file, console: failingWriter{}}
	n, writeErr := w.Write([]byte("hello"))
	if closeErr := file.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if writeErr != nil || n != len("hello") {
		t.Fatalf("write = %d, %v; want success", n, writeErr)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "hello" {
		t.Fatalf("file log = %q", raw)
	}
}

func TestNewLoggerWritesToFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "app.log")
	cfg := configfx.DefaultConfig()
	cfg.Log.Path = path
	cfg.Log.Compress = false

	logger := NewLogger(cfg)
	logger.Info("hello file log", "answer", 42)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	if !strings.Contains(string(raw), "hello file log") || !strings.Contains(string(raw), "answer=42") {
		t.Fatalf("log content = %q", raw)
	}
}

func TestNewLoggerRotatesBySize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	cfg := configfx.DefaultConfig()
	cfg.Log.Path = path
	cfg.Log.MaxSizeMB = 1
	cfg.Log.MaxBackups = 2
	cfg.Log.MaxAgeDays = 1
	cfg.Log.Compress = false

	logger := NewLogger(cfg)
	chunk := strings.Repeat("x", 1024)
	for range 1200 {
		logger.Info(chunk)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read log dir: %v", err)
	}
	backups := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "app-") && strings.HasSuffix(entry.Name(), ".log") {
			backups++
		}
	}
	if backups == 0 || backups > 2 {
		t.Fatalf("expected 1..2 rotated backups, got %d (entries: %v)", backups, entries)
	}
}
