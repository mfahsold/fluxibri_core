package warpstore

// Store manages compressed embeddings using the Warp-Core pipeline.
type Store struct {
	path   string
	indexY []float32
}

// Build creates a new store from the given embeddings. This stub performs no
// actual compression yet but keeps the API stable for future iterations.
func Build(path string, embeds [][]float32) (*Store, error) {
	return &Store{path: path}, nil
}

// Query searches the Y-channel index and returns the candidate IDs. The
// refinement stage is not implemented in this stub.
func (s *Store) Query(query []float32, k int) ([]int, error) {
	if s == nil {
		return nil, nil
	}
	return make([]int, 0, k), nil
}
