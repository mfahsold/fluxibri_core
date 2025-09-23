// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_hnsw

package memvid

type hnswIndex struct{}

// newHNSW returns a dummy index when the memvid_hnsw build tag is not set.
func newHNSW(m int) *hnswIndex                      { return newHNSWMetric(m, "L2") }
func newHNSWMetric(m int, metric string) *hnswIndex { return &hnswIndex{} }

var _ = newHNSW

// Add is a no-op in the stub implementation.
func (h *hnswIndex) Add(id int, vec []float64) {}

// Search returns no results because indexing is disabled.
func (h *hnswIndex) Search(vec []float64, k int) []int { return nil }
