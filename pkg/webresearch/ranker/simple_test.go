// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranker

import (
    "testing"

    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
    "github.com/stretchr/testify/require"
)

func TestSimpleRanker(t *testing.T) {
    docs := []webresearch.Document{
        {Title: "Alpha", Content: "fluxibri launch event"},
        {Title: "Beta", Content: "fluxibri research module"},
    }
    ranked := SimpleRanker{}.RankBM25("fluxibri research", docs)
    require.Equal(t, "Beta", ranked[0].Doc.Title)
    require.Equal(t, 1, ranked[0].Rank)
    require.Equal(t, 2, ranked[1].Rank)
}
