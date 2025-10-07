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

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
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
	cases, err := golden.LoadRetrievalCases("")
	if err != nil {
		t.Fatalf("load cases: %v", err)
	}

	conn, err := dial(context.Background(), retrieverAddr())
	if err != nil {
		t.Fatalf("dial retriever: %v", err)
	}
	defer conn.Close()

	client := pb.NewRetrieverClient(conn)

	for _, tc := range cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			resp, err := client.Retrieve(ctx, &pb.RetrievalRequest{
				QueryText: tc.Query,
				TopK:      int32(tc.TopK),
			})
			if err != nil {
				t.Fatalf("retrieve %q: %v", tc.Name, err)
			}
			if len(resp.GetResults()) < tc.MinDocs {
				t.Fatalf("expected at least %d docs, got %d", tc.MinDocs, len(resp.GetResults()))
			}
			matched := false
			for _, doc := range resp.GetResults() {
				content := doc.GetContent()
				if tc.Rejects(content) {
					t.Fatalf("case %q: unexpected content %q", tc.Name, content)
				}
				if !matched && tc.Accepts(content) {
					matched = true
				}
			}
			if !matched {
				t.Fatalf("case %q: no document contained any of %+v", tc.Name, tc.ExpectAny)
			}
		})
	}
}

func TestOrchestratorReturnsContext(t *testing.T) {
	cases, err := golden.LoadRetrievalCases("")
	if err != nil {
		t.Fatalf("load cases: %v", err)
	}

	conn, err := dial(context.Background(), orchestratorAddr())
	if err != nil {
		t.Fatalf("dial orchestrator: %v", err)
	}
	defer conn.Close()

	client := pb.NewOrchestratorClient(conn)

	for _, tc := range cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			resp, err := client.Ask(ctx, &pb.QueryRequest{
				QueryText: tc.Query,
				TopK:      int32(tc.TopK),
			})
			if err != nil {
				t.Fatalf("ask %q: %v", tc.Name, err)
			}
			docs := resp.GetRetrievedDocs()
			if len(docs) < tc.MinDocs {
				t.Fatalf("expected at least %d docs, got %d", tc.MinDocs, len(docs))
			}
			matched := false
			for _, doc := range docs {
				content := doc.GetContent()
				if tc.Rejects(content) {
					t.Fatalf("case %q: unexpected content %q", tc.Name, content)
				}
				if !matched && tc.Accepts(content) {
					matched = true
				}
			}
			if !matched {
				t.Fatalf("case %q: no context snippet matched %+v", tc.Name, tc.ExpectAny)
			}
		})
	}
}
