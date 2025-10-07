// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package core

import (
	"errors"
	"testing"
)

func TestDefaultBuildOptions(t *testing.T) {
	opts := DefaultBuildOptions("/tmp/test.warp.gob")

	if opts.MetaPath != "/tmp/test.warp.gob" {
		t.Errorf("MetaPath = %q, want %q", opts.MetaPath, "/tmp/test.warp.gob")
	}

	if !opts.EnableMemvid {
		t.Error("EnableMemvid should be true by default")
	}

	if !opts.EnableIVF {
		t.Error("EnableIVF should be true by default")
	}

	if opts.PQSub != 16 {
		t.Errorf("PQSub = %d, want 16", opts.PQSub)
	}

	if opts.PQCentroids != 256 {
		t.Errorf("PQCentroids = %d, want 256", opts.PQCentroids)
	}

	if opts.NumWorkers != 0 {
		t.Errorf("NumWorkers = %d, want 0 (auto-detect)", opts.NumWorkers)
	}
}

func TestDefaultQueryOptions(t *testing.T) {
	opts := DefaultQueryOptions()

	if opts.CandidateInflate != 3 {
		t.Errorf("CandidateInflate = %d, want 3", opts.CandidateInflate)
	}

	if opts.Tau != 0 {
		t.Errorf("Tau = %f, want 0 (adaptive)", opts.Tau)
	}

	if !opts.EnableAdaptiveTau {
		t.Error("EnableAdaptiveTau should be true by default")
	}

	if opts.TauFloor != 0.01 {
		t.Errorf("TauFloor = %f, want 0.01", opts.TauFloor)
	}

	if opts.TauScale != 1.0 {
		t.Errorf("TauScale = %f, want 1.0", opts.TauScale)
	}

	if opts.RefineStrategy != "ycbcr" {
		t.Errorf("RefineStrategy = %q, want %q", opts.RefineStrategy, "ycbcr")
	}

	if opts.EnergyMode != "balanced" {
		t.Errorf("EnergyMode = %q, want %q", opts.EnergyMode, "balanced")
	}
}

func TestWrapError(t *testing.T) {
	baseErr := errors.New("base error")
	wrapped := WrapError(baseErr, "context")

	if wrapped == nil {
		t.Fatal("WrapError returned nil")
	}

	if !errors.Is(wrapped, baseErr) {
		t.Error("WrapError should preserve error chain")
	}

	// Test nil error
	if WrapError(nil, "context") != nil {
		t.Error("WrapError(nil) should return nil")
	}
}

func TestErrorCheckers(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		checker  func(error) bool
		expected bool
	}{
		{"IsNotLoaded with ErrNotLoaded", ErrNotLoaded, IsNotLoaded, true},
		{"IsNotLoaded with other error", ErrEmptyQuery, IsNotLoaded, false},
		{"IsDimensionMismatch with ErrDimensionMismatch", ErrDimensionMismatch, IsDimensionMismatch, true},
		{"IsDimensionMismatch with other error", ErrEmptyQuery, IsDimensionMismatch, false},
		{"IsCorruptedData with ErrCorruptedData", ErrCorruptedData, IsCorruptedData, true},
		{"IsCorruptedData with other error", ErrEmptyQuery, IsCorruptedData, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.checker(tt.err)
			if got != tt.expected {
				t.Errorf("checker(%v) = %v, want %v", tt.err, got, tt.expected)
			}
		})
	}

	// Test wrapped errors
	wrapped := WrapError(ErrNotLoaded, "context")
	if !IsNotLoaded(wrapped) {
		t.Error("IsNotLoaded should work with wrapped errors")
	}
}

func TestRefinementModeString(t *testing.T) {
	tests := []struct {
		mode RefinementMode
		want string
	}{
		{RefinementCPU, "cpu"},
		{RefinementGPU, "gpu"},
		{RefinementHybrid, "hybrid"},
		{RefinementMode(999), "unknown"},
	}

	for _, tt := range tests {
		got := tt.mode.String()
		if got != tt.want {
			t.Errorf("RefinementMode(%d).String() = %q, want %q", tt.mode, got, tt.want)
		}
	}
}

func TestBuildOptionsFieldTypes(t *testing.T) {
	opts := BuildOptions{
		MetaPath:     "/tmp/test",
		VideoPath:    "/tmp/video",
		SegmentDir:   "/tmp/segments",
		IndexPath:    "/tmp/index",
		EnableMemvid: true,
		EnablePQ:     false,
		PQSub:        16,
		PQCentroids:  256,
		PQUseRotate:  false,
		DocMetadata:  []string{"doc1", "doc2"},
		EnableIVF:    true,
		NumWorkers:   4,
		WarmCache:    true,
	}

	// Verify all fields are accessible
	if opts.MetaPath == "" {
		t.Error("MetaPath should not be empty")
	}
	if len(opts.DocMetadata) != 2 {
		t.Errorf("DocMetadata length = %d, want 2", len(opts.DocMetadata))
	}
}

func TestQueryOptionsFieldTypes(t *testing.T) {
	opts := QueryOptions{
		CandidateInflate:  5,
		Tau:               0.5,
		EnableAdaptiveTau: false,
		TauFloor:          0.01,
		TauScale:          1.5,
		TauAlpha:          0.2,
		RefineStrategy:    "pq",
		EnableGPU:         true,
		EnergyMode:        "performance",
	}

	// Verify all fields are accessible
	if opts.CandidateInflate != 5 {
		t.Errorf("CandidateInflate = %d, want 5", opts.CandidateInflate)
	}
	if opts.RefineStrategy != "pq" {
		t.Errorf("RefineStrategy = %q, want %q", opts.RefineStrategy, "pq")
	}
}
