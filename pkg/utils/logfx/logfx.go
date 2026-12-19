package logfx

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lmittmann/tint"
	"go.uber.org/fx"
	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/CsJsss/CS2Ledger/pkg/utils/configfx"
)

type Logger struct{ *slog.Logger }

func NewLogger(cfg configfx.Config) *Logger {
	level := parseLevel(cfg.Log.Level)
	opts := &tint.Options{Level: level, TimeFormat: time.DateTime}

	var w io.Writer = os.Stderr
	if cfg.Log.Path != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.Log.Path), 0755); err != nil {
			panic("logfx: failed to create log directory: " + err.Error())
		}
		opts.NoColor = true
		file := &lumberjack.Logger{
			Filename:   cfg.Log.Path,
			MaxSize:    cfg.Log.MaxSizeMB,
			MaxBackups: cfg.Log.MaxBackups,
			MaxAge:     cfg.Log.MaxAgeDays,
			Compress:   cfg.Log.Compress,
			LocalTime:  true,
		}
		w = &fileAndConsoleWriter{file: file, console: os.Stderr}
	}

	handler := tint.NewHandler(w, opts)
	return &Logger{slog.New(handler)}
}

// fileAndConsoleWriter always writes to the rotating file first. Console
// output is best effort because Windows GUI builds have no valid stderr;
// a failing stderr write must not drop the file log entry.
type fileAndConsoleWriter struct {
	file    io.Writer
	console io.Writer
}

func (w *fileAndConsoleWriter) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	if w.console != nil {
		_, _ = w.console.Write(p)
	}
	return n, err
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func (l *Logger) WithComponent(name string) *Logger {
	return &Logger{l.With("component", name)}
}

func WithComponent(name string) fx.Option {
	return fx.Decorate(func(log *Logger) *Logger {
		return log.WithComponent(name)
	})
}

func NewNop() *Logger {
	return &Logger{slog.New(slog.NewTextHandler(io.Discard, nil))}
}

var Module = fx.Module("logfx", fx.Provide(NewLogger))
