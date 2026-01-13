//go:build integration

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contracts_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	MaxTokens   int           `json:"max_tokens"`
	Temperature float32       `json:"temperature"`
}

type Choice struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	FinishReason string `json:"finish_reason"`
}

type chatResponse struct {
	ID      string   `json:"id"`
	Model   string   `json:"model"`
	Object  string   `json:"object"`
	Choices []Choice `json:"choices"`
}

func apiURL() string {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8100"
	}
	return "http://localhost:" + port + "/v1/chat/completions"
}

func TestChatCompletionsContract(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Prepare Chat Request")
	req := chatRequest{
		Model: "default",
		Messages: []chatMessage{
			{Role: "user", Content: "Gib mir bitte einen Satz mit dem Wort Fluxibri."},
		},
		MaxTokens:   32,
		Temperature: 0,
	}
	body, err := json.Marshal(req)
	testutil.AssertNoError(t, err, "marshal request")
	logger.SectionEnd("Prepare Chat Request")

	logger.SectionStart("Execute HTTP Request")
	httpClient := &http.Client{Timeout: 20 * time.Second}
	resp, err := httpClient.Post(apiURL(), "application/json", bytes.NewReader(body))
	testutil.AssertNoError(t, err, "chat completions request failed")
	defer resp.Body.Close()

	testutil.AssertEqual(t, http.StatusOK, resp.StatusCode, "expected status OK, got %s", resp.Status)
	logger.SectionEnd("Execute HTTP Request")

	logger.SectionStart("Validate Response")
	var payload chatResponse
	testutil.AssertNoError(t, json.NewDecoder(resp.Body).Decode(&payload), "decode response")

	testutil.AssertTrue(t, payload.ID != "", "missing response id")
	testutil.AssertTrue(t, payload.Model != "", "missing model in response")
	testutil.AssertTrue(t, len(payload.Choices) > 0, "expected at least one choice")
	testutil.AssertTrue(t, payload.Choices[0].Message.Content != "", "empty message content in choice")

	logger.Metric("response_id_length", float64(len(payload.ID)), "chars")
	logger.Metric("response_choices", float64(len(payload.Choices)), "choices")
	logger.Success("Chat completions contract validated successfully")
	logger.SectionEnd("Validate Response")
}

func llmAddr() string {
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

func TestLLMPingContract(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Establish gRPC Connection")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(ctx, llmAddr(), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
	testutil.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()
	logger.SectionEnd("Establish gRPC Connection")

	logger.SectionStart("Execute Ping Request")
	client := pb.NewLLMServiceClient(conn)
	resp, err := client.Ping(context.Background(), &pb.PingRequest{})
	testutil.AssertNoError(t, err, "ping request")

	testutil.AssertTrue(t, resp.GetMsg() != "", "empty ping reply")

	logger.Metric("ping_response_length", float64(len(resp.GetMsg())), "chars")
	logger.Success("LLM ping contract validated successfully")
	logger.SectionEnd("Execute Ping Request")
}
