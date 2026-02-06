// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var errContextIngestRunning = errors.New("context ingest already running")

const shellSpecials = " \n\r\t\"'$&|;<>`{}()[]*?~\\"

func startContextBuilderAsync(extraEnv []string, args ...string) (string, error) {
	repoRoot, err := os.Getwd()
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll("logs", 0o755); err != nil {
		return "", err
	}

	lockPath := filepath.Join(repoRoot, "context_builder", ".ingest.lock")
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return "", err
	}
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", errContextIngestRunning
		}
		return "", err
	}
	_ = lockFile.Close()

	logPath := filepath.Join("logs", fmt.Sprintf("context_ingest_%s.log", time.Now().Format("20060102-150405")))
	logAbs, err := filepath.Abs(logPath)
	if err != nil {
		os.Remove(lockPath)
		return "", err
	}
	if _, err := os.Stat(logAbs); err != nil {
		if createErr := os.WriteFile(logAbs, nil, 0o644); createErr != nil {
			os.Remove(lockPath)
			return "", createErr
		}
	}

	lockAbs, err := filepath.Abs(lockPath)
	if err != nil {
		os.Remove(lockPath)
		return "", err
	}

	env := combineEnv(os.Environ(), append(extraEnv, "CTX_INGEST_LOCK="+lockAbs))

	var argParts []string
	for _, a := range args {
		argParts = append(argParts, shellEscape(a))
	}
	goArgs := strings.Join(argParts, " ")
	if goArgs != "" {
		goArgs = " " + goArgs
	}

	script := fmt.Sprintf("cd %s && (go run ./cmd/context_builder%s >> %s 2>&1; rc=$?; rm -f %s; exit $rc) &",
		shellEscape(repoRoot), goArgs, shellEscape(logAbs), shellEscape(lockAbs))

	cmd := exec.Command("bash", "-lc", script)
	cmd.Env = env

	if err := cmd.Start(); err != nil {
		os.Remove(lockAbs)
		return "", err
	}
	_ = cmd.Process.Release()
	return logAbs, nil
}

func combineEnv(base []string, overrides []string) []string {
	result := make([]string, len(base))
	copy(result, base)
	index := make(map[string]int, len(base)+len(overrides))
	for i, kv := range result {
		if eq := strings.IndexByte(kv, '='); eq > 0 {
			index[kv[:eq]] = i
		}
	}
	for _, kv := range overrides {
		if eq := strings.IndexByte(kv, '='); eq > 0 {
			key := kv[:eq]
			if i, ok := index[key]; ok {
				result[i] = kv
				continue
			}
			index[key] = len(result)
		}
		result = append(result, kv)
	}
	return result
}

func shellEscape(val string) string {
	if val == "" {
		return "''"
	}
	if strings.ContainsAny(val, shellSpecials) {
		return "'" + strings.ReplaceAll(val, "'", "'\"'\"'") + "'"
	}
	return val
}

// waitForWarpIndex waits for the Warp-Core index to be built by monitoring
// the log file for completion messages and checking for the .warp.gob file.
func waitForWarpIndex(logPath string, timeout time.Duration) error {
	// Get expected Warp index path from config
	warpPath := filepath.Join("context_builder", "llama_index.warp.gob")

	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		// Check if index file exists
		if _, err := os.Stat(warpPath); err == nil {
			return nil // Index found!
		}

			// Check if we've exceeded the timeout
			if time.Now().After(deadline) {
				// Check log for errors
				if logData, err := os.ReadFile(logPath); err == nil {
					logStr := string(logData)
					if strings.Contains(logStr, "warp build skipped") {
						return fmt.Errorf("warp build was skipped (check log: %s)", logPath)
					}
					if strings.Contains(logStr, "embedding service unavailable") {
						return fmt.Errorf("embedding service unavailable (check embed_server)")
					}
				}
				return fmt.Errorf("timeout waiting for warp index at %s", warpPath)
			}
	}
	return fmt.Errorf("ticker channel closed unexpectedly")
}
