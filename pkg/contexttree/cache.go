// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contexttree

// SummaryCache provides an optional read-through cache for summaries and
// leaf token blocks. Implementations may back this by Redis or any other
// key-value store. All methods are best-effort; failures should not impact
// retrieval correctness.
type SummaryCache interface {
    GetSummary(nodeID int) ([]float32, bool)
    SetSummary(nodeID int, summary []float32) error
    GetLeafTokens(leafID int) ([]int, bool)
    SetLeafTokens(leafID int, tokens []int) error
}

// WithCache attaches a cache to the context tree. Calls to Candidates and
// Retrieve may consult or populate the cache when summaries or leaf blocks are
// missing in memory.
func (hc *HierarchicalContext) WithCache(c SummaryCache) *HierarchicalContext {
    hc.cache = c
    return hc
}

// WarmCache persists all currently computed summaries and leaf token blocks
// into the configured cache. It is safe to call when no cache is attached.
func (hc *HierarchicalContext) WarmCache() {
    if hc == nil || hc.Root == nil || hc.cache == nil {
        return
    }
    // Summaries
    for _, child := range hc.Root.Children {
        if child == nil || child.Leaf == nil {
            continue
        }
        if len(child.Summary) > 0 {
            _ = hc.cache.SetSummary(child.ID, child.Summary)
        }
    }
    // Leaves (tokens only; residuals live in warpstore/memvid)
    for id, leaf := range hc.Leaves {
        if leaf == nil || len(leaf.Tokens) == 0 {
            continue
        }
        _ = hc.cache.SetLeafTokens(id, leaf.Tokens)
    }
}

