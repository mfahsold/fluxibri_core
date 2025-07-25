package warpstore

import (
	"encoding/gob"
	"os"
	"sort"
)

// Store manages compressed embeddings using the Warp-Core pipeline.
type Store struct {
	path   string
	mean   []float64
	u1     []float64
	u2     []float64
	u3     []float64
	indexY []float32
	cbcr   [][2]float32
}

// diskStore mirrors Store with exported fields for gob encoding.
type diskStore struct {
	Mean   []float64
	U1     []float64
	U2     []float64
	U3     []float64
	IndexY []float32
	Cbcr   [][2]float32
}

// Build creates a new store from the given embeddings. This stub performs no
// actual compression yet but keeps the API stable for future iterations.
func Build(path string, embeds [][]float32) (*Store, error) {
	comps, err := pcaComponents(embeds, 3)
	if err != nil {
		return nil, err
	}
	mean := make([]float64, len(embeds[0]))
	for _, e := range embeds {
		for j, v := range e {
			mean[j] += float64(v)
		}
	}
	for j := range mean {
		mean[j] /= float64(len(embeds))
	}
	s := &Store{
		path:   path,
		mean:   mean,
		u1:     comps[0],
		indexY: make([]float32, len(embeds)),
		cbcr:   make([][2]float32, len(embeds)),
	}
	if len(comps) > 1 {
		s.u2 = comps[1]
	}
	if len(comps) > 2 {
		s.u3 = comps[2]
	}
	for i, e := range embeds {
		var y, cb, cr float64
		for j, v := range e {
			val := float64(v) - mean[j]
			if j < len(s.u1) {
				y += val * s.u1[j]
			}
			if j < len(s.u2) {
				cb += val * s.u2[j]
			}
			if j < len(s.u3) {
				cr += val * s.u3[j]
			}
		}
		s.indexY[i] = float32(y)
		s.cbcr[i] = [2]float32{float32(cb), float32(cr)}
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
			yq += (float64(v) - s.mean[i]) * s.u1[i]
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

// Save writes the store to its path using gob encoding.
func (s *Store) Save() error {
	if s.path == "" {
		return nil
	}
	f, err := os.Create(s.path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := gob.NewEncoder(f)
	ds := diskStore{
		Mean:   s.mean,
		U1:     s.u1,
		U2:     s.u2,
		U3:     s.u3,
		IndexY: s.indexY,
		Cbcr:   s.cbcr,
	}
	return enc.Encode(ds)
}

// Load reads a store from the given path.
func Load(path string) (*Store, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var ds diskStore
	if err := gob.NewDecoder(f).Decode(&ds); err != nil {
		return nil, err
	}
	s := &Store{
		path:   path,
		mean:   ds.Mean,
		u1:     ds.U1,
		u2:     ds.U2,
		u3:     ds.U3,
		indexY: ds.IndexY,
		cbcr:   ds.Cbcr,
	}
	return s, nil
}

// Decode reconstructs the embedding at id.
func (s *Store) Decode(id int) []float32 {
	if id < 0 || id >= len(s.indexY) {
		return nil
	}
	y := float64(s.indexY[id])
	cb := float64(s.cbcr[id][0])
	cr := float64(s.cbcr[id][1])
	out := make([]float32, len(s.mean))
	for j := range out {
		val := s.mean[j]
		if j < len(s.u1) {
			val += y * s.u1[j]
		}
		if j < len(s.u2) {
			val += cb * s.u2[j]
		}
		if j < len(s.u3) {
			val += cr * s.u3[j]
		}
		out[j] = float32(val)
	}
	return out
}
