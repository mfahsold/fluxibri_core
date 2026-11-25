// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpapi provides the HTTP REST server for Fluxibri v2.0.
package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	v1 "github.com/mfahsold/fluxibri_core/pkg/api/v1"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var logger = logrus.WithField("component", "httpapi")

// Server represents the HTTP REST API server.
type Server struct {
	mux          *http.ServeMux
	orchestrator orchestratorpb.OrchestratorClient
	port         int
}

// NewServer creates a new HTTP REST server.
func NewServer(ctx context.Context, port int, orchestratorAddr string) (*Server, error) {
	if orchestratorAddr == "" {
		orchestratorAddr = config.GetStringWithFallback("ORCHESTRATOR_ADDR", "localhost:9000")
	}

	logger.Infof("Connecting to orchestrator at %s", orchestratorAddr)

	conn, err := grpc.Dial(
		orchestratorAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to orchestrator: %w", err)
	}

	client := orchestratorpb.NewOrchestratorClient(conn)
	srv := &Server{
		mux:          http.NewServeMux(),
		orchestrator: client,
		port:         port,
	}

	srv.registerRoutes()
	return srv, nil
}

// registerRoutes sets up all HTTP endpoints.
func (s *Server) registerRoutes() {
	s.mux.HandleFunc("POST /v1/chat/completions", s.chatCompletions)
	s.mux.HandleFunc("GET /v1/models", s.listModels)
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /ready", s.ready)
	s.mux.HandleFunc("/", s.notFound)
}

// Start begins the HTTP server.
func (s *Server) Start(ctx context.Context) error {
	addr := fmt.Sprintf(":%d", s.port)
	logger.Infof("Starting HTTP server on %s", addr)

	srv := &http.Server{
		Addr:         addr,
		Handler:      s.middleware(s.mux),
		ReadTimeout:  config.HTTPReadTimeout(),
		WriteTimeout: config.HTTPWriteTimeout(),
	}

	return srv.ListenAndServe()
}

// middleware adds cross-cutting concerns to all requests.
func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CORS
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// chatCompletions handles POST /v1/chat/completions.
func (s *Server) chatCompletions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	var req v1.ChatCompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.error(w, http.StatusBadRequest, "invalid_request_error", "Failed to parse request")
		return
	}

	if req.Model == "" {
		s.error(w, http.StatusBadRequest, "invalid_request_error", "Model is required")
		return
	}
	if len(req.Messages) == 0 {
		s.error(w, http.StatusBadRequest, "invalid_request_error", "Messages are required")
		return
	}

	// Find last user message
	var userMsg string
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			userMsg = req.Messages[i].Content
			break
		}
	}

	if userMsg == "" {
		s.error(w, http.StatusBadRequest, "invalid_request_error", "No user message found")
		return
	}

	logger.Infof("Chat: model=%s query_len=%d", req.Model, len(userMsg))

	// Call orchestrator
	resp, err := s.orchestrator.Ask(ctx, &orchestratorpb.QueryRequest{
		QueryText: userMsg,
		SessionId: uuid.New().String(),
		MaxTokens: int32(req.MaxTokens),
		Mode:      "auto",
	})
	if err != nil {
		logger.Errorf("Orchestrator error: %v", err)
		s.error(w, http.StatusInternalServerError, "server_error", "Failed to process query")
		return
	}

	// Format response
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(&v1.ChatCompletionResponse{
		ID:      resp.SessionId,
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   req.Model,
		Choices: []v1.ChatCompletionChoice{
			{
				Index: 0,
				Message: &v1.ChatMessage{
					Role:    "assistant",
					Content: resp.AnswerText,
				},
				FinishReason: "stop",
			},
		},
		Usage: &v1.TokenUsage{
			PromptTokens:     10,
			CompletionTokens: int(resp.TotalTokens),
			TotalTokens:      int(resp.TotalTokens),
		},
	})
}

// listModels handles GET /v1/models.
func (s *Server) listModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(&v1.ModelListResponse{
		Object: "list",
		Data: []v1.ModelInfo{
			{ID: "llama2", Object: "model", Created: time.Now().Unix(), OwnedBy: "fluxibri"},
			{ID: "mistral", Object: "model", Created: time.Now().Unix(), OwnedBy: "fluxibri"},
		},
	})
}

// health handles GET /health.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(&v1.HealthResponse{
		Status:    "ok",
		Timestamp: time.Now().Unix(),
		Version:   "2.0.0",
		Services: map[string]v1.ServiceHealth{
			"orchestrator": {Status: "ok", Latency: 0, LastCheck: time.Now().Unix()},
		},
	})
}

// ready handles GET /ready.
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
}

// notFound handles undefined routes.
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.error(w, http.StatusNotFound, "not_found_error", "Endpoint not found")
}

// error writes a standardized error response.
func (s *Server) error(w http.ResponseWriter, status int, errType, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(&v1.ErrorResponse{
		Error: v1.ErrorDetail{
			Type:    errType,
			Message: msg,
		},
	})
}
