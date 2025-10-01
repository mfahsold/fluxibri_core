// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"os"
	"strings"
)

// SelectEmbedder prefers a gRPC embedder when EMBED_GRPC_ADDR is set,
// then falls back to the HTTP phi-mini endpoint selection.
// Returns ErrEnvEmbedderUnavailable when neither mode is configured.
func SelectEmbedder() (*EnvEmbedder, error) {
	if addr := strings.TrimSpace(os.Getenv("EMBED_GRPC_ADDR")); addr != "" {
		if emb, err := newGRPCEmbedder(addr); err == nil && emb != nil {
			return emb, nil
		}
		// fall through to HTTP on error
	}
	return SelectEnvEmbedder()
}
