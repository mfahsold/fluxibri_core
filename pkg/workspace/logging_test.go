package workspace

import (
    "bytes"
    "io"
    "strings"
    "testing"
    "time"
)

func TestSlugify(t *testing.T) {
    got := Slugify("Hello World!! 2025")
    if got != "hello_world_2025" {
        t.Fatalf("slugify got %q", got)
    }
    if Slugify("") != "op" {
        t.Fatalf("empty slug fallback")
    }
}

func TestOperationLogLifecycle(t *testing.T) {
    t.Setenv("FLUXIBRI_LOG_DIR", t.TempDir())
    ts := time.Now()
    f, path, err := OpenOperationLog("cli", "Test Log", ts)
    if err != nil {
        t.Fatalf("open log: %v", err)
    }
    defer func() { _ = f.Close() }()
    if !strings.Contains(path, "cli_test_log_") && !strings.Contains(strings.ToLower(path), "test_log") {
        t.Fatalf("unexpected path %q", path)
    }
    l, err := NewOperationLoggerWithTime("cli", "Test Log", ts)
    if err != nil {
        // acceptable: still must return a logger
        if l == nil {
            t.Fatalf("no logger returned on error: %v", err)
        }
    }
    defer func() { _ = l.Close() }()
    if l.Path() == "" {
        t.Fatalf("logger path empty")
    }
    if l.StartedAt().IsZero() {
        t.Fatalf("started timestamp missing")
    }
    // Verify mirrored writes
    var buf bytes.Buffer
    l.stdout = io.MultiWriter(&buf)
    l.Printf("ok %d", 1)
    if !strings.Contains(buf.String(), "ok 1") {
        t.Fatalf("Printf not mirrored")
    }
}
