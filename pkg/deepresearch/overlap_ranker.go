// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package deepresearch

import (
    "context"
    "strings"
)

// OverlapRanker is a trivial CrossEncoder that scores a document by
// token overlap with the query (Jaccard-like). It is deterministic and
// has no external dependencies, suitable as a safe default.
type OverlapRanker struct{}

func (OverlapRanker) Score(_ context.Context, query string, doc interface{ GetContent() string }) (float32, error) {
    q := strings.Fields(strings.ToLower(query))
    d := strings.Fields(strings.ToLower(doc.GetContent()))
    if len(q) == 0 || len(d) == 0 {
        return 0, nil
    }
    qm := make(map[string]struct{}, len(q))
    for _, t := range q { qm[t] = struct{}{} }
    inter := 0
    seen := make(map[string]struct{}, len(d))
    for _, t := range d {
        if _, ok := seen[t]; ok { continue }
        seen[t] = struct{}{}
        if _, ok := qm[t]; ok { inter++ }
    }
    denom := len(q) + len(seen) - inter
    if denom <= 0 { return 0, nil }
    return float32(float64(inter) / float64(denom)), nil
}

