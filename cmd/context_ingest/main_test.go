// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/spf13/cobra"
)

func TestRunCopiesAndIndexes(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	host, port, _ := strings.Cut(mr.Addr(), ":")
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)

	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	dst := filepath.Join(t.TempDir(), "docs")
	idxPath := filepath.Join(t.TempDir(), "idx.json")
	t.Setenv("CTX_DOC_DIR", dst)
	t.Setenv("CTX_PERSIST_PATH", idxPath)
	t.Setenv("SKIP_RS_INDEX", "1")

	targetDir = dst
	if err := run(&cobra.Command{}, []string{src}); err != nil {
		t.Fatalf("run: %v", err)
	}

	var idx Index
	if err := idx.Load(idxPath); err != nil {
		t.Fatalf("load index: %v", err)
	}
	if len(idx.Docs) != 1 {
		t.Fatalf("expected 1 doc, got %d", len(idx.Docs))
	}
}
