package logger

import (
	stdlog "log"
	"log/slog"
	"os"
	"strings"
)

// Log is the package-level logger used by the agent.
var Log *slog.Logger

func init() {
	// Default to human-readable text output for interactive use
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	Log = slog.New(handler)
	// Route standard library log output into slog for consistent formatting
	stdlog.SetOutput(slogWriter{})
	stdlog.SetFlags(0)
}

// SetLevel allows changing the logging level at runtime.
func SetLevel(level slog.Level) {
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
	})
	Log = slog.New(handler)
}

// SetJSON switches logger to JSON output (useful for structured log collectors).
func SetJSON() {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	Log = slog.New(handler)
}

// slogWriter adapts the standard library logger to slog.
type slogWriter struct{}

func (s slogWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(p), "\n")
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "panic") || strings.Contains(lower, "fatal") || strings.Contains(lower, "error"):
		Log.Error(msg)
	case strings.Contains(lower, "warn") || strings.Contains(lower, "warning"):
		Log.Warn(msg)
	default:
		Log.Info(msg)
	}
	return len(p), nil
}

// SetTextOutput switches to human-readable text output (useful for development)
func SetTextOutput() {
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	Log = slog.New(handler)
}
