// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCachedHash(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "m.gguf")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	sum1, err := cachedHash(path)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	info1, err := os.Stat(path + ".sha256")
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	sum2, err := cachedHash(path)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	info2, err := os.Stat(path + ".sha256")
	if err != nil {
		t.Fatalf("stat2: %v", err)
	}
	if sum1 != sum2 {
		t.Fatalf("sum mismatch")
	}
	if info1.ModTime() != info2.ModTime() {
		t.Fatalf("hash recomputed")
	}
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, []byte("bye"), 0o644); err != nil {
		t.Fatalf("write2: %v", err)
	}
	sum3, err := cachedHash(path)
	if err != nil {
		t.Fatalf("third: %v", err)
	}
	if sum3 == sum2 {
		t.Fatalf("hash not updated")
	}
}
