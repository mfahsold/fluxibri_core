// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package archive

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/stretchr/testify/require"
)

type archiveMock struct {
	docs []webresearch.Document
	err  error
}

func (a archiveMock) Store(context.Context, string, webresearch.ContextPack) error { return nil }

func (a archiveMock) Search(context.Context, string, int) ([]webresearch.Document, error) {
	return a.docs, a.err
}

func TestMultiArchiveSearchFallback(t *testing.T) {
	primary := archiveMock{}
	secondary := archiveMock{docs: []webresearch.Document{{Title: "fallback"}}}
	multi := NewMultiArchive(primary, secondary)
	require.NotNil(t, multi)

	docs, err := multi.Search(context.Background(), "query", 5)
	require.NoError(t, err)
	require.Len(t, docs, 1)
	require.Equal(t, "fallback", docs[0].Title)
}
