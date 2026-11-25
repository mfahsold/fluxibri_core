//go:build !embed_grpc

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import "fmt"

// Fallback when built without embed_grpc support
func newGRPCEmbedder(addr string) (*EnvEmbedder, error) {
	return nil, fmt.Errorf("gRPC embedding not built (missing embed_grpc tag)")
}
