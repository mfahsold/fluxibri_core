//go:build memvid_hnsw || memvid_hnswlib

package memvid

// to32 converts a float64 slice to float32.
func to32(vec []float64) []float32 {
	res := make([]float32, len(vec))
	for i, v := range vec {
		res[i] = float32(v)
	}
	return res
}
