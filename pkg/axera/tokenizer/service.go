// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage tokenizer

//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tokenizer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// Service manages the Qwen tokenizer Python service
type Service struct {
	cmd        *exec.Cmd
	baseURL    string
	modelPath  string
	httpClient *http.Client
	running    bool
}

// TokenizeRequest for the Python tokenizer service
type TokenizeRequest struct {
	Text      string `json:"text"`
	SessionID int    `json:"session_id"`
}

// TokenizeResponse from the Python tokenizer service
type TokenizeResponse struct {
	Tokens []int32 `json:"tokens"`
	Error  string  `json:"error,omitempty"`
}

// DetokenizeRequest for the Python tokenizer service
type DetokenizeRequest struct {
	Tokens    []int32 `json:"tokens"`
	SessionID int     `json:"session_id"`
}

// DetokenizeResponse from the Python tokenizer service
type DetokenizeResponse struct {
	Text  string `json:"text"`
	Error string `json:"error,omitempty"`
}

// NewService creates a new tokenizer service manager
func NewService(modelPath string) *Service {
	_ = config.LoadAll() // Ensure config is loaded
	baseURL := viper.GetString("AXERA_TOKENIZER_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:12345"
	}

	return &Service{
		baseURL:   baseURL,
		modelPath: modelPath,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		running: false,
	}
}

// Start launches the Python tokenizer service
func (s *Service) Start(ctx context.Context) error {
	if s.running {
		return nil
	}

	logger := logging.Logger.Sugar()

	// Resolve absolute model path (follow symlinks)
	absModelPath, err := filepath.EvalSymlinks(s.modelPath)
	if err != nil {
		// Fallback to Abs without symlink resolution
		absModelPath, err = filepath.Abs(s.modelPath)
		if err != nil {
			return fmt.Errorf("tokenizer: invalid model path: %w", err)
		}
	}

	// Find the tokenizer script
	scriptPath := filepath.Join(absModelPath, "qwen3_tokenizer_uid.py")
	if _, err := os.Stat(scriptPath); os.IsNotExist(err) {
		// Fallback to qwen2.5 tokenizer if qwen3 not found
		scriptPath = filepath.Join(absModelPath, "qwen2.5_tokenizer_uid.py")
		if _, err := os.Stat(scriptPath); os.IsNotExist(err) {
			return fmt.Errorf("tokenizer script not found in %s", absModelPath)
		}
	}

	logger.Infow("Starting tokenizer service",
		"script", scriptPath,
		"url", s.baseURL,
		"workdir", absModelPath,
	)

	// CRITICAL: scriptPath is already absolute, but ensure it for exec
	absScriptPath, err := filepath.Abs(scriptPath)
	if err != nil {
		return fmt.Errorf("failed to get absolute script path: %w", err)
	}

	// Start Python process
	s.cmd = exec.CommandContext(ctx, "python3", absScriptPath)
	s.cmd.Dir = absModelPath // Working directory for relative imports
	// Don't redirect stdout/stderr - let tokenizer output go to logs
	// (This prevents output from interfering with binary's stdout parsing)
	s.cmd.Stdout = nil
	s.cmd.Stderr = nil

	if err := s.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start tokenizer service: %w", err)
	}

	// Wait for service to be ready
	for i := 0; i < 30; i++ {
		if err := s.healthCheck(); err == nil {
			s.running = true
			logger.Infow("Tokenizer service ready", "url", s.baseURL)
			return nil
		}
		select {
		case <-ctx.Done():
			s.cmd.Process.Kill()
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
			// Continue waiting
		}
	}

	s.cmd.Process.Kill()
	return fmt.Errorf("tokenizer service failed to start within 15 seconds")
}

// Stop terminates the Python tokenizer service
func (s *Service) Stop() error {
	if !s.running || s.cmd == nil {
		return nil
	}

	logger := logging.Logger.Sugar()
	logger.Info("Stopping tokenizer service")

	if err := s.cmd.Process.Signal(os.Interrupt); err != nil {
		s.cmd.Process.Kill()
	}

	s.running = false
	return nil
}

// healthCheck pings the tokenizer service
func (s *Service) healthCheck() error {
	resp, err := s.httpClient.Get(s.baseURL + "/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check failed: status %d", resp.StatusCode)
	}

	return nil
}

// Tokenize converts text to token IDs
func (s *Service) Tokenize(ctx context.Context, text string, sessionID int) ([]int32, error) {
	if !s.running {
		return nil, fmt.Errorf("tokenizer service not running")
	}

	req := TokenizeRequest{
		Text:      text,
		SessionID: sessionID,
	}

	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal tokenize request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/tokenize", bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create tokenize request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("tokenize request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("tokenize failed: status %d, body: %s", resp.StatusCode, string(body))
	}

	var tokenResp TokenizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("decode tokenize response: %w", err)
	}

	if tokenResp.Error != "" {
		return nil, fmt.Errorf("tokenizer error: %s", tokenResp.Error)
	}

	return tokenResp.Tokens, nil
}

// Detokenize converts token IDs to text
func (s *Service) Detokenize(ctx context.Context, tokens []int32, sessionID int) (string, error) {
	if !s.running {
		return "", fmt.Errorf("tokenizer service not running")
	}

	req := DetokenizeRequest{
		Tokens:    tokens,
		SessionID: sessionID,
	}

	jsonData, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal detokenize request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/detokenize", bytes.NewReader(jsonData))
	if err != nil {
		return "", fmt.Errorf("create detokenize request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("detokenize request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("detokenize failed: status %d, body: %s", resp.StatusCode, string(body))
	}

	var detokenResp DetokenizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&detokenResp); err != nil {
		return "", fmt.Errorf("decode detokenize response: %w", err)
	}

	if detokenResp.Error != "" {
		return "", fmt.Errorf("tokenizer error: %s", detokenResp.Error)
	}

	return detokenResp.Text, nil
}

// IsRunning returns whether the service is currently running
func (s *Service) IsRunning() bool {
	return s.running
}
