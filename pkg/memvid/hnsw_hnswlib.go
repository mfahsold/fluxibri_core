// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo && memvid_hnswlib

package memvid

/*
#cgo CXXFLAGS: -std=c++11 -I${SRCDIR}/../../third_party/hnswlib_c -I${SRCDIR}/../../third_party/hnswlib_c/hnswlib
#cgo LDFLAGS: -lstdc++
#include "hnswlib_c.cpp"
*/
import "C"
import "unsafe"

type hnswIndex struct {
	ptr unsafe.Pointer
	m   int
	dim int
}

func newHNSW(m int) *hnswIndex                      { return &hnswIndex{m: m} }
func newHNSWMetric(m int, metric string) *hnswIndex { return &hnswIndex{m: m} }

func (h *hnswIndex) Add(id int, vec []float64) {
	if h.ptr == nil {
		h.dim = len(vec)
		h.ptr = C.hnsw_new(C.int(h.dim), C.int(10000), C.int(h.m), C.int(100))
	}
	fvec := make([]C.float, len(vec))
	for i, v := range vec {
		fvec[i] = C.float(v)
	}
	C.hnsw_add(h.ptr, (*C.float)(&fvec[0]), C.int(id))
}

func (h *hnswIndex) Search(vec []float64, k int) []int {
	if h.ptr == nil {
		return nil
	}
	fvec := make([]C.float, len(vec))
	for i, v := range vec {
		fvec[i] = C.float(v)
	}
	ids := make([]C.int, k)
	C.hnsw_search(h.ptr, (*C.float)(&fvec[0]), C.int(k), &ids[0])
	res := make([]int, k)
	for i, v := range ids {
		res[i] = int(v)
	}
	return res
}

func (h *hnswIndex) Close() { C.hnsw_free(h.ptr) }
