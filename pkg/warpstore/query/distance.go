// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"sort"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
)

type distanceWorkspace struct {
	query  []float32
	buffer []float32
	corpus [][]float32
	order  []int
}

var distanceWorkspacePool = sync.Pool{
	New: func() any { return &distanceWorkspace{} },
}

// DistanceResult captures the squared L2 distance computed for a candidate id.
type DistanceResult struct {
	ID       int
	Distance float64
}

// DistanceConfig bundles the inputs required to compute Y/Cb/Cr distances.
type DistanceConfig struct {
	QueryY  float32
	QueryCb float32
	QueryCr float32

	CandidateIDs []int
	IndexY       []float32
	CbCrPairs    map[int][2]float32

	UseCb bool
	UseCr bool
}

// ComputeDistances calculates squared L2 distances between the query Y/Cb/Cr
// components and each candidate. When all required residual components are
// available it leverages the SIMD batch dispatcher; otherwise it falls back to
// the scalar implementation.
func ComputeDistances(cfg DistanceConfig) ([]DistanceResult, []int) {
	if len(cfg.CandidateIDs) == 0 || len(cfg.IndexY) == 0 {
		return nil, nil
	}

	results := make([]DistanceResult, 0, len(cfg.CandidateIDs))
	var missing []int

	// Attempt SIMD path when Cb/Cr components are used and available for all candidates.
	dims := 1
	if cfg.UseCb {
		dims++
	}
	if cfg.UseCr {
		dims++
	}

	useSIMD := dims > 1 && cfg.CbCrPairs != nil && len(cfg.CandidateIDs) >= 4
	if useSIMD {
		for _, id := range cfg.CandidateIDs {
			if id < 0 || id >= len(cfg.IndexY) {
				continue
			}
			if cfg.UseCb || cfg.UseCr {
				if _, ok := cfg.CbCrPairs[id]; !ok {
					useSIMD = false
					break
				}
			}
		}
	}

	if useSIMD {
		ws := distanceWorkspacePool.Get().(*distanceWorkspace)
		defer distanceWorkspacePool.Put(ws)

		if cap(ws.query) < dims {
			ws.query = make([]float32, dims)
		}
		queryVec := ws.query[:dims]
		queryVec[0] = cfg.QueryY
		offset := 1
		if cfg.UseCb {
			queryVec[offset] = cfg.QueryCb
			offset++
		}
		if cfg.UseCr {
			queryVec[offset] = cfg.QueryCr
		}

		requiredFloats := len(cfg.CandidateIDs) * dims
		if cap(ws.buffer) < requiredFloats {
			ws.buffer = make([]float32, requiredFloats)
		}
		buffer := ws.buffer[:0]

		if cap(ws.corpus) < len(cfg.CandidateIDs) {
			ws.corpus = make([][]float32, len(cfg.CandidateIDs))
		}
		corpus := ws.corpus[:0]

		if cap(ws.order) < len(cfg.CandidateIDs) {
			ws.order = make([]int, len(cfg.CandidateIDs))
		}
		order := ws.order[:0]

		for _, id := range cfg.CandidateIDs {
			if id < 0 || id >= len(cfg.IndexY) {
				continue
			}
			vecStart := len(buffer)
			buffer = append(buffer, make([]float32, dims)...)
			vec := buffer[vecStart : vecStart+dims]
			vec[0] = cfg.IndexY[id]
			idx := 1
			if cfg.UseCb {
				vec[idx] = cfg.CbCrPairs[id][0]
				idx++
			}
			if cfg.UseCr {
				vec[idx] = cfg.CbCrPairs[id][1]
			}
			corpus = append(corpus, vec)
			order = append(order, id)
		}

		if len(corpus) > 0 {
			distances := simd.BatchEuclideanDistance(queryVec, corpus)
			for i, dist := range distances {
				results = append(results, DistanceResult{
					ID:       order[i],
					Distance: float64(dist),
				})
			}
		}
	} else {
		results, missing = computeScalarDistances(cfg)
	}

	if len(results) == 0 {
		return results, missing
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Distance == results[j].Distance {
			return results[i].ID < results[j].ID
		}
		return results[i].Distance < results[j].Distance
	})

	return results, missing
}

func computeScalarDistances(cfg DistanceConfig) ([]DistanceResult, []int) {
	results := make([]DistanceResult, 0, len(cfg.CandidateIDs))
	var missing []int

	for _, id := range cfg.CandidateIDs {
		if id < 0 || id >= len(cfg.IndexY) {
			continue
		}

		dy := cfg.IndexY[id] - cfg.QueryY
		d2 := float64(dy * dy)

		if (cfg.UseCb || cfg.UseCr) && cfg.CbCrPairs != nil {
			if pair, ok := cfg.CbCrPairs[id]; ok {
				if cfg.UseCb {
					dcb := pair[0] - cfg.QueryCb
					d2 += float64(dcb * dcb)
				}
				if cfg.UseCr {
					dcr := pair[1] - cfg.QueryCr
					d2 += float64(dcr * dcr)
				}
			} else {
				missing = append(missing, id)
			}
		}

		results = append(results, DistanceResult{
			ID:       id,
			Distance: d2,
		})
	}

	return results, missing
}
