// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contexttree

import (
	"math"
	"sort"
)

// SummaryNode represents an internal tree node that holds a Y-channel summary.
// See docs/technical/concepts/HierarchicalContext_Implementation_Plan.md for
// the overall design and benchmarking notes.
type SummaryNode struct {
	ID       int
	Parent   *SummaryNode
	Children []*SummaryNode
	Summary  []float32
	Leaf     *LeafBlock
}

// LeafBlock stores token IDs and their compressed residuals.
type LeafBlock struct {
	Tokens   []int
	Y        []float32
	Residual []byte
}

// HierarchicalContext groups the root and all leaves.
type HierarchicalContext struct {
	Root   *SummaryNode
	Leaves []*LeafBlock

	tokenIndex map[int]*LeafBlock
}

// BuildTree splits the tokens into sqrt(N) blocks and summarises each block.
// Only the Y-channel of each block is stored in memory; residuals can be
// reconstructed on demand as outlined in the implementation plan.
func BuildTree(tokens []int, yValues []float32) *HierarchicalContext {
	if len(tokens) == 0 {
		return &HierarchicalContext{}
	}
	blockSize := int(math.Ceil(math.Sqrt(float64(len(tokens)))))
	if blockSize <= 0 {
		blockSize = 1
	}
	hc := &HierarchicalContext{tokenIndex: make(map[int]*LeafBlock, len(tokens))}
	leafCap := int(math.Ceil(float64(len(tokens)) / float64(blockSize)))
	leaves := make([]*LeafBlock, 0, leafCap)
	root := &SummaryNode{ID: 0}
	children := make([]*SummaryNode, 0, leafCap)
	var totalSum float32
	var totalCount int
	for start, blockID := 0, 0; start < len(tokens); start, blockID = start+blockSize, blockID+1 {
		end := start + blockSize
		if end > len(tokens) {
			end = len(tokens)
		}
		blockTokens := append([]int(nil), tokens[start:end]...)
		leaf := &LeafBlock{Tokens: blockTokens}
		leafY := make([]float32, 0, len(blockTokens))
		var leafSum float32
		var leafCount int
		for _, tok := range blockTokens {
			hc.tokenIndex[tok] = leaf
			if tok >= 0 && tok < len(yValues) {
				val := yValues[tok]
				leafY = append(leafY, val)
				leafSum += val
				leafCount++
			}
		}
		leaf.Y = leafY
		leaves = append(leaves, leaf)
		child := &SummaryNode{ID: blockID + 1, Parent: root, Leaf: leaf}
		if leafCount > 0 {
			mean := leafSum / float32(leafCount)
			child.Summary = []float32{mean}
			totalSum += leafSum
			totalCount += leafCount
		}
		children = append(children, child)
	}
	root.Children = children
	if totalCount > 0 {
		root.Summary = []float32{totalSum / float32(totalCount)}
	}
	hc.Root = root
	hc.Leaves = leaves
	return hc
}

// Retrieve returns the token block associated with the provided token ID. When
// no per-token index is available the method falls back to positional lookup.
// Future versions will decode Cb/Cr residuals via GPU if similarity is low.
func (hc *HierarchicalContext) Retrieve(id int) []int {
	if hc == nil || hc.Root == nil {
		return nil
	}
	if hc.tokenIndex != nil {
		if leaf, ok := hc.tokenIndex[id]; ok && leaf != nil {
			return leaf.Tokens
		}
	}
	if id < 0 || id >= len(hc.Leaves) {
		return nil
	}
	return hc.Leaves[id].Tokens
}

// NearestTokens returns up to limit tokens from leaves whose summaries are
// closest to the queryY value. The method falls back gracefully when summaries
// are missing.
func (hc *HierarchicalContext) NearestTokens(queryY float32, limit int) []int {
	if hc == nil || hc.Root == nil || limit <= 0 {
		return nil
	}
	type scoredLeaf struct {
		leaf *LeafBlock
		diff float32
	}
	scores := make([]scoredLeaf, 0, len(hc.Root.Children))
	for _, child := range hc.Root.Children {
		if child == nil || child.Leaf == nil {
			continue
		}
		diff := float32(math.MaxFloat32)
		if len(child.Summary) > 0 {
			mean := child.Summary[0]
			diff = float32(math.Abs(float64(queryY - mean)))
		}
		scores = append(scores, scoredLeaf{leaf: child.Leaf, diff: diff})
	}
	if len(scores) == 0 {
		return nil
	}
	sort.Slice(scores, func(i, j int) bool {
		if scores[i].diff == scores[j].diff {
			return len(scores[i].leaf.Tokens) > len(scores[j].leaf.Tokens)
		}
		return scores[i].diff < scores[j].diff
	})
	result := make([]int, 0, limit)
	for _, score := range scores {
		for _, tok := range score.leaf.Tokens {
			result = append(result, tok)
			if len(result) == limit {
				return result
			}
		}
	}
	return result
}
