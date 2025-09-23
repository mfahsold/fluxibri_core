// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"testing"

	"google.golang.org/grpc"
)

func TestUnaryServerInterceptorAddsID(t *testing.T) {
	ctx := context.Background()
	_, err := UnaryServerInterceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "test"}, func(ctx context.Context, req interface{}) (interface{}, error) {
		if RequestID(ctx) == "" {
			t.Errorf("missing request id")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
}
