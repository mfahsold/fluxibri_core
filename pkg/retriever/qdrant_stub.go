// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

// newQdrantBackend is currently a no-op while the Qdrant integration is
// postponed. It returns nil so the service falls back to the Redis backend.
func newQdrantBackend() Backend { return nil }
