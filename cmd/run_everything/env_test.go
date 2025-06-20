package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// parseEnvFile mimics run_everything.sh by stripping comments
// after the first '#' and reading KEY=VALUE pairs.
func parseEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	env := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if kv := strings.SplitN(line, "=", 2); len(kv) == 2 {
			env[kv[0]] = kv[1]
		}
	}
	return env, scanner.Err()
}

func ctxTopKEnv() int {
	if v := os.Getenv("CTX_TOP_K"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 4
}

func TestParseEnvFileCtxTopK(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	const content = "CTX_TOP_K=7 # comment\n"
	if err := os.WriteFile(envPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	env, err := parseEnvFile(envPath)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if env["CTX_TOP_K"] != "7" {
		t.Fatalf("CTX_TOP_K=%q", env["CTX_TOP_K"])
	}
	old := os.Getenv("CTX_TOP_K")
	defer os.Setenv("CTX_TOP_K", old)
	os.Setenv("CTX_TOP_K", env["CTX_TOP_K"])
	if got := ctxTopKEnv(); got != 7 {
		t.Fatalf("ctxTopKEnv=%d", got)
	}
}
