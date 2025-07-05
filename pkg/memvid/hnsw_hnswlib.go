//go:build memvid_hnswlib

package memvid

/*
#cgo LDFLAGS: -lhnswlib
#include <stdlib.h>
// placeholder API; real implementation lives in memvid-rs or a C wrapper around hnswlib
void* hnsw_new(int dim, int m) { return NULL; }
void hnsw_add(void* idx, int id, float* vec) {}
void hnsw_search(void* idx, float* query, int k, int* ids) {}
*/
import "C"
import "unsafe"

// hnswIndex wraps a C-based hnswlib structure.
type hnswIndex struct {
	idx unsafe.Pointer
	dim int
}

func newHNSW(m int) *hnswIndex {
	p := C.hnsw_new(C.int(0), C.int(m))
	return &hnswIndex{idx: p, dim: 0}
}

func (h *hnswIndex) Add(id int, vec []float64) {
	if h.idx == nil || len(vec) == 0 {
		return
	}
	v := to32(vec)
	C.hnsw_add(h.idx, C.int(id), (*C.float)(&v[0]))
}

func (h *hnswIndex) Search(vec []float64, k int) []int {
	if h.idx == nil || k <= 0 {
		return nil
	}
	v := to32(vec)
	ids := make([]C.int, k)
	C.hnsw_search(h.idx, (*C.float)(&v[0]), C.int(k), &ids[0])
	res := make([]int, k)
	for i := range ids {
		res[i] = int(ids[i])
	}
	return res
}
