// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"context"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

// Service is a stub for the web research service.
type Service struct{}

// Retrieve is a stub method for web research retrieval.
func (s *Service) Retrieve(ctx context.Context, query string) ([]*pb.RetrievedDocument, error) {
	return []*pb.RetrievedDocument{}, nil
}
