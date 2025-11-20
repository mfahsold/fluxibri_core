// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package archive

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/stretchr/testify/require"
)

func TestWarpArchiveStoreAndSearch(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not available, skipping warp archive integration test")
	}
	base := filepath.Join(t.TempDir(), "webcache.warp.mp4")
	archive, err := NewWarpArchive(base, time.Hour, 10)
	require.NoError(t, err)
	require.NotNil(t, archive)

	pack := webresearch.ContextPack{
		Query:       "fluxibri roadmap",
		GeneratedAt: time.Now(),
		Snippets: []webresearch.Snippet{{
			Text:      "Fluxibri plans Warp-Core focus mode",
			SourceURL: "https://example.com/warp",
			Title:     "Warp Roadmap",
			Score:     0.42,
		}},
		Citations: []webresearch.Citation{{
			URL:      "https://example.com/warp",
			Title:    "Warp Roadmap",
			SiteName: "Example",
		}},
		Provider: "brave",
		Notes: map[string]string{
			"tier": "balanced",
		},
	}

	err = archive.Store(context.Background(), pack.Query, pack)
	require.NoError(t, err)

	docs, err := archive.Search(context.Background(), "warp", 3)
	require.NoError(t, err)
	require.NotEmpty(t, docs)
	require.Equal(t, "https://example.com/warp", docs[0].URL)
	require.Equal(t, "Warp Roadmap", docs[0].Title)
}
