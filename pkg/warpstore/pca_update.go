// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"errors"
	"math"
	"math/rand"
	"time"

	"gonum.org/v1/gonum/mat"
)

// randomisedPCA computes the top-k principal components using a randomized SVD
// (Halko et al.) to accelerate incremental updates.
func randomisedPCA(data [][]float32, components int) ([]float64, [][]float64, error) {
	if len(data) == 0 {
		return nil, nil, errors.New("warpstore: randomisedPCA requires samples")
	}
	dim := len(data[0])
	if dim == 0 {
		return nil, nil, errors.New("warpstore: randomisedPCA zero dimension")
	}
	for _, vec := range data {
		if len(vec) != dim {
			return nil, nil, errors.New("warpstore: randomisedPCA dimension mismatch")
		}
	}
	if components <= 0 {
		components = 1
	}
	if components > dim {
		components = dim
	}
	oversample := int(math.Max(4, float64(components)))
	cols := components + oversample
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	omega := mat.NewDense(dim, cols, nil)
	for i := 0; i < dim*cols; i++ {
		omega.Set(i/dim, i%dim, r.NormFloat64())
	}
	n := len(data)
	x := mat.NewDense(n, dim, nil)
	mean := make([]float64, dim)
	for i, vec := range data {
		for j, v := range vec {
			mean[j] += float64(v)
			x.Set(i, j, float64(v))
		}
	}
	for j := range mean {
		mean[j] /= float64(n)
	}
	for i := 0; i < n; i++ {
		for j := 0; j < dim; j++ {
			x.Set(i, j, x.At(i, j)-mean[j])
		}
	}
	var y mat.Dense
	y.Mul(x, omega)
	q := orthonormalise(&y, 2)
	var b mat.Dense
	b.Mul(q.T(), x)
	var svd mat.SVD
	if ok := svd.Factorize(&b, mat.SVDThin); !ok {
		return nil, nil, errors.New("warpstore: randomized SVD failed")
	}
	u := mat.NewDense(b.RawMatrix().Rows, components, nil)
	svd.UTo(u)
	var comps mat.Dense
	comps.Mul(q, u)
	result := make([][]float64, components)
	for i := 0; i < components; i++ {
		vec := make([]float64, dim)
		for j := 0; j < dim; j++ {
			vec[j] = comps.At(j, i)
		}
		// normalise vector
		var norm float64
		for _, v := range vec {
			norm += v * v
		}
		norm = math.Sqrt(norm)
		if norm == 0 {
			continue
		}
		for j := range vec {
			vec[j] /= norm
		}
		result[i] = vec
	}
	return mean, result, nil
}

func orthonormalise(y *mat.Dense, _ int) *mat.Dense {
	var qr mat.QR
	qr.Factorize(y)
	var q mat.Dense
	qr.QTo(&q)
	return &q
}

// UpdateFromBatch incrementally refreshes the PCA basis using a randomized SVD
// over the union of the approximated existing embeddings and the supplied
// samples. The new basis is blended back into the store and residual artefacts
// (quantised Cb/Cr + MP4) are regenerated.
func (s *Store) UpdateFromBatch(newEmbeds [][]float32, alpha float64) error {
	if s == nil {
		return errors.New("warpstore: nil store")
	}
	approx := s.exportApproxEmbeddings()
	dataset := make([][]float32, 0, len(approx)+len(newEmbeds))
	dataset = append(dataset, approx...)
	if len(newEmbeds) > 0 {
		repeat := 1
		if alpha > 0 {
			scaled := int(math.Round(alpha * float64(len(approx)) / float64(len(newEmbeds))))
			if scaled > 1 {
				repeat = scaled
			}
		}
		for r := 0; r < repeat; r++ {
			dataset = append(dataset, newEmbeds...)
		}
	}
	mean, comps, err := randomisedPCA(dataset, 3)
	if err != nil {
		return err
	}
	if len(comps) == 0 {
		return errors.New("warpstore: randomized PCA returned no components")
	}
	s.mean = mean
	s.u1 = comps[0]
	if len(comps) > 1 {
		s.u2 = comps[1]
	} else {
		s.u2 = nil
	}
	if len(comps) > 2 {
		s.u3 = comps[2]
	} else {
		s.u3 = nil
	}
	indexY := make([]float32, len(approx))
	pairs := make([][2]float32, len(approx))
	residuals := make([]float32, len(approx))
	for i, vec := range approx {
		y, cb, cr, res := s.projectComponentsWithResidual(vec)
		indexY[i] = y
		pairs[i] = [2]float32{cb, cr}
		residuals[i] = res
	}
	s.indexY = indexY
	s.residuals = residuals
	quantised, meta := quantiseResiduals(pairs)
	frame := layoutNV12Frame(&meta, quantised)
	s.cbcrQuant = quantised
	s.residualMeta = meta
	s.residualCodec = residualEncoderHint
	s.cbcrCache = nil
	if s.cbcrLocal != nil {
		s.cbcrLocal = pairs
	}
	if s.videoPath != "" {
		if err := persistResidualVideo(s.videoPath, frame, meta); err != nil {
			s.memvidError = err
		} else {
			s.memvidError = nil
		}
	}
	s.rebuildSortedIndex()
	s.initYIndex(yIndexConfig{Mode: s.yIndexMode, NList: s.yIndexNList, NProbe: s.yIndexNProbe})
	return nil
}

func (s *Store) exportApproxEmbeddings() [][]float32 {
	if s == nil || len(s.indexY) == 0 {
		return nil
	}
	out := make([][]float32, len(s.indexY))
	for i := range s.indexY {
		decoded := s.Decode(i)
		out[i] = decoded
	}
	return out
}
