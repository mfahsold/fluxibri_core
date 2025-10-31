// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// Test trigger comment
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build integration

package multibackend_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

func skipIfDevstackNotRequested(t *testing.T) {
	t.Helper()
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("RUN_DEVSTACK_TESTS not set; start the stack via ./scripts/quickstart.sh and ./fluxibri up before running integration tests")
	}
}

// TestResult holds the outcome of a single test case.
type TestResult struct {
	Name            string
	Query           string
	SessionID       string
	RequestID       string
	ExecutionTime   time.Duration
	Throughput      float64
	GeneratedText   string
	Passed          bool
	ValidationError error
}

// TestSummary provides a summary of all integration test results.
type TestSummary struct {
	Results     []TestResult
	TotalTests  int
	TestsPassed int
	TestsFailed int
}

// PrintSummary formats and prints the final test summary.
func (s *TestSummary) PrintSummary(t *testing.T) {
	t.Log("\n\n" + strings.Repeat("=", 100))
	t.Log("📊 MULTI-BACKEND INTEGRATION TEST SUMMARY")
	t.Log(strings.Repeat("=", 100))

	for _, res := range s.Results {
		status := "✅ PASS"
		if !res.Passed {
			status = "❌ FAIL"
		}
		t.Logf("\n▶️  Test: %s [%s]", res.Name, status)
		t.Logf("  - Query: %s", res.Query)
		t.Logf("  - Session ID: %s", res.SessionID)
		if res.RequestID != "" {
			t.Logf("  - Request ID: %s", res.RequestID)
		}
		t.Logf("  - Time: %v", res.ExecutionTime)
		t.Logf("  - Throughput: %.2f tokens/sec", res.Throughput)
		t.Logf("  - Output: \n%s", res.GeneratedText)
		if res.ValidationError != nil {
			t.Logf("  - Validation Error: %v", res.ValidationError)
		}
	}

	t.Log("\n" + strings.Repeat("-", 100))
	t.Logf("Total Tests: %d, Passed: %d, Failed: %d", s.TotalTests, s.TestsPassed, s.TestsFailed)
	t.Log(strings.Repeat("=", 100))
}

// runTestCase executes a single backend integration test case.
func runTestCase(ctx context.Context, t *testing.T, client pb.OrchestratorClient, tc struct {
	name           string
	query          string
	validateOutput func(t *testing.T, output string)
}) TestResult {
	t.Helper()

	result := TestResult{
		Name:  tc.name,
		Query: tc.query,
	}

	callCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	var header metadata.MD
	startTime := time.Now()
	resp, err := client.Ask(callCtx, &pb.QueryRequest{
		QueryText: tc.query,
		SessionId: sessionID(tc.name),
	}, grpc.Header(&header))
	result.ExecutionTime = time.Since(startTime)

	if err != nil {
		result.ValidationError = err
		return result
	}

	result.SessionID = resp.GetSessionId()
	if vals := header.Get("x-request-id"); len(vals) > 0 {
		result.RequestID = vals[0]
	}
	text := strings.TrimSpace(resp.GetAnswerText())
	result.GeneratedText = text
	result.Throughput = tokensPerSecond(text, result.ExecutionTime)

	validationErr := performValidation(t, text, tc.validateOutput)
	if validationErr != nil {
		result.ValidationError = validationErr
	} else {
		result.Passed = true
	}

	return result
}

// performValidation runs the validation function in a controlled sub-test.
func performValidation(t *testing.T, output string, validate func(t *testing.T, output string)) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("validation panicked: %v", r)
		}
	}()
	validate(t, output)
	return nil
}

// TestMultiBackendIntegration tests the complete multi-backend orchestration flow
// with real backend services (llama.cpp, vLLM) running in Docker.
func TestMultiBackendIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	skipIfDevstackNotRequested(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	conn, err := dialOrchestrator(ctx)
	require.NoError(t, err, "Failed to connect to orchestrator gRPC endpoint. Ensure the stack is running via ./scripts/quickstart.sh and ./fluxibri up")
	defer conn.Close()

	client := pb.NewOrchestratorClient(conn)
	t.Logf("✅ Connected to orchestrator at %s", orchestratorAddr())

	// Test scenarios with different query complexities
	testCases := []struct {
		name           string
		query          string
		validateOutput func(t *testing.T, output string)
	}{
		{
			name:  "Simple factual query",
			query: "What is the capital of France?",
			validateOutput: func(t *testing.T, output string) {
				// Should contain the answer "Paris"
				assert.Contains(t, strings.ToLower(output), "paris", "Output should contain the answer 'Paris'")
			},
		},
		{
			name:  "Medium query with enumeration",
			query: "List the top 3 benefits of a ketogenic diet.",
			validateOutput: func(t *testing.T, output string) {
				// Should contain enumeration
				lower := strings.ToLower(output)
				hasEnumeration := strings.Contains(lower, "1") || strings.Contains(lower, "first") ||
					strings.Contains(lower, "benefit")
				assert.True(t, hasEnumeration, "Output should contain enumerated benefits")
			},
		},
		{
			name:  "Summarization query",
			query: "I have a long article about the future of AI hardware, discussing neuromorphic chips, optical computing, and analog processing. Summarize the key trends and their potential impact in three paragraphs.",
			validateOutput: func(t *testing.T, output string) {
				lower := strings.ToLower(output)
				assert.Contains(t, lower, "neuromorphic", "Output should mention neuromorphic chips")
				assert.Contains(t, lower, "optical", "Output should mention optical computing")
				assert.Greater(t, len(output), 150, "Summarization should produce a substantial response")
			},
		},
		{
			name:  "Complex comparison query",
			query: "My project is built in Go and uses gRPC for communication. I need to add authentication. Should I use JWTs or mTLS? Compare the pros and cons for my specific stack and recommend a solution.",
			validateOutput: func(t *testing.T, output string) {
				// Should contain key architectural terms
				lower := strings.ToLower(output)
				assert.True(t,
					strings.Contains(lower, "jwt") && strings.Contains(lower, "mtls"),
					"Output should discuss both JWT and mTLS")
				assert.True(t,
					strings.Contains(lower, "pros and cons") || (strings.Contains(lower, "advantage") && strings.Contains(lower, "disadvantage")),
					"Output should analyze pros and cons")
				assert.Greater(t, len(output), 200, "Complex query should generate detailed response")
			},
		},
		{
			name:  "Advanced code generation query",
			query: "Generate a Go function that uses concurrency to fetch data from three different APIs and aggregates the results. Include error handling with context cancellation and add comments explaining the fan-in pattern.",
			validateOutput: func(t *testing.T, output string) {
				// Should contain code markers
				lower := strings.ToLower(output)
				assert.True(t,
					strings.Contains(lower, "func") && strings.Contains(lower, "goroutine"),
					"Output should contain Go concurrency primitives")
				assert.True(t,
					strings.Contains(lower, "select") && strings.Contains(lower, "<-chan"),
					"Output should use channels and select")
				assert.True(t,
					strings.Contains(lower, "fan-in"),
					"Output should reference the fan-in pattern")
			},
		},
	}

	summary := &TestSummary{}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := runTestCase(ctx, t, client, tc)
			summary.Results = append(summary.Results, result)
			summary.TotalTests++
			if result.Passed {
				summary.TestsPassed++
			} else {
				summary.TestsFailed++
			}
		})
	}

	summary.PrintSummary(t)
	if summary.TestsFailed > 0 {
		t.Errorf("%d/%d tests failed", summary.TestsFailed, summary.TotalTests)
	}
}

// TestMultiBackendStreaming tests streaming generation across different backends
func TestMultiBackendStreaming(t *testing.T) {
	skipIfDevstackNotRequested(t)

	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	conn, err := dialOrchestrator(ctx)
	require.NoError(t, err, "Failed to connect to orchestrator gRPC endpoint. Ensure the stack is running via ./scripts/quickstart.sh and ./fluxibri up")
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)

	testCases := []struct {
		name         string
		prompt       string
		minResponses int
	}{
		{
			name:         "Streaming count to ten",
			prompt:       "Count from 1 to 10.",
			minResponses: 5,
		},
		{
			name:         "Streaming microservices explainer",
			prompt:       "Explain what microservices are in 3 sentences.",
			minResponses: 3,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			streamCtx, streamCancel := context.WithTimeout(ctx, time.Minute)
			defer streamCancel()

			stream, err := client.GenerateStream(streamCtx, &pb.GenerateRequest{
				Prompt: tc.prompt,
			})
			require.NoError(t, err, "Failed to start streaming request")

			var chunks []string
			startTime := time.Now()

			for {
				resp, err := stream.Recv()
				if err != nil {
					require.NoError(t, err, "Stream receive failed")
				}
				text := resp.GetOutputText()
				if trimmed := strings.TrimSpace(text); trimmed != "" {
					t.Logf("Chunk %d: %s", len(chunks)+1, truncate(trimmed, 80))
				}
				chunks = append(chunks, text)
				if resp.GetEos() {
					break
				}
			}

			duration := time.Since(startTime)
			t.Logf("✅ Streaming completed in %v with %d chunks", duration, len(chunks))
			assert.GreaterOrEqual(t, len(chunks), tc.minResponses, "Expected at least %d chunks", tc.minResponses)
			joined := strings.TrimSpace(strings.Join(chunks, ""))
			assert.NotEmpty(t, joined, "Streamed text should not be empty")
		})
	}
}

// truncate limits string length for logging
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func orchestratorAddr() string {
	host := os.Getenv("ORCHESTRATOR_HOST")
	if host == "" {
		host = "localhost"
	}

	port := os.Getenv("ORCHESTRATOR_GRPC_PORT")
	if port == "" {
		port = os.Getenv("ORCHESTRATOR_PORT")
	}
	if port == "" {
		port = "9000"
	}

	return net.JoinHostPort(host, port)
}

func dialOrchestrator(ctx context.Context) (*grpc.ClientConn, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return grpc.DialContext(ctx, orchestratorAddr(), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
}

func sessionID(testName string) string {
	return strings.ReplaceAll("integration-"+testName+"-"+time.Now().Format(time.RFC3339Nano), " ", "-")
}

func tokensPerSecond(text string, elapsed time.Duration) float64 {
	if elapsed <= 0 {
		return 0
	}
	tokens := len(strings.Fields(text))
	if tokens == 0 {
		return 0
	}
	return float64(tokens) / elapsed.Seconds()
}
