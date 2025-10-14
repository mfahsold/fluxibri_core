// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// SelectEmbedder prefers a gRPC embedder when EMBED_GRPC_ADDR is set,
// then falls back to the HTTP phi-mini endpoint selection.
// Returns ErrEnvEmbedderUnavailable when neither mode is configured.
func SelectEmbedder() (*EnvEmbedder, error) {
	if addr := strings.TrimSpace(viper.GetString("EMBED_GRPC_ADDR")); addr != "" {
		if emb, err := newGRPCEmbedder(addr); err == nil && emb != nil {
			logging.Logger.Sugar().Infof("✅ Using gRPC embedder at %s", addr)
			return emb, nil
		} else {
			// Log the fallback to help diagnose startup issues
			logging.Logger.Sugar().Warnf("⚠️ gRPC embedder dial to %s failed, falling back to HTTP: %v", addr, err)
		}
		// fall through to HTTP on error
	}
	return SelectEnvEmbedder()
}
