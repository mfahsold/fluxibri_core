// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_hnsw

package memvid

import "testing"

func TestHNSWDistanceMetric(t *testing.T) {
	hL2 := newHNSWMetric(2, "L2")
	hCos := newHNSWMetric(2, "COSINE")

	hL2.Add(0, []float64{50, 0})
	hL2.Add(1, []float64{0, 1})
	hCos.Add(0, []float64{50, 0})
	hCos.Add(1, []float64{0, 1})

	q := []float64{5, 0}
	if id := hL2.Search(q, 1)[0]; id != 1 {
		t.Fatalf("L2 expected doc 1 got %d", id)
	}
	if id := hCos.Search(q, 1)[0]; id != 0 {
		t.Fatalf("COSINE expected doc 0 got %d", id)
	}
}
