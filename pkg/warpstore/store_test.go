// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

func TestBuildAndQuery(t *testing.T) {
	embeds := [][]float32{{1, 1}, {2, 2}, {3, 3}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil || store == nil {
		t.Fatalf("build failed: %v %v", store, err)
	}
	if store.MemvidEnabled() {
		t.Fatalf("expected memvid disabled when options request it")
	}
	res, err := store.Query([]float32{2, 2}, 1)
	if err != nil {
		t.Fatalf("query error: %v", err)
	}
	if len(res) != 1 || res[0] != 1 {
		t.Fatalf("unexpected result: %v", res)
	}
	vec := store.Decode(1)
	if len(vec) != len(embeds[0]) {
		t.Fatalf("decode returned wrong dimension: %v", vec)
	}
}

func TestGraphFrontendQuery(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("WARP_GRAPH_FRONTEND", "hnsw")
	viper.Set("WARP_CANDIDATE_MULTIPLIER", "2")
	embeds := [][]float32{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp_graph.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if store.graphFrontend == nil {
		t.Fatalf("expected graph front-end to be initialised")
	}
	query := []float32{0.9, 0.1, 0}
	res, err := store.Query(query, 2)
	if err != nil {
		t.Fatalf("query err: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("expected 2 results, got %d (%v)", len(res), res)
	}
}

func TestStoreStatsExposesTelemetry(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("WARP_PQ_ENABLED", "1")
	embeds := [][]float32{
		{1, 0, 0, 0, 0, 0, 0, 0},
		{0, 1, 0, 0, 0, 0, 0, 0},
		{0, 0, 1, 0, 0, 0, 0, 0},
	}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp_stats.gob"))
	opts.EnableMemvid = false
	opts.PQSub = 4
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	stats := store.Stats()
	if stats.TotalVectors != int64(len(embeds)) {
		t.Fatalf("TotalVectors = %d, want %d", stats.TotalVectors, len(embeds))
	}
	if stats.YIndexBackend != "linear" {
		t.Fatalf("YIndexBackend = %q, want linear", stats.YIndexBackend)
	}
	if stats.YIndexMaxError != store.yIndexMaxErr {
		t.Fatalf("YIndexMaxError = %d, want %d", stats.YIndexMaxError, store.yIndexMaxErr)
	}
	if stats.YIndexWindow != store.yIndexWindow {
		t.Fatalf("YIndexWindow = %d, want %d", stats.YIndexWindow, store.yIndexWindow)
	}
	if stats.StorageBackend != "memory" {
		t.Fatalf("StorageBackend = %q, want memory", stats.StorageBackend)
	}
	if stats.RefinerMode == "" {
		t.Fatalf("RefinerMode should not be empty")
	}
	if stats.DistanceMetric != "l2" {
		t.Fatalf("DistanceMetric = %q, want l2", stats.DistanceMetric)
	}
	if stats.EnergyMode == "" {
		t.Fatalf("EnergyMode should not be empty")
	}
	if stats.Tau != float64(store.lastTau) {
		t.Fatalf("Tau = %.4f, want %.4f", stats.Tau, store.lastTau)
	}
	if stats.QuantizerBackend != "pq" {
		t.Fatalf("QuantizerBackend = %q, want pq", stats.QuantizerBackend)
	}
	if stats.CompressionRatio <= 0 {
		t.Fatalf("CompressionRatio should be > 0, got %.2f", stats.CompressionRatio)
	}
}

func TestGetVector(t *testing.T) {
	var s *Store
	if _, err := s.GetVector(0); !errors.Is(err, ErrNilStore) {
		t.Fatalf("expected ErrNilStore, got %v", err)
	}

	embeds := [][]float32{{1, 1}, {2, 2}, {3, 3}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	vec, err := store.GetVector(1)
	if err != nil {
		t.Fatalf("GetVector err: %v", err)
	}
	if len(vec) != len(embeds[1]) {
		t.Fatalf("unexpected dimension: got %d want %d", len(vec), len(embeds[1]))
	}
	for j, want := range embeds[1] {
		if diff := math.Abs(float64(vec[j] - want)); diff > 1e-4 {
			t.Fatalf("component %d diff %.6f exceeds 1e-4 (vec=%v)", j, diff, vec)
		}
	}
	if _, err := store.GetVector(len(embeds)); !errors.Is(err, ErrVectorOutOfRange) {
		t.Fatalf("expected ErrVectorOutOfRange, got %v", err)
	}
}

func TestStoreIsLoaded(t *testing.T) {
	var s *Store
	if s.IsLoaded() {
		t.Fatalf("nil store should not report loaded")
	}
	embeds := [][]float32{{1, 0}, {0, 1}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if !store.IsLoaded() {
		t.Fatalf("expected built store to report loaded")
	}
}

func TestBuildComputesResiduals(t *testing.T) {
	embeds := [][]float32{
		{3, 0, 0, 0, 5},
		{0, 3, 0, 0, -5},
		{0, 0, 3, 0, 4},
		{0, 0, 0, 3, -4},
		{1, 1, 1, 1, 0},
	}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if len(store.residuals) != len(embeds) {
		t.Fatalf("expected %d residual norms, got %d", len(embeds), len(store.residuals))
	}
	var nonZero bool
	for _, r := range store.residuals {
		if r > 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatalf("expected at least one residual > 0, got %v", store.residuals)
	}
}

func TestDistanceBounds(t *testing.T) {
	embeds := [][]float32{
		{3, 0, 0, 0, 5},
		{0, 3, 0, 0, -5},
		{0, 0, 3, 0, 4},
		{0, 0, 0, 3, -4},
		{1, 1, 1, 1, 0},
	}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	query := []float32{0.5, 0.5, 0.5, 0.5, 0.5}
	bounds, err := store.DistanceBounds(query, []int{0, 1})
	if err != nil {
		t.Fatalf("distance bounds: %v", err)
	}
	if len(bounds) != 2 {
		t.Fatalf("expected 2 bounds, got %d", len(bounds))
	}
	yq, _, _, qr := store.projectComponentsWithResidual(query)
	for _, b := range bounds {
		if b.LeafID < 0 || b.LeafID >= len(store.indexY) {
			t.Fatalf("unexpected leaf id %d", b.LeafID)
		}
		lower := float32(math.Abs(float64(store.indexY[b.LeafID] - yq)))
		budget := qr + store.residualFor(b.LeafID)
		expectedUpper := lower + budget
		if math.Abs(float64(b.Lower-lower)) > 1e-5 {
			t.Fatalf("lower mismatch: got %.6f want %.6f", b.Lower, lower)
		}
		if math.Abs(float64(b.ResidualBudget-budget)) > 1e-5 {
			t.Fatalf("budget mismatch: got %.6f want %.6f", b.ResidualBudget, budget)
		}
		if math.Abs(float64(b.Upper-expectedUpper)) > 1e-5 {
			t.Fatalf("upper mismatch: got %.6f want %.6f", b.Upper, expectedUpper)
		}
	}
}

func TestSaveLoadDecode(t *testing.T) {
	embeds := [][]float32{{1, 2}, {2, 4}, {3, 6}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if err := store.Save(); err != nil {
		t.Fatalf("save err: %v", err)
	}
	s2, err := Load(opts.MetaPath)
	if err != nil {
		t.Fatalf("load err: %v", err)
	}
	if len(s2.residuals) != len(embeds) {
		t.Fatalf("expected %d residuals after load, got %d", len(embeds), len(s2.residuals))
	}
	vec := s2.Decode(1)
	if len(vec) != 2 || vec[1] == 0 {
		t.Fatalf("decode failed: %v", vec)
	}
}

func TestSavePersistsIndexSnapshot(t *testing.T) {
	embeds := [][]float32{{1, 2}, {2, 4}, {3, 6}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if err := store.Save(); err != nil {
		t.Fatalf("save err: %v", err)
	}
	info, err := os.Stat(opts.IndexPath)
	if err != nil {
		t.Fatalf("index snapshot missing: %v", err)
	}
	if want := int64(len(embeds) * 4); info.Size() != want {
		t.Fatalf("unexpected snapshot size: got %d want %d", info.Size(), want)
	}
	hashBytes, err := os.ReadFile(opts.IndexPath + ".sha256")
	if err != nil {
		t.Fatalf("hash file missing: %v", err)
	}
	if trimmed := strings.TrimSpace(string(hashBytes)); trimmed == "" {
		t.Fatalf("hash file empty")
	}
	if _, err := Load(opts.MetaPath); err != nil {
		t.Fatalf("load should succeed: %v", err)
	}
	if err := os.WriteFile(opts.IndexPath, []byte{1, 2, 3, 4}, 0o600); err != nil {
		t.Fatalf("failed to tamper snapshot: %v", err)
	}
	if _, err := Load(opts.MetaPath); err == nil {
		t.Fatalf("expected load failure after snapshot tamper")
	}
}

func TestRetrieveTokens(t *testing.T) {
	embeds := [][]float32{{1, 1}, {2, 2}, {3, 3}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	ids, err := store.RetrieveTokens([]float32{3, 3}, 1)
	if err != nil || len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("retrieve tokens failed: %v %v", ids, err)
	}
}

func TestCbCrCacheRespectsConfig(t *testing.T) {
	viper.Reset()
	viper.Set("WARP_CBCR_CACHE_SIZE", "321")
	t.Cleanup(viper.Reset)
	embeds := [][]float32{{1, 2, 3}, {4, 5, 6}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp_cache.gob"))
	opts.EnableMemvid = false
	opts.WarmCache = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if store.cbcrCache == nil {
		t.Fatalf("expected cbcr cache to be initialised when WarmCache is true")
	}
	stats := store.cbcrCache.Stats()
	if stats.Capacity != 321 {
		t.Fatalf("unexpected cbcr cache capacity: got %d want %d", stats.Capacity, 321)
	}
}

func TestConfigTuningOverridesDefaults(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("WARP_CANDIDATE_MULTIPLIER", "9")
	viper.Set("WARP_TAU_FLOOR", "0.25")
	viper.Set("WARP_TAU_SCALE", "1.8")
	viper.Set("WARP_TAU_ALPHA", "0.45")
	viper.Set("WARP_TAU_ADAPTIVE", "false")
	viper.Set("WARP_LOG_LEVEL", "debug")
	viper.Set("WARP_GPU_SIGNAL_TTL", "9s")

	embeds := [][]float32{{1, 1, 1}, {2, 2, 2}, {3, 3, 3}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp_config.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if store.candidateInflate != 9 {
		t.Fatalf("candidateInflate mismatch: got %d want %d", store.candidateInflate, 9)
	}
	if diff := math.Abs(float64(store.tauFloor) - 0.25); diff > 1e-6 {
		t.Fatalf("tauFloor mismatch: got %.4f want 0.25 (diff %.6f)", store.tauFloor, diff)
	}
	if diff := math.Abs(float64(store.tauScale) - 1.8); diff > 1e-6 {
		t.Fatalf("tauScale mismatch: got %.4f want 1.8 (diff %.6f)", store.tauScale, diff)
	}
	if store.cfg == nil {
		t.Fatalf("expected config to be loaded")
	}
	if store.cfg.LogLevel != "DEBUG" {
		t.Fatalf("log level mismatch: got %s want DEBUG", store.cfg.LogLevel)
	}
	if diff := math.Abs(float64(store.tauAlpha) - 0.45); diff > 1e-6 {
		t.Fatalf("tauAlpha mismatch: got %.4f want 0.45 (diff %.6f)", store.tauAlpha, diff)
	}
	if store.tauAdaptive {
		t.Fatalf("expected tauAdaptive override to false")
	}
	if store.signalsTTL != 9*time.Second {
		t.Fatalf("signalsTTL mismatch: got %s want 9s", store.signalsTTL)
	}
}

func TestRetrieveTokensCapturesBounds(t *testing.T) {
	embeds := [][]float32{
		{3, 0, 0, 0, 5},
		{0, 3, 0, 0, -5},
		{0, 0, 3, 0, 4},
		{0, 0, 0, 3, -4},
		{1, 1, 1, 1, 0},
	}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	query := []float32{0.1, 0.2, 0.3, 0.4, 0.5}
	if _, err := store.RetrieveTokens(query, 2); err != nil {
		t.Fatalf("retrieve tokens err: %v", err)
	}
	bounds := store.LastCandidateBounds()
	if len(bounds) == 0 {
		t.Fatalf("expected candidate bounds to be recorded")
	}
	_, _, _, qr := store.projectComponentsWithResidual(query)
	cands := store.LastCandidates()
	for i, b := range bounds {
		if i >= len(cands) {
			break
		}
		cand := cands[i]
		if math.Abs(float64(b.Lower-cand.Distance)) > 1e-5 {
			t.Fatalf("lower mismatch: got %.6f want %.6f", b.Lower, cand.Distance)
		}
		budget := qr + store.maxResidualForTokens(cand.Tokens)
		if math.Abs(float64(b.ResidualBudget-budget)) > 1e-5 {
			t.Fatalf("budget mismatch: got %.6f want %.6f", b.ResidualBudget, budget)
		}
	}
}

func TestQueryErrorCases(t *testing.T) {
	embeds := [][]float32{{1, 1}, {2, 2}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if _, err := store.Query([]float32{1, 1}, 0); err == nil {
		t.Fatalf("expected error for k")
	}
	store.tree = nil
	if _, err := store.RetrieveTokens([]float32{1, 1}, 1); err == nil {
		t.Fatalf("expected error for missing tree")
	}
	store.metaPath = ""
	if err := store.Save(); err == nil {
		t.Fatalf("expected save error")
	}
}

func TestAdjustCandidateMultiplier(t *testing.T) {
	tests := []struct {
		name     string
		base     int
		mode     string
		expected int
	}{
		{"balanced_keeps_base", 5, "balanced", 5},
		{"performance_increases", 5, "performance", 6},
		{"eco_decreases", 5, "eco", 4},
		{"unknown_mode_no_change", 7, "foobar", 7},
		{"min_clamped", 1, "eco", 1},
		{"step_floor", 6, "eco", 5},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			profile := energy.ParseProfile(tc.mode)
			if got := profile.AdjustCandidateMultiplier(tc.base); got != tc.expected {
				t.Fatalf("AdjustCandidateMultiplier(%d, %q) = %d, want %d", tc.base, tc.mode, got, tc.expected)
			}
		})
	}
}

func TestVideoArtifactsAndHash(t *testing.T) {
	embeds := [][]float32{{1, 0}, {0, 1}, {1, 1}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if store.videoHash == "" {
		t.Fatalf("expected video hash to be recorded")
	}
	info, err := os.Stat(opts.VideoPath)
	if err != nil {
		t.Fatalf("video file missing: %v", err)
	}
	if info.Size() == 0 {
		t.Fatalf("video file empty")
	}
	if _, err := os.Stat(opts.VideoPath + ".sha256"); err != nil {
		t.Fatalf("checksum file missing: %v", err)
	}
	backupDir := opts.VideoPath + ".bak"
	entries, err := os.ReadDir(backupDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected backup artefact, got err=%v len=%d", err, len(entries))
	}
}

func TestUpdateFromBatchRecomputesMean(t *testing.T) {
	embeds := [][]float32{{1, 2}, {2, 4}, {3, 6}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	origMean := append([]float64(nil), store.mean...)
	newEmbeds := [][]float32{{10, 20}, {8, 16}}
	if err := store.UpdateFromBatch(newEmbeds, 0.5); err != nil {
		t.Fatalf("update from batch err: %v", err)
	}
	if equalFloat64Slices(origMean, store.mean) {
		t.Fatalf("expected mean to change after update")
	}
	if len(store.cbcrQuant) != len(store.indexY)*2 {
		t.Fatalf("expected quantised residuals to refresh, got %d", len(store.cbcrQuant))
	}
}

func TestRefineWithExactRawVectors(t *testing.T) {
	embeds := [][]float32{{0, 0}, {1, 1}, {5, 5}}
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp_exact.gob"))
	opts.EnableMemvid = false
	opts.EnablePQ = false
	opts.EnableRawVectors = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if !store.HasRawVectors() {
		t.Fatalf("expected raw vectors to be available")
	}
	if got := store.RefinementMode(); got != "exact" {
		t.Fatalf("RefinementMode = %q, want exact", got)
	}
	ids := []int{0, 1, 2}
	res, err := store.Refine([]float32{0.9, 1.1}, ids, 1)
	if err != nil {
		t.Fatalf("Refine error: %v", err)
	}
	if len(res) != 1 || res[0] != 1 {
		t.Fatalf("expected nearest id 1, got %v", res)
	}
	if store.rawVectorsPath == "" {
		t.Fatalf("expected raw vectors path to be recorded")
	}
	if _, err := os.Stat(store.rawVectorsPath); err != nil {
		t.Fatalf("raw vectors file missing at %s: %v", store.rawVectorsPath, err)
	}
}

func TestRefineUsesCbCrForOrdering(t *testing.T) {
	store := &Store{
		mean:   []float64{0, 0},
		u1:     []float64{1, 0},
		u2:     []float64{0, 1},
		indexY: []float32{0, 0, 0},
		cbcrLocal: [][2]float32{
			{0, 0},
			{1, 0},
			{-1, 0},
		},
	}
	store.rebuildSortedIndex()
	ids := []int{0, 1, 2}
	res, err := store.Refine([]float32{0, 1}, ids, 1)
	if err != nil {
		t.Fatalf("refine err: %v", err)
	}
	if len(res) != 1 || res[0] != 1 {
		t.Fatalf("expected residual-driven reorder, got %v", res)
	}
}

func TestRefineFallsBackToOriginalOrderWithoutResiduals(t *testing.T) {
	store := &Store{
		mean:   []float64{0},
		u1:     []float64{1},
		indexY: []float32{-1, 1},
	}
	store.rebuildSortedIndex()
	ids := []int{1, 0}
	res, err := store.Refine([]float32{0}, ids, 2)
	if err != nil {
		t.Fatalf("refine err: %v", err)
	}
	if len(res) != 2 || res[0] != 1 || res[1] != 0 {
		t.Fatalf("expected original order, got %v", res)
	}
}

func TestRefineWithPQExactRerank(t *testing.T) {
	store := buildPQTestStore(2)
	queryVec := []float32{1.1}
	ids := []int{0, 1, 2}

	res, err := store.refineWithPQ(queryVec, ids, 3)
	if err != nil {
		t.Fatalf("refineWithPQ err: %v", err)
	}
	if exact, err := store.refineWithYCbCr(queryVec, []int{1, 2}, 2); err != nil {
		t.Fatalf("refineWithYCbCr err: %v", err)
	} else {
		if len(exact) != 2 || exact[0] != 2 || exact[1] != 1 {
			t.Fatalf("exact rerank subset = %v, want [2 1]", exact)
		}
	}
	expected := []int{2, 1, 0}
	if len(res) != len(expected) {
		t.Fatalf("expected %d results, got %d (%v)", len(expected), len(res), res)
	}
	for i, id := range expected {
		if res[i] != id {
			t.Fatalf("reranked[%d]=%d, want %d (full=%v)", i, res[i], id, res)
		}
	}
}

func TestRefineWithPQExactRerankDisabled(t *testing.T) {
	store := buildPQTestStore(0)
	queryVec := []float32{1.1}
	ids := []int{0, 1, 2}

	res, err := store.refineWithPQ(queryVec, ids, 3)
	if err != nil {
		t.Fatalf("refineWithPQ err: %v", err)
	}
	expected := []int{1, 2, 0}
	for i, id := range expected {
		if res[i] != id {
			t.Fatalf("without rerank[%d]=%d, want %d (full=%v)", i, res[i], id, res)
		}
	}
}

func TestRetrieveTokensAppliesRefineOrdering(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp_refine_order.gob"))
	opts.EnableMemvid = false
	store, err := BuildWithOptions(opts, [][]float32{
		{0, 0},
		{0, 1},
		{1, 0},
	})
	if err != nil {
		t.Fatalf("build err: %v", err)
	}

	if len(store.tree.Leaves) == 0 || len(store.tree.Leaves[0].Tokens) < 2 {
		t.Fatalf("expected at least two tokens in first leaf")
	}
	leaf := store.tree.Leaves[0]
	leaf.Tokens[0], leaf.Tokens[1] = leaf.Tokens[1], leaf.Tokens[0]
	if len(leaf.Y) >= 2 {
		leaf.Y[0], leaf.Y[1] = leaf.Y[1], leaf.Y[0]
	}

	query := []float32{0, 0.9}
	result, err := store.RetrieveTokens(query, 2)
	if err != nil {
		t.Fatalf("retrieve tokens err: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 results, got %d", len(result))
	}

	distances := make([]float64, len(result))
	for i, id := range result {
		vec := store.Decode(id)
		if len(vec) != len(query) {
			t.Fatalf("decoded vector length mismatch (%d vs %d)", len(vec), len(query))
		}
		var d float64
		for j := range vec {
			diff := float64(query[j] - vec[j])
			d += diff * diff
		}
		distances[i] = d
	}
	if !sort.Float64sAreSorted(distances) {
		t.Fatalf("distances not sorted ascending: %v (ids=%v)", distances, result)
	}
}

func TestAddEmbeddingUpdatesIndexes(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultBuildOptions(filepath.Join(dir, "warp_add_embed.gob"))
	opts.EnableMemvid = false
	opts.EnablePQ = true
	opts.PQSub = 1
	store, err := BuildWithOptions(opts, [][]float32{
		{0, 0, 0},
		{1, 0, 0},
		{0, 1, 0},
	})
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if !store.HasAVQ() {
		t.Fatalf("expected store to have AVQ data after build")
	}

	newVec := []float32{0, 0, 1}
	newID, err := store.AddEmbedding(newVec, "new-doc")
	if err != nil {
		t.Fatalf("AddEmbedding err: %v", err)
	}
	if newID != 3 {
		t.Fatalf("expected new id 3, got %d", newID)
	}

	yExp, cbExp, crExp := store.projectComponents(newVec)
	if diff := math.Abs(float64(store.indexY[newID] - yExp)); diff > 1e-4 {
		t.Fatalf("indexY mismatch: got %.6f want %.6f (diff %.6f)", store.indexY[newID], yExp, diff)
	}
	if len(store.cbcrLocal) <= newID {
		t.Fatalf("cbcrLocal not updated for new id")
	}
	pair := store.cbcrLocal[newID]
	if diff := math.Abs(float64(pair[0] - cbExp)); diff > 1e-4 {
		t.Fatalf("cb mismatch: got %.6f want %.6f (diff %.6f)", pair[0], cbExp, diff)
	}
	if diff := math.Abs(float64(pair[1] - crExp)); diff > 1e-4 {
		t.Fatalf("cr mismatch: got %.6f want %.6f (diff %.6f)", pair[1], crExp, diff)
	}

	if store.docMetadata[newID] != "new-doc" {
		t.Fatalf("doc metadata not recorded, got %q", store.docMetadata[newID])
	}

	block := store.tree.Retrieve(newID)
	found := false
	for _, tok := range block {
		if tok == newID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("context tree missing new token in block %v", block)
	}

	if store.HasAVQ() {
		t.Fatalf("expected AVQ to be disabled after dynamic update")
	}
	if len(store.pqCodes) != len(store.indexY) {
		t.Fatalf("pqCodes length mismatch after update")
	}
	if store.graphFrontend != nil {
		t.Fatalf("graph front-end should be reset after dynamic addition")
	}
	if len(store.sortedIDs) != len(store.indexY) {
		t.Fatalf("sorted index not rebuilt")
	}

}

func TestAdjustTauAdaptive(t *testing.T) {
	store := &Store{
		refineThreshold: 0.15,
		tauFloor:        0.08,
		tauScale:        1.5,
		tauAdaptive:     true,
		tauAlpha:        0.5,
	}
	store.SetEnergyMode("performance")
	tight := store.adjustTau([]float32{0.12, 0.14, 0.16, 0.2}, 0.02)
	if tight <= 0 {
		t.Fatalf("expected positive tau, got %.4f", tight)
	}
	store.SetEnergyMode("eco")
	relaxed := store.adjustTau([]float32{0.12, 0.14, 0.16, 0.2}, 0.02)
	if relaxed <= tight {
		t.Fatalf("expected relaxed tau > %.4f, got %.4f", tight, relaxed)
	}
	store.candMu.RLock()
	if got := len(store.lastYDistances); got != 4 {
		store.candMu.RUnlock()
		t.Fatalf("expected 4 distances tracked, got %d", got)
	}
	store.candMu.RUnlock()
}

func equalFloat64Slices(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-9 {
			return false
		}
	}
	return true
}

func buildPQTestStore(rerankTop int) *Store {
	refiner := &pqRefiner{
		dims:    1,
		m:       1,
		k:       3,
		subDims: 1,
		codebooks: [][][]float32{
			{
				{0},
				{1},
				{2},
			},
		},
	}
	return &Store{
		pqRefiner: refiner,
		pqCodes: [][]uint8{
			{0},
			{1},
			{2},
		},
		cfg:    &Config{ANNExactRerankTop: rerankTop},
		mean:   []float64{0},
		u1:     []float64{1},
		indexY: []float32{0, 2.0, 1.0},
		cbcrLocal: [][2]float32{
			{0, 0},
			{0, 0},
			{0, 0},
		},
		sortedIDs: []int{0, 1, 2},
	}
}
