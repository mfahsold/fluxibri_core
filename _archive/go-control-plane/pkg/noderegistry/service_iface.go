// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"

// GRPCService represents a NodeRegistry gRPC server implementation.
type GRPCService interface {
	pb.NodeRegistryServer
	Registry() Registry
	Close() error
}
