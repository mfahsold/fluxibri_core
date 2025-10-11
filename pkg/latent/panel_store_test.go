package latent

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// TestNewLatentPanel verifies panel creation with valid parameters.
func TestNewLatentPanel(t *testing.T) {
	panel := NewLatentPanel("session-123", 64, 256)

	if panel.SessionID != "session-123" {
		t.Errorf("SessionID = %q, want %q", panel.SessionID, "session-123")
	}
	if panel.Capacity != 64 {
		t.Errorf("Capacity = %d, want 64", panel.Capacity)
	}
	if panel.VectorDim != 256 {
		t.Errorf("VectorDim = %d, want 256", panel.VectorDim)
	}
	if len(panel.Vectors) != 0 {
		t.Errorf("Initial Vectors length = %d, want 0", len(panel.Vectors))
	}
	if panel.Version != 0 {
		t.Errorf("Initial Version = %d, want 0", panel.Version)
	}
}

// TestNewLatentPanelInvalidParams verifies panic on invalid parameters.
func TestNewLatentPanelInvalidParams(t *testing.T) {
	tests := []struct {
		name      string
		capacity  int
		vectorDim int
		wantPanic bool
	}{
		{"zero capacity", 0, 256, true},
		{"negative capacity", -1, 256, true},
		{"huge capacity", 2000, 256, true},
		{"zero vectorDim", 64, 0, true},
		{"negative vectorDim", 64, -1, true},
		{"huge vectorDim", 64, 3000, true},
		{"valid params", 64, 256, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				r := recover()
				if tt.wantPanic && r == nil {
					t.Errorf("expected panic, got none")
				}
				if !tt.wantPanic && r != nil {
					t.Errorf("unexpected panic: %v", r)
				}
			}()

			_ = NewLatentPanel("test", tt.capacity, tt.vectorDim)
		})
	}
}

// TestPanelAdd verifies adding vectors to panel.
func TestPanelAdd(t *testing.T) {
	panel := NewLatentPanel("session-123", 3, 4) // Small panel for testing

	vec1 := []float32{1.0, 2.0, 3.0, 4.0}
	meta1 := PanelMeta{Source: "warp_chunk", Score: 0.95}

	// Add first vector
	if err := panel.Add(vec1, meta1); err != nil {
		t.Fatalf("Add(vec1) failed: %v", err)
	}

	if len(panel.Vectors) != 1 {
		t.Errorf("Vectors length = %d, want 1", len(panel.Vectors))
	}
	if len(panel.Metadata) != 1 {
		t.Errorf("Metadata length = %d, want 1", len(panel.Metadata))
	}
	if panel.Version != 1 {
		t.Errorf("Version = %d, want 1", panel.Version)
	}

	// Verify vector copied (not aliased)
	if &vec1[0] == &panel.Vectors[0][0] {
		t.Error("Vector not copied, shares memory with input")
	}

	// Add more vectors until capacity
	vec2 := []float32{5.0, 6.0, 7.0, 8.0}
	vec3 := []float32{9.0, 10.0, 11.0, 12.0}
	panel.Add(vec2, PanelMeta{Source: "question"})
	panel.Add(vec3, PanelMeta{Source: "answer"})

	if len(panel.Vectors) != 3 {
		t.Errorf("Vectors length = %d, want 3", len(panel.Vectors))
	}

	// Attempt to add beyond capacity
	vec4 := []float32{13.0, 14.0, 15.0, 16.0}
	err := panel.Add(vec4, PanelMeta{Source: "latent_plan"})
	if err != ErrPanelFull {
		t.Errorf("Add beyond capacity returned %v, want ErrPanelFull", err)
	}
}

// TestPanelAddDimensionMismatch verifies error on wrong vector dimension.
func TestPanelAddDimensionMismatch(t *testing.T) {
	panel := NewLatentPanel("session-123", 64, 256)

	wrongVec := []float32{1.0, 2.0} // Only 2 dims, expected 256
	err := panel.Add(wrongVec, PanelMeta{Source: "test"})

	if err == nil {
		t.Fatal("Add with wrong dimension should fail")
	}
	if err != ErrDimensionMatch && fmt.Sprintf("%v", err) != fmt.Sprintf("%v: got 2, expected 256", ErrDimensionMatch) {
		t.Errorf("Add returned %v, want ErrDimensionMatch", err)
	}
}

// TestPanelSummarize verifies panel summarization (centroid computation).
func TestPanelSummarize(t *testing.T) {
	panel := NewLatentPanel("session-123", 10, 4)

	// Add 3 vectors: [1,1,1,1], [2,2,2,2], [3,3,3,3]
	// Expected centroid: [2,2,2,2]
	vecs := [][]float32{
		{1.0, 1.0, 1.0, 1.0},
		{2.0, 2.0, 2.0, 2.0},
		{3.0, 3.0, 3.0, 3.0},
	}
	for _, v := range vecs {
		panel.Add(v, PanelMeta{Source: "test"})
	}

	summary := panel.Summarize(1)
	if len(summary) != 1 {
		t.Fatalf("Summarize(1) returned %d vectors, want 1", len(summary))
	}

	centroid := summary[0]
	expected := []float32{2.0, 2.0, 2.0, 2.0}
	for i, val := range centroid {
		if val != expected[i] {
			t.Errorf("centroid[%d] = %f, want %f", i, val, expected[i])
		}
	}
}

// TestPanelSummarizeEmpty verifies empty panel returns nil.
func TestPanelSummarizeEmpty(t *testing.T) {
	panel := NewLatentPanel("session-123", 64, 256)
	summary := panel.Summarize(1)

	if summary != nil {
		t.Errorf("Summarize on empty panel returned %v, want nil", summary)
	}
}

func TestPanelSnapshot(t *testing.T) {
	panel := NewLatentPanel("session", 8, 4)
	vecs := [][]float32{{1, 2, 3, 4}, {2, 3, 4, 5}}
	for _, v := range vecs {
		if err := panel.Add(v, PanelMeta{Source: "test"}); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	ps, err := panel.Snapshot(PanelSnapshotOptions{Provider: "vulkan"})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(ps.Vector) != 4 {
		t.Fatalf("vector dim mismatch: %d", len(ps.Vector))
	}
	if err := ps.Validate(4); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

// TestPanelProject verifies JL random projection reduces dimensionality.
func TestPanelProject(t *testing.T) {
	panel := NewLatentPanel("session-123", 10, 8)

	// Add 2 vectors: [1,2,3,4,5,6,7,8], [8,7,6,5,4,3,2,1]
	vec1 := []float32{1, 2, 3, 4, 5, 6, 7, 8}
	vec2 := []float32{8, 7, 6, 5, 4, 3, 2, 1}
	panel.Add(vec1, PanelMeta{Source: "test1"})
	panel.Add(vec2, PanelMeta{Source: "test2"})

	// Project to 4 dimensions
	projected, err := panel.Project(4)
	if err != nil {
		t.Fatalf("Project failed: %v", err)
	}

	if projected.VectorDim != 4 {
		t.Errorf("Projected VectorDim = %d, want 4", projected.VectorDim)
	}
	if len(projected.Vectors) != 2 {
		t.Errorf("Projected Vectors length = %d, want 2", len(projected.Vectors))
	}
	if len(projected.Vectors[0]) != 4 {
		t.Errorf("Projected vector[0] length = %d, want 4", len(projected.Vectors[0]))
	}

	// Verify metadata copied
	if projected.Metadata[0].Source != "test1" {
		t.Errorf("Projected metadata[0].Source = %q, want %q", projected.Metadata[0].Source, "test1")
	}
}

// TestPanelProjectEmpty verifies error on empty panel.
func TestPanelProjectEmpty(t *testing.T) {
	panel := NewLatentPanel("session-123", 64, 256)
	_, err := panel.Project(128)

	if err != ErrEmptyPanel {
		t.Errorf("Project on empty panel returned %v, want ErrEmptyPanel", err)
	}
}

func TestProjectVectors(t *testing.T) {
	vectors := [][]float32{
		{1, 2, 3, 4},
		{4, 3, 2, 1},
	}
	projected, err := ProjectVectors(vectors, 2)
	if err != nil {
		t.Fatalf("ProjectVectors returned error: %v", err)
	}
	if len(projected) != len(vectors) {
		t.Fatalf("expected %d projected vectors, got %d", len(vectors), len(projected))
	}
	for i, vec := range projected {
		if len(vec) != 2 {
			t.Fatalf("projected[%d] has dim %d, want 2", i, len(vec))
		}
	}
}

func TestProjectVectorsMismatchedDim(t *testing.T) {
	vectors := [][]float32{
		{1, 2, 3},
		{1, 2},
	}
	if _, err := ProjectVectors(vectors, 2); err == nil {
		t.Fatalf("expected dimension mismatch error")
	}
}

// TestPanelExport verifies panel serialization to flat array.
func TestPanelExport(t *testing.T) {
	panel := NewLatentPanel("session-123", 10, 3)

	// Add 2 vectors: [1,2,3], [4,5,6]
	vec1 := []float32{1, 2, 3}
	vec2 := []float32{4, 5, 6}
	panel.Add(vec1, PanelMeta{Source: "test1"})
	panel.Add(vec2, PanelMeta{Source: "test2"})

	exported := panel.Export()

	// Expected format: [num_vectors=2, vector_dim=3, 1,2,3, 4,5,6]
	expected := []float32{2, 3, 1, 2, 3, 4, 5, 6}
	if len(exported) != len(expected) {
		t.Fatalf("Exported length = %d, want %d", len(exported), len(expected))
	}

	for i, val := range exported {
		if val != expected[i] {
			t.Errorf("exported[%d] = %f, want %f", i, val, expected[i])
		}
	}
}

// TestPanelExportEmpty verifies empty panel exports header only.
func TestPanelExportEmpty(t *testing.T) {
	panel := NewLatentPanel("session-123", 64, 256)
	exported := panel.Export()

	// Expected: [num_vectors=0, vector_dim=256]
	expected := []float32{0, 256}
	if len(exported) != len(expected) {
		t.Fatalf("Exported length = %d, want %d", len(exported), len(expected))
	}
	if exported[0] != 0 || exported[1] != 256 {
		t.Errorf("Exported = %v, want %v", exported, expected)
	}
}

func TestPanelPruneZeroClears(t *testing.T) {
	t.Parallel()

	panel := NewLatentPanel("session-prune-zero", 2, 3)
	if err := panel.Add([]float32{1, 2, 3}, PanelMeta{Score: 0.2}); err != nil {
		t.Fatalf("unexpected add error: %v", err)
	}
	if err := panel.Add([]float32{4, 5, 6}, PanelMeta{Score: 0.1}); err != nil {
		t.Fatalf("unexpected add error: %v", err)
	}

	panel.Prune(0)

	if len(panel.Vectors) != 0 {
		t.Fatalf("expected panel vectors cleared, got %d", len(panel.Vectors))
	}
	if len(panel.Metadata) != 0 {
		t.Fatalf("expected panel metadata cleared, got %d", len(panel.Metadata))
	}
}

func TestLatentPanelApplyDecay(t *testing.T) {
	t.Parallel()

	panel := NewLatentPanel("session-decay", 4, 2)
	if err := panel.Add([]float32{1, 2}, PanelMeta{Source: "question", Score: 1.0}); err != nil {
		t.Fatalf("add vector: %v", err)
	}
	if err := panel.Add([]float32{2, 4}, PanelMeta{Source: "answer", Score: 0.5}); err != nil {
		t.Fatalf("add vector: %v", err)
	}

	prevVersion := panel.Version
	panel.ApplyDecay(0.5)

	if panel.Version != prevVersion+1 {
		t.Fatalf("expected version increment after decay, got %d want %d", panel.Version, prevVersion+1)
	}
	if got := panel.Vectors[0]; got[0] != 0.5 || got[1] != 1.0 {
		t.Fatalf("vector[0] not decayed, got %v", got)
	}
	if got := panel.Vectors[1]; got[0] != 1.0 || got[1] != 2.0 {
		t.Fatalf("vector[1] not decayed, got %v", got)
	}
	if score := panel.Metadata[1].Score; score >= 0.5 {
		t.Fatalf("metadata score not decayed: %.3f", score)
	}

	panel.ApplyDecay(1.5)  // no-op
	panel.ApplyDecay(-0.1) // no-op
}

// TestPanelStoreGetOrCreate verifies panel creation and retrieval.
func TestPanelStoreGetOrCreate(t *testing.T) {
	store := NewPanelStore(100)

	// First access: creates new panel
	panel1 := store.GetOrCreate("session-1", 64, 256)
	if panel1.SessionID != "session-1" {
		t.Errorf("panel1.SessionID = %q, want %q", panel1.SessionID, "session-1")
	}

	// Second access: returns same panel
	panel2 := store.GetOrCreate("session-1", 64, 256)
	if panel1 != panel2 {
		t.Error("GetOrCreate returned different panel for same session")
	}

	// Check stats: 1 hit, 1 miss
	size, maxSize, hitRate := store.Stats()
	if size != 1 {
		t.Errorf("Stats size = %d, want 1", size)
	}
	if maxSize != 100 {
		t.Errorf("Stats maxSize = %d, want 100", maxSize)
	}
	if hitRate != 0.5 { // 1 miss + 1 hit = 50%
		t.Errorf("Stats hitRate = %f, want 0.5", hitRate)
	}
}

// TestPanelStoreEviction verifies LRU eviction at capacity.
func TestPanelStoreEviction(t *testing.T) {
	store := NewPanelStore(2) // Tiny store for testing

	// Add 3 panels: session-1, session-2, session-3
	// session-1 should be evicted (oldest)
	store.GetOrCreate("session-1", 64, 256)
	time.Sleep(1 * time.Millisecond) // Ensure different timestamps
	store.GetOrCreate("session-2", 64, 256)
	time.Sleep(1 * time.Millisecond)
	store.GetOrCreate("session-3", 64, 256)

	// Check size: should be 2 (maxSize)
	size, _, _ := store.Stats()
	if size != 2 {
		t.Errorf("Stats size = %d, want 2", size)
	}

	// Try to get session-1: should fail (evicted)
	_, err := store.Get("session-1")
	if err != ErrPanelNotFound {
		t.Errorf("Get(session-1) returned %v, want ErrPanelNotFound", err)
	}

	// session-2 and session-3 should still exist
	_, err = store.Get("session-2")
	if err != nil {
		t.Errorf("Get(session-2) failed: %v", err)
	}
	_, err = store.Get("session-3")
	if err != nil {
		t.Errorf("Get(session-3) failed: %v", err)
	}
}

// TestPanelStoreConcurrency verifies thread-safe concurrent access.
func TestPanelStoreConcurrency(t *testing.T) {
	store := NewPanelStore(100)
	numGoroutines := 10
	numOpsPerGoroutine := 100

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer wg.Done()

			sessionID := fmt.Sprintf("session-%d", id)
			for j := 0; j < numOpsPerGoroutine; j++ {
				panel := store.GetOrCreate(sessionID, 64, 256)

				vec := make([]float32, 256)
				vec[0] = float32(j)
				panel.Add(vec, PanelMeta{Source: "concurrent"})

				store.Update(sessionID, panel)
			}
		}(i)
	}

	wg.Wait()

	// Verify all sessions created
	size, _, _ := store.Stats()
	if size != numGoroutines {
		t.Errorf("Stats size = %d, want %d", size, numGoroutines)
	}

	// Verify panel state (all should have numOpsPerGoroutine vectors or capacity)
	for i := 0; i < numGoroutines; i++ {
		panel, err := store.Get(fmt.Sprintf("session-%d", i))
		if err != nil {
			t.Errorf("Get(session-%d) failed: %v", i, err)
			continue
		}

		expectedLen := numOpsPerGoroutine
		if expectedLen > 64 {
			expectedLen = 64 // Capacity limit
		}
		if len(panel.Vectors) != expectedLen {
			t.Errorf("panel session-%d has %d vectors, want %d", i, len(panel.Vectors), expectedLen)
		}
	}
}

func TestPanelStoreRedisPersistence(t *testing.T) {
	mini := miniredis.RunT(t)
	defer mini.Close()

	client := redis.NewClient(&redis.Options{Addr: mini.Addr()})
	store := NewPanelStore(1, WithRedisPersistence(client, time.Hour))

	panel := store.GetOrCreate("session-persist", 4, 3)
	vec := []float32{1, 2, 3}
	if err := panel.Add(vec, PanelMeta{Source: "test"}); err != nil {
		t.Fatalf("Add returned error: %v", err)
	}
	if err := store.Update("session-persist", panel); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	store.GetOrCreate("session-other", 4, 3)

	key := "session:session-persist:panel"
	if !mini.Exists(key) {
		t.Fatalf("expected persisted key %s to exist", key)
	}

	rehydrated := store.GetOrCreate("session-persist", 4, 3)
	if len(rehydrated.Vectors) != 1 {
		t.Fatalf("rehydrated panel vector count = %d, want 1", len(rehydrated.Vectors))
	}
	if got := rehydrated.Metadata[0].Source; got != "test" {
		t.Fatalf("rehydrated metadata source = %q, want 'test'", got)
	}
}

// TestPanelStoreUpdate verifies updating an existing panel.
func TestPanelStoreUpdate(t *testing.T) {
	store := NewPanelStore(100)

	// Create panel
	panel := store.GetOrCreate("session-1", 64, 256)
	vec := make([]float32, 256)
	vec[0] = 1.0
	panel.Add(vec, PanelMeta{Source: "test"})

	// Update panel
	vec[0] = 2.0
	panel.Add(vec, PanelMeta{Source: "test2"})
	err := store.Update("session-1", panel)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	// Verify update persisted
	retrieved, _ := store.Get("session-1")
	if len(retrieved.Vectors) != 2 {
		t.Errorf("Retrieved panel has %d vectors, want 2", len(retrieved.Vectors))
	}
	if retrieved.Vectors[1][0] != 2.0 {
		t.Errorf("Retrieved panel vectors[1][0] = %f, want 2.0", retrieved.Vectors[1][0])
	}
}

// BenchmarkPanelAdd measures Add() performance.
func BenchmarkPanelAdd(b *testing.B) {
	panel := NewLatentPanel("bench", 10000, 256)
	vec := make([]float32, 256)
	meta := PanelMeta{Source: "benchmark"}

	b.ResetTimer()
	for i := 0; i < b.N && i < 10000; i++ {
		panel.Add(vec, meta)
	}
}

// BenchmarkPanelSummarize measures Summarize() performance.
func BenchmarkPanelSummarize(b *testing.B) {
	panel := NewLatentPanel("bench", 1000, 256)
	vec := make([]float32, 256)

	// Populate panel
	for i := 0; i < 1000; i++ {
		panel.Add(vec, PanelMeta{Source: "benchmark"})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = panel.Summarize(1)
	}
}

// BenchmarkPanelProject measures Project() performance.
func BenchmarkPanelProject(b *testing.B) {
	panel := NewLatentPanel("bench", 100, 512)
	vec := make([]float32, 512)

	// Populate panel
	for i := 0; i < 100; i++ {
		panel.Add(vec, PanelMeta{Source: "benchmark"})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = panel.Project(256)
	}
}

// BenchmarkPanelStoreGetOrCreate measures concurrent store access.
func BenchmarkPanelStoreGetOrCreate(b *testing.B) {
	store := NewPanelStore(1000)

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			sessionID := fmt.Sprintf("session-%d", i%100)
			_ = store.GetOrCreate(sessionID, 64, 256)
			i++
		}
	})
}
