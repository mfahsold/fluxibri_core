// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"fmt"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
)

type pqRefiner struct {
	dims        int
	m           int
	k           int
	subDims     int
	useRotation bool
	codebooks   [][][]float32
	rotation    [][]float32
}

func newPQRefinerFromSnapshot(snapshot PQSnapshot) (*pqRefiner, error) {
	if snapshot.M <= 0 || snapshot.K <= 0 || snapshot.Dims <= 0 {
		return nil, fmt.Errorf("warpstore: invalid PQ snapshot")
	}
	subDims := snapshot.SubDims
	if subDims == 0 {
		if snapshot.Dims%snapshot.M != 0 {
			return nil, fmt.Errorf("warpstore: dims %d not divisible by m %d", snapshot.Dims, snapshot.M)
		}
		subDims = snapshot.Dims / snapshot.M
	}
	if len(snapshot.Codebooks) != snapshot.M {
		return nil, fmt.Errorf("warpstore: expected %d codebooks, got %d", snapshot.M, len(snapshot.Codebooks))
	}

	codebooks := make([][][]float32, snapshot.M)
	for i := range snapshot.Codebooks {
		codebooks[i] = make([][]float32, len(snapshot.Codebooks[i]))
		for j := range snapshot.Codebooks[i] {
			codebooks[i][j] = append([]float32(nil), snapshot.Codebooks[i][j]...)
			if len(codebooks[i][j]) != subDims {
				return nil, fmt.Errorf("warpstore: expected sub-dim %d, got %d", subDims, len(codebooks[i][j]))
			}
		}
	}

	rotation := snapshot.Rotation
	useRotation := snapshot.UseRotation
	if useRotation {
		if len(rotation) != snapshot.Dims {
			return nil, fmt.Errorf("warpstore: rotation dims mismatch")
		}
		rotCopy := make([][]float32, len(rotation))
		for i := range rotation {
			if len(rotation[i]) != snapshot.Dims {
				return nil, fmt.Errorf("warpstore: rotation row %d mismatch", i)
			}
			rotCopy[i] = append([]float32(nil), rotation[i]...)
		}
		rotation = rotCopy
	}

	return &pqRefiner{
		dims:        snapshot.Dims,
		m:           snapshot.M,
		k:           snapshot.K,
		subDims:     subDims,
		useRotation: useRotation,
		codebooks:   codebooks,
		rotation:    rotation,
	}, nil
}

func (pr *pqRefiner) distanceTables(query []float32) ([][]float32, error) {
	if pr == nil {
		return nil, fmt.Errorf("warpstore: nil pq refiner")
	}
	if len(query) < pr.dims {
		return nil, fmt.Errorf("warpstore: query dims %d < %d", len(query), pr.dims)
	}

	vec := query[:pr.dims]
	if pr.useRotation {
		vec = pr.applyRotation(vec)
	}

	tables := make([][]float32, pr.m)
	for i := 0; i < pr.m; i++ {
		tables[i] = make([]float32, pr.k)
		base := i * pr.subDims
		subvec := vec[base : base+pr.subDims]
		for j := 0; j < pr.k; j++ {
			centroid := pr.codebooks[i][j]
			tables[i][j] = simd.EuclideanDistance(subvec, centroid)
		}
	}
	return tables, nil
}

func (pr *pqRefiner) applyRotation(vec []float32) []float32 {
	if !pr.useRotation || len(pr.rotation) == 0 {
		return vec
	}
	rotated := make([]float32, pr.dims)
	for i := 0; i < pr.dims; i++ {
		var sum float32
		row := pr.rotation[i]
		for j := 0; j < pr.dims; j++ {
			sum += row[j] * vec[j]
		}
		rotated[i] = sum
	}
	return rotated
}

func (pr *pqRefiner) Encode(vec []float32) ([]uint8, error) {
	if pr == nil {
		return nil, fmt.Errorf("warpstore: nil pq refiner")
	}
	if len(vec) < pr.dims {
		return nil, fmt.Errorf("warpstore: vector dims %d < %d", len(vec), pr.dims)
	}
	if pr.k > 256 {
		return nil, fmt.Errorf("warpstore: pq centroid count %d exceeds uint8 capacity", pr.k)
	}
	tables, err := pr.distanceTables(vec)
	if err != nil {
		return nil, err
	}
	codes := make([]uint8, pr.m)
	for i := 0; i < pr.m; i++ {
		minIdx := 0
		minVal := tables[i][0]
		for j := 1; j < pr.k; j++ {
			if tables[i][j] < minVal {
				minVal = tables[i][j]
				minIdx = j
			}
		}
		codes[i] = uint8(minIdx)
	}
	return codes, nil
}
