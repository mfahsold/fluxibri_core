//go:build !memvid_hnsw

package memvid

type hnswIndex struct{}

func newHNSW(m int) *hnswIndex { return &hnswIndex{} }

func (h *hnswIndex) Add(id int, vec []float64) {}

func (h *hnswIndex) Search(vec []float64, k int) []int { return nil }
