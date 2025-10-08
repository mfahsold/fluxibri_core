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
	cache      SummaryCache
	blockSize  int
	nextNodeID int
}

func pathFor(node *SummaryNode) []int {
	if node == nil {
		return nil
	}
	path := make([]int, 0, 4)
	for cur := node; cur != nil; cur = cur.Parent {
		path = append(path, cur.ID)
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

// Candidate captures the scoring metadata for a leaf relative to a query.
type Candidate struct {
	LeafID        int
	Tokens        []int
	MeanY         float32
	Distance      float32
	ShouldRefine  bool
	Path          []int
	SummaryCached bool
}

// BuildTree splits the tokens into sqrt(N) blocks and summarises each block.
// Only the Y-channel of each block is stored in memory; residuals can be
// reconstructed on demand as outlined in the implementation plan.
func BuildTree(tokens []int, yValues []float32) *HierarchicalContext {
	if len(tokens) == 0 {
		return &HierarchicalContext{blockSize: 1, nextNodeID: 1}
	}
	blockSize := int(math.Ceil(math.Sqrt(float64(len(tokens)))))
	if blockSize <= 0 {
		blockSize = 1
	}
	ordered := orderTokensByY(tokens, yValues)
	hc := &HierarchicalContext{
		tokenIndex: make(map[int]*LeafBlock, len(tokens)),
		blockSize:  blockSize,
		nextNodeID: 1,
	}
	leafCap := int(math.Ceil(float64(len(tokens)) / float64(blockSize)))
	leaves := make([]*LeafBlock, 0, leafCap)
	root := &SummaryNode{ID: 0}
	children := make([]*SummaryNode, 0, leafCap)
	var totalSum float32
	var totalCount int
	for start := 0; start < len(ordered); start += blockSize {
		end := start + blockSize
		if end > len(ordered) {
			end = len(tokens)
		}
		blockTokens := append([]int(nil), ordered[start:end]...)
		leaf := &LeafBlock{Tokens: blockTokens}
		leafY := make([]float32, 0, len(blockTokens))
		sum, count := float32(0), 0
		for _, tok := range blockTokens {
			hc.tokenIndex[tok] = leaf
			if tok >= 0 && tok < len(yValues) {
				val := yValues[tok]
				leafY = append(leafY, val)
				sum += val
				count++
			} else {
				leafY = append(leafY, missingYSentinel)
			}
		}
		leaf.Y = leafY
		leaves = append(leaves, leaf)
		child := &SummaryNode{ID: hc.nextNodeID, Parent: root, Leaf: leaf}
		hc.nextNodeID++
		if count > 0 {
			mean := sum / float32(count)
			child.Summary = []float32{mean}
			totalSum += sum
			totalCount += count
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

const missingYSentinel = math.MaxFloat32

func orderTokensByY(tokens []int, yValues []float32) []int {
	type entry struct {
		token     int
		y         float32
		hasY      bool
		origIndex int
	}
	entries := make([]entry, len(tokens))
	for i, tok := range tokens {
		ent := entry{token: tok, origIndex: i}
		if tok >= 0 && tok < len(yValues) {
			ent.y = yValues[tok]
			ent.hasY = true
		}
		entries[i] = ent
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].hasY && entries[j].hasY {
			if entries[i].y == entries[j].y {
				return entries[i].token < entries[j].token
			}
			return entries[i].y < entries[j].y
		}
		if entries[i].hasY != entries[j].hasY {
			return entries[i].hasY
		}
		return entries[i].origIndex < entries[j].origIndex
	})
	out := make([]int, len(tokens))
	for i, ent := range entries {
		out[i] = ent.token
	}
	return out
}

// Retrieve returns the token block associated with the provided token ID. When
// no per-token index is available the method falls back to positional lookup.
// Future versions will decode Cb/Cr residuals via GPU if similarity is low.
func (hc *HierarchicalContext) Retrieve(id int) []int {
	if hc == nil || hc.Root == nil {
		return nil
	}
	// Try cached leaf tokens when available and we are in positional mode
	if hc.cache != nil && len(hc.tokenIndex) == 0 {
		if toks, ok := hc.cache.GetLeafTokens(id); ok && len(toks) > 0 {
			return toks
		}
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
	cands := hc.Candidates(queryY, limit, 0)
	if len(cands) == 0 {
		return nil
	}
	result := make([]int, 0, limit)
	for _, cand := range cands {
		for _, tok := range cand.Tokens {
			result = append(result, tok)
			if len(result) == limit {
				return result
			}
		}
	}
	return result
}

// Candidates returns up to limit leaf candidates sorted by distance from
// queryY. When threshold is positive, candidates with distances above the
// threshold (or without summaries) are flagged for refinement.
func (hc *HierarchicalContext) Candidates(queryY float32, limit int, threshold float32) []Candidate {
	if hc == nil || hc.Root == nil || limit <= 0 {
		return nil
	}
	type scoredLeaf struct {
		child   *SummaryNode
		diff    float32
		meanY   float32
		missing bool
		cached  bool
	}
	scores := make([]scoredLeaf, 0, len(hc.Root.Children))
	for _, child := range hc.Root.Children {
		if child == nil || child.Leaf == nil {
			continue
		}
		mean := float32(0)
		cached := false
		if len(child.Summary) == 0 {
			// Try cache for the missing summary
			if hc.cache != nil {
				if sum, ok := hc.cache.GetSummary(child.ID); ok && len(sum) > 0 {
					mean = sum[0]
					cached = true
				} else {
					scores = append(scores, scoredLeaf{child: child, diff: float32(math.MaxFloat32), missing: true})
					continue
				}
			} else {
				scores = append(scores, scoredLeaf{child: child, diff: float32(math.MaxFloat32), missing: true})
				continue
			}
		} else {
			mean = child.Summary[0]
		}
		diff := float32(math.Abs(float64(queryY - mean)))
		scores = append(scores, scoredLeaf{child: child, diff: diff, meanY: mean, cached: cached})
	}
	if len(scores) == 0 {
		return nil
	}
	sort.Slice(scores, func(i, j int) bool {
		if scores[i].diff == scores[j].diff {
			return len(scores[i].child.Leaf.Tokens) > len(scores[j].child.Leaf.Tokens)
		}
		return scores[i].diff < scores[j].diff
	})
	if limit > len(scores) {
		limit = len(scores)
	}
	candidates := make([]Candidate, 0, limit)
	for i := 0; i < limit; i++ {
		s := scores[i]
		leafTokens := make([]int, len(s.child.Leaf.Tokens))
		copy(leafTokens, s.child.Leaf.Tokens)
		cand := Candidate{
			LeafID:   s.child.ID,
			Tokens:   leafTokens,
			MeanY:    s.meanY,
			Distance: s.diff,
		}
		cand.Path = pathFor(s.child)
		cand.SummaryCached = s.cached
		cand.ShouldRefine = threshold > 0 && (s.missing || s.diff > threshold)
		candidates = append(candidates, cand)
	}
	return candidates
}

// InsertToken inserts a new token into the context tree, maintaining Y-ordered
// leaf blocks and refreshing summaries. When the target leaf exceeds the
// configured capacity it is split to keep search costs bounded.
func (hc *HierarchicalContext) InsertToken(token int, y float32) {
	if hc == nil {
		return
	}
	if hc.tokenIndex == nil {
		hc.tokenIndex = make(map[int]*LeafBlock)
	}
	if hc.blockSize <= 0 {
		hc.blockSize = 1
	}
	if hc.Root == nil {
		leaf := &LeafBlock{
			Tokens: []int{token},
			Y:      []float32{y},
		}
		hc.Leaves = []*LeafBlock{leaf}
		hc.Root = &SummaryNode{
			ID:       0,
			Children: []*SummaryNode{},
			Summary:  []float32{y},
		}
		child := &SummaryNode{
			ID:      1,
			Parent:  hc.Root,
			Leaf:    leaf,
			Summary: []float32{y},
		}
		hc.Root.Children = []*SummaryNode{child}
		hc.nextNodeID = 2
		hc.tokenIndex[token] = leaf
		if hc.cache != nil {
			_ = hc.cache.SetLeafTokens(child.ID, append([]int(nil), leaf.Tokens...))
			_ = hc.cache.SetSummary(child.ID, append([]float32(nil), child.Summary...))
		}
		return
	}

	targetNode := hc.closestLeaf(y)
	if targetNode == nil || targetNode.Leaf == nil {
		return
	}
	leaf := targetNode.Leaf
	insertIdx := sort.Search(len(leaf.Y), func(i int) bool {
		return leaf.Y[i] >= y
	})
	if insertIdx > len(leaf.Y) {
		insertIdx = len(leaf.Y)
	}
	leaf.Tokens = insertAtInt(leaf.Tokens, insertIdx, token)
	leaf.Y = insertAtFloat(leaf.Y, insertIdx, y)
	hc.tokenIndex[token] = leaf
	targetNode.Summary = computeLeafSummary(leaf)
	if hc.cache != nil {
		_ = hc.cache.SetLeafTokens(targetNode.ID, append([]int(nil), leaf.Tokens...))
		_ = hc.cache.SetSummary(targetNode.ID, append([]float32(nil), targetNode.Summary...))
	}

	if len(leaf.Tokens) > hc.splitThreshold() {
		hc.splitLeaf(targetNode)
	}
	hc.recomputeRootSummary()
}

func (hc *HierarchicalContext) closestLeaf(y float32) *SummaryNode {
	if hc.Root == nil || len(hc.Root.Children) == 0 {
		return nil
	}
	var best *SummaryNode
	bestDiff := float32(math.MaxFloat32)
	for _, child := range hc.Root.Children {
		if child == nil || child.Leaf == nil {
			continue
		}
		mean := meanFromSummary(child)
		diff := float32(math.Abs(float64(y - mean)))
		if best == nil || diff < bestDiff {
			best = child
			bestDiff = diff
		}
	}
	return best
}

func (hc *HierarchicalContext) splitThreshold() int {
	max := hc.blockSize
	if max <= 0 {
		max = 1
	}
	return max * 2
}

func (hc *HierarchicalContext) splitLeaf(node *SummaryNode) {
	if node == nil || node.Leaf == nil || hc.Root == nil {
		return
	}
	leaf := node.Leaf
	if len(leaf.Tokens) < 2 {
		return
	}
	mid := len(leaf.Tokens) / 2
	leftTokens := append([]int(nil), leaf.Tokens[:mid]...)
	leftY := append([]float32(nil), leaf.Y[:mid]...)
	rightTokens := append([]int(nil), leaf.Tokens[mid:]...)
	rightY := append([]float32(nil), leaf.Y[mid:]...)

	leaf.Tokens = leftTokens
	leaf.Y = leftY

	newLeaf := &LeafBlock{
		Tokens: rightTokens,
		Y:      rightY,
	}
	for _, tok := range rightTokens {
		hc.tokenIndex[tok] = newLeaf
	}
	newNode := &SummaryNode{
		ID:      hc.nextNodeID,
		Parent:  hc.Root,
		Leaf:    newLeaf,
		Summary: computeLeafSummary(newLeaf),
	}
	hc.nextNodeID++

	idx := hc.childIndex(node)
	if idx < 0 {
		hc.Root.Children = append(hc.Root.Children, newNode)
	} else {
		hc.Root.Children = insertAtNode(hc.Root.Children, idx+1, newNode)
	}
	if idx >= 0 && idx < len(hc.Leaves) {
		hc.Leaves[idx] = leaf
		hc.Leaves = insertAtLeaf(hc.Leaves, idx+1, newLeaf)
	} else {
		hc.Leaves = append(hc.Leaves, newLeaf)
	}
	node.Summary = computeLeafSummary(leaf)
	if hc.cache != nil {
		_ = hc.cache.SetLeafTokens(node.ID, append([]int(nil), leaf.Tokens...))
		_ = hc.cache.SetSummary(node.ID, append([]float32(nil), node.Summary...))
		_ = hc.cache.SetLeafTokens(newNode.ID, append([]int(nil), newLeaf.Tokens...))
		if len(newNode.Summary) > 0 {
			_ = hc.cache.SetSummary(newNode.ID, append([]float32(nil), newNode.Summary...))
		}
	}
}

func (hc *HierarchicalContext) recomputeRootSummary() {
	if hc.Root == nil {
		return
	}
	var total float32
	var count int
	for _, child := range hc.Root.Children {
		if child == nil || child.Leaf == nil {
			continue
		}
		sum, leafCount := leafSumCount(child.Leaf)
		if leafCount == 0 {
			continue
		}
		total += sum
		count += leafCount
	}
	if count > 0 {
		avg := total / float32(count)
		if len(hc.Root.Summary) == 0 {
			hc.Root.Summary = []float32{avg}
		} else {
			hc.Root.Summary[0] = avg
		}
	} else {
		hc.Root.Summary = nil
	}
}

func (hc *HierarchicalContext) childIndex(node *SummaryNode) int {
	for i, child := range hc.Root.Children {
		if child == node {
			return i
		}
	}
	return -1
}

func insertAtInt(values []int, idx, value int) []int {
	if idx < 0 {
		idx = 0
	}
	if idx >= len(values) {
		return append(values, value)
	}
	values = append(values, 0)
	copy(values[idx+1:], values[idx:])
	values[idx] = value
	return values
}

func insertAtFloat(values []float32, idx int, value float32) []float32 {
	if idx < 0 {
		idx = 0
	}
	if idx >= len(values) {
		return append(values, value)
	}
	values = append(values, 0)
	copy(values[idx+1:], values[idx:])
	values[idx] = value
	return values
}

func insertAtNode(nodes []*SummaryNode, idx int, node *SummaryNode) []*SummaryNode {
	if idx < 0 || idx >= len(nodes) {
		return append(nodes, node)
	}
	nodes = append(nodes, nil)
	copy(nodes[idx+1:], nodes[idx:])
	nodes[idx] = node
	return nodes
}

func insertAtLeaf(leaves []*LeafBlock, idx int, leaf *LeafBlock) []*LeafBlock {
	if idx < 0 || idx >= len(leaves) {
		return append(leaves, leaf)
	}
	leaves = append(leaves, nil)
	copy(leaves[idx+1:], leaves[idx:])
	leaves[idx] = leaf
	return leaves
}

func computeLeafSummary(leaf *LeafBlock) []float32 {
	sum, count := leafSumCount(leaf)
	if count == 0 {
		return nil
	}
	return []float32{sum / float32(count)}
}

func meanFromSummary(node *SummaryNode) float32 {
	if node == nil {
		return missingYSentinel
	}
	if len(node.Summary) > 0 {
		return node.Summary[0]
	}
	sum, count := leafSumCount(node.Leaf)
	if count == 0 {
		return missingYSentinel
	}
	return sum / float32(count)
}

func leafSumCount(leaf *LeafBlock) (float32, int) {
	if leaf == nil || len(leaf.Y) == 0 {
		return 0, 0
	}
	var sum float32
	var count int
	for _, v := range leaf.Y {
		if v == missingYSentinel {
			continue
		}
		sum += v
		count++
	}
	return sum, count
}
