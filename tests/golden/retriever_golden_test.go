//go:build integration

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package golden_test

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/tests/internal/golden"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func retrieverAddr() string {
	host := os.Getenv("RETRIEVER_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("RETRIEVER_PORT")
	if port == "" {
		port = "9001"
	}
	return net.JoinHostPort(host, port)
}

func orchestratorAddr() string {
	host := os.Getenv("ORCHESTRATOR_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("ORCHESTRATOR_PORT")
	if port == "" {
		port = "9000"
	}
	return net.JoinHostPort(host, port)
}

func dial(ctx context.Context, addr string) (*grpc.ClientConn, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
}

func TestRetrieverGoldenCases(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Test Cases")
	cases, err := golden.LoadRetrievalCases("")
	testutil.AssertNoError(t, err, "load retrieval test cases")
	logger.Metric("test_cases_loaded", float64(len(cases)), "cases")
	logger.SectionEnd("Load Test Cases")

	logger.SectionStart("Establish Retriever Connection")
	conn, err := dial(context.Background(), retrieverAddr())
	testutil.AssertNoError(t, err, "dial retriever")
	defer conn.Close()
	client := pb.NewRetrieverClient(conn)
	logger.SectionEnd("Establish Retriever Connection")

	logger.SectionStart("Execute Golden Tests")
	passed := 0
	for _, tc := range cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			testLogger := testutil.NewLogger(t)
			testLogger.SectionStart("Execute Retrieval")

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			resp, err := client.Retrieve(ctx, &pb.RetrievalRequest{
				QueryText: tc.Query,
				TopK:      int32(tc.TopK),
			})
			testutil.AssertNoError(t, err, "retrieve %q", tc.Name)

			testutil.AssertTrue(t, len(resp.GetResults()) >= tc.MinDocs, "expected at least %d docs, got %d", tc.MinDocs, len(resp.GetResults()))

			matched := false
			rejected := false
			for _, doc := range resp.GetResults() {
				content := doc.GetContent()
				if tc.Rejects(content) {
					testutil.AssertTrue(t, false, "case %q: unexpected content %q", tc.Name, content)
					rejected = true
				}
				if !matched && tc.Accepts(content) {
					matched = true
				}
			}
			testutil.AssertTrue(t, matched, "case %q: no document contained any of %+v", tc.Name, tc.ExpectAny)
			testutil.AssertTrue(t, !rejected, "case %q: found rejected content", tc.Name)

			testLogger.Metric("docs_returned", float64(len(resp.GetResults())), "docs")
			testLogger.Success("Test case %q passed", tc.Name)
			testLogger.SectionEnd("Execute Retrieval")
			passed++
		})
	}
	logger.Metric("test_cases_passed", float64(passed), "cases")
	logger.Success("All retriever golden tests completed successfully")
	logger.SectionEnd("Execute Golden Tests")
}

func TestOrchestratorReturnsContext(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Test Cases")
	cases, err := golden.LoadRetrievalCases("")
	testutil.AssertNoError(t, err, "load retrieval test cases")
	logger.Metric("test_cases_loaded", float64(len(cases)), "cases")
	logger.SectionEnd("Load Test Cases")

	logger.SectionStart("Establish Orchestrator Connection")
	conn, err := dial(context.Background(), orchestratorAddr())
	testutil.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()
	client := pb.NewOrchestratorClient(conn)
	logger.SectionEnd("Establish Orchestrator Connection")

	logger.SectionStart("Execute Context Tests")
	passed := 0
	for _, tc := range cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			testLogger := testutil.NewLogger(t)
			testLogger.SectionStart("Execute Query")

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			resp, err := client.Ask(ctx, &pb.QueryRequest{
				QueryText: tc.Query,
				TopK:      int32(tc.TopK),
			})
			testutil.AssertNoError(t, err, "ask %q", tc.Name)

			docs := resp.GetRetrievedDocs()
			testutil.AssertTrue(t, len(docs) >= tc.MinDocs, "expected at least %d docs, got %d", tc.MinDocs, len(docs))

			matched := false
			rejected := false
			for _, doc := range docs {
				content := doc.GetContent()
				if tc.Rejects(content) {
					testutil.AssertTrue(t, false, "case %q: unexpected content %q", tc.Name, content)
					rejected = true
				}
				if !matched && tc.Accepts(content) {
					matched = true
				}
			}
			testutil.AssertTrue(t, matched, "case %q: no context snippet matched %+v", tc.Name, tc.ExpectAny)
			testutil.AssertTrue(t, !rejected, "case %q: found rejected content", tc.Name)

			testLogger.Metric("docs_returned", float64(len(docs)), "docs")
			testLogger.Success("Test case %q passed", tc.Name)
			testLogger.SectionEnd("Execute Query")
			passed++
		})
	}
	logger.Metric("test_cases_passed", float64(passed), "cases")
	logger.Success("All orchestrator context tests completed successfully")
	logger.SectionEnd("Execute Context Tests")
}
