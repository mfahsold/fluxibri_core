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

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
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
	req := chatRequest{
		Model: "default",
		Messages: []chatMessage{
			{Role: "user", Content: "Gib mir bitte einen Satz mit dem Wort Fluxibri."},
		},
		MaxTokens:   32,
		Temperature: 0,
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	httpClient := &http.Client{Timeout: 20 * time.Second}
	resp, err := httpClient.Post(apiURL(), "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("chat completions request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status %s", resp.Status)
	}
	var payload chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.ID == "" {
		t.Fatalf("missing response id")
	}
	if payload.Model == "" {
		t.Fatalf("missing model in response")
	}
	if len(payload.Choices) == 0 {
		t.Fatalf("expected at least one choice")
	}
	if payload.Choices[0].Message.Content == "" {
		t.Fatalf("empty message content in choice")
	}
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(ctx, llmAddr(), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
	if err != nil {
		t.Fatalf("dial orchestrator: %v", err)
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)
	resp, err := client.Ping(context.Background(), &pb.PingRequest{})
	if err != nil {
		t.Fatalf("ping: %v", err)
	}
	if resp.GetMsg() == "" {
		t.Fatalf("empty ping reply")
	}
}
