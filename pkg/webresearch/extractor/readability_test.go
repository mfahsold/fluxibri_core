// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package extractor

import (
    "context"
    "testing"
    "time"

    "github.com/stretchr/testify/require"
)

func TestReadabilityExtractor(t *testing.T) {
    html := []byte(`<!doctype html><html><head><title>Example</title><meta property="article:published_time" content="2025-02-04T05:06:07Z"></head><body><article><p>Hello world</p></article></body></html>`)
    doc, err := ReadabilityExtractor{}.Extract(context.Background(), html, "https://example.com/article")
    require.NoError(t, err)
    require.Equal(t, "Example", doc.Title)
    require.Equal(t, "https://example.com/article", doc.URL)
    require.NotNil(t, doc.PublishedAt)
    require.True(t, doc.PublishedAt.Equal(time.Date(2025, 2, 4, 5, 6, 7, 0, time.UTC)))
    require.Contains(t, doc.Content, "Hello world")
}
