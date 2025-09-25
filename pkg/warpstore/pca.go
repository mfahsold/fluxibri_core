// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"errors"
	"math"

	"gonum.org/v1/gonum/mat"
)

// pcaComponents extracts the first n principal components from the given
// embeddings. The returned components are normalised to unit length.
func pcaComponents(embeds [][]float32, n int) ([][]float64, error) {
	if len(embeds) == 0 {
		return nil, errors.New("no embeddings")
	}
	if n <= 0 {
		return nil, errors.New("invalid component count")
	}
	if n > len(embeds[0]) {
		n = len(embeds[0])
	}
	rows := len(embeds)
	cols := len(embeds[0])
	if n > rows {
		n = rows
	}
	data := make([]float64, rows*cols)
	means := make([]float64, cols)
	for i, e := range embeds {
		if len(e) != cols {
			return nil, errors.New("dimension mismatch")
		}
		for j, v := range e {
			val := float64(v)
			data[i*cols+j] = val
			means[j] += val
		}
	}
	for j := range means {
		means[j] /= float64(rows)
	}
	for i := 0; i < rows; i++ {
		for j := 0; j < cols; j++ {
			data[i*cols+j] -= means[j]
		}
	}
	m := mat.NewDense(rows, cols, data)
	var svd mat.SVD
	if ok := svd.Factorize(m, mat.SVDThin); !ok {
		return nil, errors.New("svd failed")
	}
	k := rows
	if k > cols {
		k = cols
	}
	if n > k {
		n = k
	}
	v := mat.NewDense(cols, k, nil)
	svd.VTo(v)
	comps := make([][]float64, n)
	for i := 0; i < n; i++ {
		comp := make([]float64, cols)
		var norm float64
		for j := 0; j < cols; j++ {
			val := v.At(j, i)
			comp[j] = val
			norm += val * val
		}
		norm = math.Sqrt(norm)
		if norm == 0 {
			return nil, errors.New("zero norm")
		}
		for j := range comp {
			comp[j] /= norm
		}
		comps[i] = comp
	}
	return comps, nil
}
