package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// readLogsNonBlocking scans available lines from r and sends them to ch.
// It intentionally does not block waiting for a final newline so progress
// output that updates in-place can still be captured.
func readLogsNonBlocking(r io.Reader, ch chan string) {
    scanner := bufio.NewScanner(r)
    for scanner.Scan() {
        ch <- scanner.Text()
    }
}

// reference to avoid "unused" warning while keeping the helper available
var _ = readLogsNonBlocking

// dropFirstNLines drops the first n newline-terminated lines from s and
// returns the remainder and its line count.
func dropFirstNLines(s string, n int) (string, int) {
	i := 0
	dropped := 0
	for ; i < len(s) && dropped < n; i++ {
		if s[i] == '\n' {
			dropped++
		}
	}
	if i >= len(s) {
		return "", 0
	}
	rest := s[i:]
	return rest, countLines(rest)
}

func countLines(s string) int {
	c := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			c++
		}
	}
	return c
}

func sanitizeFilename(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			out = append(out, r)
		} else if r == ' ' {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "op"
	}
	return strings.ToLower(string(out))
}

func writeJSONLEvent(w io.Writer, m map[string]any) {
	if w == nil || m == nil {
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	_, _ = w.Write(append(b, '\n'))
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err == nil && n > 0 {
			return n
		}
	}
	return def
}
