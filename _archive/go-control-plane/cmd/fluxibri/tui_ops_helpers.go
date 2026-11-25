// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"io"
	"os"
	"strconv"
	"strings"
)

// readLogsNonBlocking scans available lines from r and sends them to ch.
// It intentionally does not block waiting for a final newline so progress
// output that updates in-place can still be captured.
//
// The scanner buffer is raised to 512 KiB so verbose build steps do not
// overflow, and any terminal scan error is returned so callers can surface
// truncated log hints.
func readLogsNonBlocking(r io.Reader, ch chan string) error {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, 512*1024)
	for scanner.Scan() {
		ch <- scanner.Text()
	}
	return scanner.Err()
}

// reference to avoid "unused" warning while keeping the helper available
var _ = readLogsNonBlocking

// dropFirstNLines drops the first n newline-terminated lines from s and
// returns the remainder and its line count.
func dropFirstNLines(s string, n int) (string, int) {
	if n <= 0 || len(s) == 0 {
		return s, countLines(s)
	}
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
	start := i
	lineCount := 0
	for ; i < len(s); i++ {
		if s[i] == '\n' {
			lineCount++
		}
	}
	return s[start:], lineCount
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

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
			return n
		}
	}
	return def
}
