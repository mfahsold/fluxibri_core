// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
)

func TestUnaryServerInterceptorAddsID(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup gRPC Interceptor Test")
	ctx := context.Background()
	info := &grpc.UnaryServerInfo{FullMethod: "test"}
	logger.SectionEnd("Setup gRPC Interceptor Test")

	logger.SectionStart("Execute Unary Server Interceptor")
	_, err := UnaryServerInterceptor(ctx, nil, info, func(ctx context.Context, req interface{}) (interface{}, error) {
		requestID := RequestID(ctx)
		testutil.AssertNotEqual(t, requestID, "", "request ID should be set")
		logger.Metric("request_id_length", len(requestID), "characters")
		return nil, nil
	})
	testutil.AssertNoError(t, err, "interceptor should not return error")
	logger.Success("gRPC interceptor correctly adds request ID")
	logger.SectionEnd("Execute Unary Server Interceptor")
}
