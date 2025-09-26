// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func BenchmarkSearch(b *testing.B) {
	b.Setenv("NO_DOTENV", "1")
	b.Setenv("PROM_PORT", "0")
	config.Load()
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		dummy, err := filepath.Abs(filepath.Join("..", "..", "testbin", "ffmpeg-dummy"))
		if err == nil {
			if _, statErr := os.Stat(dummy); statErr == nil {
				b.Setenv("FFMPEG_PATH", dummy)
				ff = dummy
			}
		}
		if ff == "" {
			ff = "ffmpeg"
		}
	}
	if _, err := exec.LookPath(ff); err != nil {
		b.Skipf("%s not available: %v", ff, err)
	}
	dir := b.TempDir()
	const count = 1000
	for i := 0; i < count; i++ {
		txt := fmt.Sprintf("segment %d foo bar", i)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.txt", i)), []byte(txt), 0o644); err != nil {
			b.Fatalf("setup failed: %v", err)
		}
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		b.Fatalf("build failed: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Search("segment 42", 5)
	}
}
