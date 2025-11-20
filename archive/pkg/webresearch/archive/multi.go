// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package archive

import (
	"context"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// MultiArchive fans out store operations to all configured archives and reads
// from the first backend that returns results.
type MultiArchive struct {
	archives []webresearch.Archive
}

// NewMultiArchive returns a composite archive skipping nil backends.
func NewMultiArchive(backends ...webresearch.Archive) webresearch.Archive {
	filtered := make([]webresearch.Archive, 0, len(backends))
	for _, b := range backends {
		if b != nil {
			filtered = append(filtered, b)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	if len(filtered) == 1 {
		return filtered[0]
	}
	return &MultiArchive{archives: filtered}
}

// Store forwards the payload to all archives. Errors are ignored to avoid
// blocking the main flow; callers should rely on individual backend telemetry.
func (m *MultiArchive) Store(ctx context.Context, query string, pack webresearch.ContextPack) error {
	if m == nil {
		return nil
	}
	for _, arch := range m.archives {
		if arch == nil {
			continue
		}
		_ = arch.Store(ctx, query, pack)
	}
	return nil
}

// Search queries each backend until results are found. The first non-empty
// result set is returned.
func (m *MultiArchive) Search(ctx context.Context, query string, limit int) ([]webresearch.Document, error) {
	if m == nil {
		return nil, nil
	}
	for _, arch := range m.archives {
		if arch == nil {
			continue
		}
		docs, err := arch.Search(ctx, query, limit)
		if err != nil {
			// try the next backend
			continue
		}
		if len(docs) > 0 {
			return docs, nil
		}
	}
	return nil, nil
}

var _ webresearch.Archive = (*MultiArchive)(nil)
