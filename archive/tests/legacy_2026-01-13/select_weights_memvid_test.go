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
	testutil "github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Memvid Weight Selection Setup")
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	if strings.Contains(filepath.Base(ff), "ffmpeg-dummy") {
		t.Skip("ffmpeg dummy not supported")
	}
	testhelpers.EnsureTool(t, ff)

	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "apple.txt"), []byte("apple pie"), 0o644)
	testutil.AssertNoError(t, err, "setting up apple file")
	err = os.WriteFile(filepath.Join(dir, "banana.txt"), []byte("banana bread"), 0o644)
	testutil.AssertNoError(t, err, "setting up banana file")
	// Seed the index with a numeric token so vector queries yield non-zero results
	err = os.WriteFile(filepath.Join(dir, "seed.txt"), []byte("1 0"), 0o644)
	testutil.AssertNoError(t, err, "setting up seed file")
	logger.SectionEnd("Memvid Weight Selection Setup")

	logger.SectionStart("Memvid Weight Selection Execution")
	s := memvid.NewStore(dir, filepath.Join(dir, "index.mp4"))
	err = s.Build()
	testutil.AssertNoError(t, err, "building memvid store")
	s2 := memvid.NewStore(dir, filepath.Join(dir, "index.mp4"))
	err = s2.Load()
	testutil.AssertNoError(t, err, "loading memvid store")

	target := letterVec("apple")
	cand1 := letterVec("apple")
	cand2 := letterVec("banana")

	weights := lora.SelectWeights(target, s2, [][]float32{cand1, cand2})
	testutil.AssertEqual(t, len(weights), 2, "expected 2 weights")
	testutil.AssertTrue(t, weights[0] >= weights[1], "apple weight should be greater than or equal to banana weight")
	logger.Metric("apple_weight", weights[0], "weight")
	logger.Metric("banana_weight", weights[1], "weight")
	logger.Success("Weight selection completed successfully")
	logger.SectionEnd("Memvid Weight Selection Execution")
}
