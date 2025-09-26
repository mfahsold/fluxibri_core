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

func TestBuildWithMemvidPersistsResiduals(t *testing.T) {
	embeds := [][]float32{{1, 0}, {0, 1}, {1, 1}}
	dir := t.TempDir()
	prevFactory := newMemvidStore
	defer func() { newMemvidStore = prevFactory }()
	var fake *fakeMemvidStore
	newMemvidStore = func(segmentDir, videoPath string) memvidAPI {
		fake = newFakeMemvidStore(segmentDir, videoPath)
		return fake
	}
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if store.cbcrLocal != nil {
		t.Fatalf("expected cbcrLocal to be nil when memvid succeeds")
	}
	if !store.MemvidEnabled() {
		t.Fatalf("expected memvid to be enabled")
	}
	if fake == nil {
		t.Fatalf("memvid factory not invoked")
	}
	if got := len(fake.segments); got != len(embeds) {
		t.Fatalf("expected %d residual segments, got %d", len(embeds), got)
	}
	for i := range embeds {
		seg := fake.Segment(i)
		if _, err := decodeResidual([]byte(seg)); err != nil {
			t.Fatalf("segment %d failed to decode: %v", i, err)
		}
	}
	decoded := store.Decode(2)
	for i, want := range embeds[2] {
		if math.Abs(float64(decoded[i]-want)) > 1e-5 {
			t.Fatalf("decode mismatch at %d: want %.6f got %.6f", i, want, decoded[i])
		}
	}
	store.cacheMu.RLock()
	if _, ok := store.cbcrCache[2]; !ok {
		store.cacheMu.RUnlock()
		t.Fatalf("expected residual 2 to be cached after decode")
	}
	store.cacheMu.RUnlock()
}

func TestRefineUsesBatchSegments(t *testing.T) {
	embeds := [][]float32{{1, 0}, {0, 1}, {1, 1}}
	dir := t.TempDir()
	prevFactory := newMemvidStore
	defer func() { newMemvidStore = prevFactory }()
	var fake *fakeMemvidStore
	newMemvidStore = func(segmentDir, videoPath string) memvidAPI {
		fake = newFakeMemvidStore(segmentDir, videoPath)
		return fake
	}
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if !store.MemvidEnabled() {
		t.Fatalf("expected memvid enabled")
	}
	ids := []int{0, 1, 2}
	if _, err := store.Refine([]float32{0.9, 0.2}, ids, 2); err != nil {
		t.Fatalf("refine err: %v", err)
	}
	if fake == nil {
		t.Fatalf("fake memvid not initialised")
	}
	if fake.segmentsCalls == 0 {
		t.Fatalf("expected batch Segments call, got 0")
	}
	if fake.segmentCalls != 0 {
		t.Fatalf("expected no individual Segment calls, got %d", fake.segmentCalls)
	}
}

func TestCBCRForIDsPartialMemvidFailure(t *testing.T) {
	embeds := [][]float32{{1, 0}, {0, 1}, {1, 1}}
	dir := t.TempDir()
	prevFactory := newMemvidStore
	defer func() { newMemvidStore = prevFactory }()
	var fake *fakeMemvidStore
	newMemvidStore = func(segmentDir, videoPath string) memvidAPI {
		fake = newFakeMemvidStore(segmentDir, videoPath)
		return fake
	}
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if fake == nil {
		t.Fatalf("expected fake memvid store")
	}
	fake.fail = map[int]bool{1: true}
	pairs, err := store.cbcrForIDsWithFetcher([]int{0, 1, 2}, nil)
	if err == nil {
		t.Fatalf("expected error when residual retrieval fails")
	}
	if _, ok := pairs[0]; !ok {
		t.Fatalf("expected residual for id 0")
	}
	if _, ok := pairs[1]; ok {
		t.Fatalf("did not expect residual for failed id 1")
	}
	if _, ok := pairs[2]; !ok {
		t.Fatalf("expected residual for id 2")
	}
}

func TestBuildFallsBackWhenMemvidFails(t *testing.T) {
	embeds := [][]float32{{1, 2, 3}, {4, 5, 7}, {6, 8, 9}}
	dir := t.TempDir()
	prevFactory := newMemvidStore
	defer func() { newMemvidStore = prevFactory }()
	newMemvidStore = func(segmentDir, videoPath string) memvidAPI {
		return &fakeMemvidStore{dir: segmentDir, video: videoPath, buildErr: errors.New("boom")}
	}
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if store.MemvidEnabled() {
		t.Fatalf("expected memvid to be disabled after build failure")
	}
	if store.memvidError == nil {
		t.Fatalf("expected memvid error to be recorded")
	}
	if store.cbcrLocal == nil {
		t.Fatalf("expected in-memory residuals to be retained")
	}
	decoded := store.Decode(0)
	if len(decoded) != len(embeds[0]) {
		t.Fatalf("decode length mismatch: %v", decoded)
	}
}

func TestLoadFailsWhenMemvidUnavailable(t *testing.T) {
	embeds := [][]float32{{1, 0}, {0, 1}, {1, 1}}
	dir := t.TempDir()
	prevFactory := newMemvidStore
	defer func() { newMemvidStore = prevFactory }()
	newMemvidStore = func(segmentDir, videoPath string) memvidAPI {
		return newFakeMemvidStore(segmentDir, videoPath)
	}
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = true
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if store.cbcrLocal != nil {
		t.Fatalf("expected memvid build to drop in-memory residuals")
	}
	if err := store.Save(); err != nil {
		t.Fatalf("save err: %v", err)
	}
	newMemvidStore = func(segmentDir, videoPath string) memvidAPI {
		return &fakeMemvidStore{dir: segmentDir, video: videoPath, loadErr: errors.New("load-fail")}
	}
	if _, err := Load(opts.MetaPath); err == nil {
		t.Fatalf("expected load to fail when memvid cannot be restored")
	}
}

func TestLoadFailsOnSegmentHashMismatch(t *testing.T) {
	embeds := [][]float32{{1, 0}, {0, 1}, {1, 1}}
	dir := t.TempDir()
	prevFactory := newMemvidStore
	defer func() { newMemvidStore = prevFactory }()
	newMemvidStore = func(segmentDir, videoPath string) memvidAPI {
		return newFakeMemvidStore(segmentDir, videoPath)
	}
	opts := DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	store, err := BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if !store.MemvidEnabled() {
		t.Fatalf("expected memvid to be enabled")
	}
	if err := store.Save(); err != nil {
		t.Fatalf("save err: %v", err)
	}
	entries, err := os.ReadDir(opts.SegmentDir)
	if err != nil {
		t.Fatalf("segment dir missing: %v", err)
	}
	if len(entries) == 0 {
		t.Fatalf("expected segment files")
	}
	target := filepath.Join(opts.SegmentDir, entries[0].Name())
	if err := os.WriteFile(target, []byte("corrupt"), 0o600); err != nil {
		t.Fatalf("failed to corrupt segment: %v", err)
	}
	if _, err := Load(opts.MetaPath); err == nil {
		t.Fatalf("expected load failure after segment corruption")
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

type fakeMemvidStore struct {
	dir           string
	video         string
	segments      []string
	buildErr      error
	loadErr       error
	loaded        bool
	segmentCalls  int
	segmentsCalls int
	fail          map[int]bool
}

func newFakeMemvidStore(dir, video string) *fakeMemvidStore {
	return &fakeMemvidStore{dir: dir, video: video}
}

func (f *fakeMemvidStore) Build() error {
	if f.buildErr != nil {
		return f.buildErr
	}
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	segs := make([]string, len(entries))
	for i, ent := range entries {
		data, err := os.ReadFile(filepath.Join(f.dir, ent.Name()))
		if err != nil {
			return err
		}
		segs[i] = string(data)
	}
	f.segments = segs
	f.loaded = true
	return nil
}

func (f *fakeMemvidStore) Load() error {
	if f.loadErr != nil {
		return f.loadErr
	}
	f.loaded = true
	return nil
}

func (f *fakeMemvidStore) Loaded() bool {
	return f.loaded
}

func (f *fakeMemvidStore) Segment(idx int) string {
	f.segmentCalls++
	if idx < 0 || idx >= len(f.segments) {
		return ""
	}
	if f.fail != nil && f.fail[idx] {
		return ""
	}
	return f.segments[idx]
}

func (f *fakeMemvidStore) Segments(ids []int) []string {
	f.segmentsCalls++
	if len(ids) == 0 {
		return nil
	}
	res := make([]string, len(ids))
	for i, id := range ids {
		if id < 0 || id >= len(f.segments) {
			continue
		}
		if f.fail != nil && f.fail[id] {
			res[i] = ""
			continue
		}
		res[i] = f.segments[id]
	}
	return res
}
