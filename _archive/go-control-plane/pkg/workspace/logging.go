// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workspace

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
)

// LogsDir returns the directory used for runtime log files.
func LogsDir() string {
	if v := strings.TrimSpace(cfgpkg.GetStringWithFallback("FLUXIBRI_LOG_DIR", cfgpkg.GetEnvDirect("FLUXIBRI_LOG_DIR"))); v != "" {
		return v
	}
	return "logs"
}

// EnsureLogsDir ensures the logs directory exists and returns its path.
func EnsureLogsDir() (string, error) {
	dir := LogsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// Slugify converts an arbitrary operation title into a filesystem-safe slug.
func Slugify(name string) string {
	if name == "" {
		return "op"
	}
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			out = append(out, r)
		case r >= 'A' && r <= 'Z':
			out = append(out, r+('a'-'A'))
		case r >= '0' && r <= '9':
			out = append(out, r)
		case r == '-' || r == '_':
			out = append(out, r)
		case r == ' ':
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "op"
	}
	// Trim consecutive underscores to keep filenames tidy.
	slug := strings.Trim(strings.ReplaceAll(string(out), "__", "_"), "_")
	if slug == "" {
		return "op"
	}
	if len(slug) > 120 {
		slug = slug[:120]
	}
	return slug
}

// OperationLogPath returns the absolute path for an operation log.
func OperationLogPath(kind, name string, ts time.Time) (string, error) {
	if ts.IsZero() {
		ts = time.Now()
	}
	dir, err := EnsureLogsDir()
	if err != nil {
		return "", err
	}
	prefix := strings.TrimSpace(kind)
	if prefix == "" {
		prefix = "op"
	}
	slug := Slugify(name)
	stamp := ts.Format("20060102-150405")
	file := fmt.Sprintf("%s_%s_%s.log", prefix, slug, stamp)
	return filepath.Join(dir, file), nil
}

// OpenOperationLog creates (or appends to) the log file for an operation.
func OpenOperationLog(kind, name string, ts time.Time) (*os.File, string, error) {
	path, err := OperationLogPath(kind, name, ts)
	if err != nil {
		return nil, "", err
	}
	f, ferr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if ferr != nil {
		return nil, path, ferr
	}
	return f, path, nil
}

// WriteJSONEvent appends a JSON line to w. Errors are ignored.
func WriteJSONEvent(w io.Writer, payload map[string]any) {
	if w == nil || payload == nil {
		return
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	b = append(b, '\n')
	_, _ = w.Write(b)
}

// OperationLogger mirrors CLI/TUI operations to log files while preserving stdout/stderr streams.
type OperationLogger struct {
	file    *os.File
	path    string
	stdout  io.Writer
	stderr  io.Writer
	started time.Time
}

// NewOperationLogger creates a logger for kind/name using the current time.
func NewOperationLogger(kind, name string) (*OperationLogger, error) {
	return NewOperationLoggerWithTime(kind, name, time.Now())
}

// NewOperationLoggerWithTime creates a logger for kind/name using ts.
func NewOperationLoggerWithTime(kind, name string, ts time.Time) (*OperationLogger, error) {
	if ts.IsZero() {
		ts = time.Now()
	}
	logger := &OperationLogger{
		stdout:  os.Stdout,
		stderr:  os.Stderr,
		started: ts,
	}
	f, p, err := OpenOperationLog(kind, name, ts)
	if err != nil {
		// Return logger with standard writers; caller can inspect err for diagnostics.
		logger.path = p
		return logger, err
	}
	logger.file = f
	logger.path = p
	logger.stdout = io.MultiWriter(os.Stdout, f)
	logger.stderr = io.MultiWriter(os.Stderr, f)
	return logger, nil
}

// Stdout returns the writer that mirrors standard output into the log.
func (l *OperationLogger) Stdout() io.Writer {
	if l == nil || l.stdout == nil {
		return os.Stdout
	}
	return l.stdout
}

// Stderr returns the writer that mirrors standard error into the log.
func (l *OperationLogger) Stderr() io.Writer {
	if l == nil || l.stderr == nil {
		return os.Stderr
	}
	return l.stderr
}

// Path returns the log file path (may be empty when logging is disabled).
func (l *OperationLogger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// StartedAt exposes the timestamp used for the log file name.
func (l *OperationLogger) StartedAt() time.Time {
	if l == nil || l.started.IsZero() {
		return time.Time{}
	}
	return l.started
}

// HasFile reports whether the logger successfully opened a backing file.
func (l *OperationLogger) HasFile() bool {
	return l != nil && l.file != nil
}

// Close closes the underlying log file.
func (l *OperationLogger) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	return l.file.Close()
}

// Printf writes formatted output to the mirrored stdout writer.
func (l *OperationLogger) Printf(format string, args ...any) {
	fmt.Fprintf(l.Stdout(), format, args...)
}

// Println writes a line (with newline) to the mirrored stdout writer.
func (l *OperationLogger) Println(args ...any) {
	fmt.Fprintln(l.Stdout(), args...)
}

// Errorf writes formatted output to the mirrored stderr writer.
func (l *OperationLogger) Errorf(format string, args ...any) {
	fmt.Fprintf(l.Stderr(), format, args...)
}

// WriteHeader writes a simple textual header to the log file.
func (l *OperationLogger) WriteHeader(title, version string) {
	if l == nil || l.file == nil {
		return
	}
	stamp := l.started.Format("20060102-150405")
	fmt.Fprintf(l.file, "%s — %s\n", title, stamp)
	if strings.TrimSpace(version) != "" {
		fmt.Fprintf(l.file, "Version: %s\n\n", version)
	} else {
		fmt.Fprintln(l.file)
	}
}

// LogJSON appends a structured event to the log file.
func (l *OperationLogger) LogJSON(payload map[string]any) {
	if l == nil || l.file == nil {
		return
	}
	WriteJSONEvent(l.file, payload)
}
