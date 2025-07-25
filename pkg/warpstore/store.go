package warpstore

import "sort"

// Store manages compressed embeddings using the Warp-Core pipeline.
type Store struct {
	path   string
	indexY []float32
}

// Build creates a new store from the given embeddings. This stub performs no
// actual compression yet but keeps the API stable for future iterations.
func Build(path string, embeds [][]float32) (*Store, error) {
	s := &Store{path: path, indexY: make([]float32, len(embeds))}
	for i, e := range embeds {
		var sum float32
		for _, v := range e {
			sum += v
		}
		if len(e) > 0 {
			s.indexY[i] = sum / float32(len(e))
		}
	}
	return s, nil
}

// Query searches the Y-channel index and returns the candidate IDs. The
// refinement stage is not implemented in this stub.
func (s *Store) Query(query []float32, k int) ([]int, error) {
	if s == nil {
		return nil, nil
	}
	var sum float32
	for _, v := range query {
		sum += v
	}
	if len(query) == 0 {
		return nil, nil
	}
	yq := sum / float32(len(query))
	type pair struct {
		id   int
		diff float32
	}
	cand := make([]pair, len(s.indexY))
	for i, y := range s.indexY {
		diff := y - yq
		if diff < 0 {
			diff = -diff
		}
		cand[i] = pair{id: i, diff: diff}
	}
	sort.Slice(cand, func(i, j int) bool { return cand[i].diff < cand[j].diff })
	if k > len(cand) {
		k = len(cand)
	}
	res := make([]int, k)
	for i := 0; i < k; i++ {
		res[i] = cand[i].id
	}
	return res, nil
}
