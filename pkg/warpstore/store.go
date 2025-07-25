package warpstore

import "sort"

// Store manages compressed embeddings using the Warp-Core pipeline.
type Store struct {
	path   string
	u1     []float64
	indexY []float32
}

// Build creates a new store from the given embeddings. This stub performs no
// actual compression yet but keeps the API stable for future iterations.
func Build(path string, embeds [][]float32) (*Store, error) {
	u1, err := firstComponent(embeds)
	if err != nil {
		return nil, err
	}
	s := &Store{path: path, u1: u1, indexY: make([]float32, len(embeds))}
	for i, e := range embeds {
		var y float64
		for j, v := range e {
			if j < len(u1) {
				y += float64(v) * u1[j]
			}
		}
		s.indexY[i] = float32(y)
	}
	return s, nil
}

// Query searches the Y-channel index and returns the candidate IDs. The
// refinement stage is not implemented in this stub.
func (s *Store) Query(query []float32, k int) ([]int, error) {
	if s == nil || len(s.u1) == 0 {
		return nil, nil
	}
	var yq float64
	for i, v := range query {
		if i < len(s.u1) {
			yq += float64(v) * s.u1[i]
		}
	}
	yqf := float32(yq)
	type pair struct {
		id   int
		diff float32
	}
	cand := make([]pair, len(s.indexY))
	for i, y := range s.indexY {
		diff := y - yqf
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
