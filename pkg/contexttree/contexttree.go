// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contexttree

import (
	"math"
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
}

// BuildTree splits the tokens into sqrt(N) blocks and summarises each block.
// Only the Y-channel of each block is stored in memory; residuals can be
// reconstructed on demand as outlined in the implementation plan.
func BuildTree(tokens []int) *HierarchicalContext {
	if len(tokens) == 0 {
		return &HierarchicalContext{}
	}
	blockSize := int(math.Ceil(math.Sqrt(float64(len(tokens)))))
	var leaves []*LeafBlock
	for i := 0; i < len(tokens); i += blockSize {
		end := i + blockSize
		if end > len(tokens) {
			end = len(tokens)
		}
		leaf := &LeafBlock{Tokens: tokens[i:end], Y: []float32{}}
		leaves = append(leaves, leaf)
	}
	root := &SummaryNode{ID: 0, Summary: []float32{}}
	root.Children = make([]*SummaryNode, len(leaves))
	for i, leaf := range leaves {
		child := &SummaryNode{ID: i + 1, Parent: root, Summary: []float32{}, Leaf: leaf}
		root.Children[i] = child
	}
	return &HierarchicalContext{Root: root, Leaves: leaves}
}

// Retrieve walks down the tree based on a simple index and returns the tokens.
// Future versions will decode Cb/Cr residuals via GPU if similarity is low.
func (hc *HierarchicalContext) Retrieve(idx int) []int {
	if hc == nil || hc.Root == nil {
		return nil
	}
	if idx < 0 || idx >= len(hc.Leaves) {
		return nil
	}
	return hc.Leaves[idx].Tokens
}
