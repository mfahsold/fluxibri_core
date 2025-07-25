package warpstore

import (
	"errors"
	"math"

	"gonum.org/v1/gonum/mat"
)

// firstComponent returns the first principal component of the given embeddings.
// Embeddings must all share the same dimensionality. The result slice has the
// same length and is normalised to unit length.
func firstComponent(embeds [][]float32) ([]float64, error) {
	if len(embeds) == 0 {
		return nil, errors.New("no embeddings")
	}
	n := len(embeds)
	d := len(embeds[0])
	data := make([]float64, n*d)
	means := make([]float64, d)
	for i, e := range embeds {
		if len(e) != d {
			return nil, errors.New("dimension mismatch")
		}
		for j, v := range e {
			val := float64(v)
			data[i*d+j] = val
			means[j] += val
		}
	}
	for j := range means {
		means[j] /= float64(n)
	}
	for i := 0; i < n; i++ {
		for j := 0; j < d; j++ {
			data[i*d+j] -= means[j]
		}
	}
	m := mat.NewDense(n, d, data)
	var svd mat.SVD
	if ok := svd.Factorize(m, mat.SVDThin); !ok {
		return nil, errors.New("svd failed")
	}
	v := mat.NewDense(d, d, nil)
	svd.VTo(v)
	pc1 := make([]float64, d)
	var norm float64
	for i := 0; i < d; i++ {
		pc1[i] = v.At(i, 0)
		norm += pc1[i] * pc1[i]
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return nil, errors.New("zero norm")
	}
	for i := range pc1 {
		pc1[i] /= norm
	}
	return pc1, nil
}
