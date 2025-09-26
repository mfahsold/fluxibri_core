// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/lora"
	"github.com/mfahsold/fluxibri_core/pkg/memvid"
	"github.com/mfahsold/fluxibri_core/testhelpers"
)

func init() {
	p, err := filepath.Abs(filepath.Join("..", "testbin", "ffmpeg-dummy"))
	if err == nil {
		_ = os.Setenv("FFMPEG_PATH", p)
	}
	_ = os.Setenv("NO_DOTENV", "1")
	config.Load()
}

func letterVec(text string) []float32 {
	vec := make([]float32, 26)
	for _, ch := range strings.ToLower(text) {
		if ch >= 'a' && ch <= 'z' {
			vec[int(ch-'a')]++
		}
	}
	return vec
}

func TestSelectWeightsWithMemvid(t *testing.T) {

	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	if strings.Contains(filepath.Base(ff), "ffmpeg-dummy") {
		t.Skip("ffmpeg dummy not supported")
	}
	testhelpers.EnsureTool(t, ff)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "apple.txt"), []byte("apple pie"), 0o644); err != nil {
		t.Fatalf("setup apple: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "banana.txt"), []byte("banana bread"), 0o644); err != nil {
		t.Fatalf("setup banana: %v", err)
	}
	// Seed the index with a numeric token so vector queries yield non-zero results
	if err := os.WriteFile(filepath.Join(dir, "seed.txt"), []byte("1 0"), 0o644); err != nil {
		t.Fatalf("setup seed: %v", err)
	}

	s := memvid.NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	s2 := memvid.NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s2.Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}

	target := letterVec("apple")
	cand1 := letterVec("apple")
	cand2 := letterVec("banana")

	weights := lora.SelectWeights(target, s2, [][]float32{cand1, cand2})
	if len(weights) != 2 {
		t.Fatalf("expected 2 weights, got %d", len(weights))
	}
	if weights[0] < weights[1] {
		t.Fatalf("apple weight smaller than banana: %v", weights)
	}
}
