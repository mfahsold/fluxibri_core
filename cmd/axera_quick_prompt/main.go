package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func main() {
	// Flags
	model := flag.String("model", expandHome("~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf"), "Path to GGUF model")
	maxTokens := flag.Int("max-tokens", 256, "Max tokens to generate")
	temp := flag.Float64("temperature", 0.7, "Temperature for sampling")
	verbose := flag.Bool("v", false, "Verbose output")
	backend := flag.String("backend", "auto", "Backend: auto, llamacpp, ollama, localai")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, `Quick Axera Prompt Tool

Usage: axera_quick_prompt [flags] "your prompt here"

Flags:
`)
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
Examples:
  axera_quick_prompt "What is 2+2?"
  axera_quick_prompt -v "Explain quantum computing" -max-tokens 500
  axera_quick_prompt -backend ollama "Hello world"
`)
		os.Exit(1)
	}

	prompt := strings.Join(args, " ")

	// Determine backend
	if *backend == "auto" {
		*backend = detectBackend()
		if *verbose {
			fmt.Fprintf(os.Stderr, "🔍 Auto-detected backend: %s\n", *backend)
		}
	}

	// Run prompt
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	switch *backend {
	case "llamacpp":
		if err := promptWithLlamaCpp(*model, prompt, *maxTokens, *temp, *verbose); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Error: %v\n", err)
			os.Exit(1)
		}

	case "ollama":
		if err := promptWithOllama(ctx, prompt, *maxTokens, *temp, *verbose); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Error: %v\n", err)
			os.Exit(1)
		}

	case "localai":
		if err := promptWithLocalAI(ctx, prompt, *maxTokens, *temp, *verbose); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Error: %v\n", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "❌ Unknown backend: %s\n", *backend)
		os.Exit(1)
	}
}

func promptWithLlamaCpp(model, prompt string, maxTokens int, temp float64, verbose bool) error {
	// Try to find llama-cli or llama-server
	llamaCli := findExecutable("llama-cli", "llama-server", "/home/codeai/ax-llm/build/bin/llama-cli")

	if llamaCli == "" {
		return fmt.Errorf("llama-cli not found in PATH or common locations")
	}

	if verbose {
		fmt.Fprintf(os.Stderr, "🚀 Using llama-cli: %s\n", llamaCli)
		fmt.Fprintf(os.Stderr, "📦 Model: %s\n", model)
	}

	// Check model exists
	if _, err := os.Stat(model); err != nil {
		return fmt.Errorf("model not found: %s", model)
	}

	// Run llama-cli
	cmd := exec.Command(llamaCli,
		"-m", model,
		"-n", fmt.Sprintf("%d", maxTokens),
		"-t", "4",
		"-ngl", "99", // Try GPU layers (will fallback to CPU if not available)
		"-temp", fmt.Sprintf("%.2f", temp),
		"-p", prompt,
	)

	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("llama-cli error: %w", err)
	}

	fmt.Println(strings.TrimSpace(string(output)))
	return nil
}

func promptWithOllama(ctx context.Context, prompt string, maxTokens int, temp float64, verbose bool) error {
	ollamaURL := config.GetStringWithFallback("OLLAMA_URL", "http://localhost:11434")

	if verbose {
		fmt.Fprintf(os.Stderr, "🌐 Connecting to Ollama at %s\n", ollamaURL)
	}

	// Check health
	resp, err := http.Get(ollamaURL + "/api/tags")
	if err != nil {
		return fmt.Errorf("ollama not available at %s: %w", ollamaURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("ollama returned status %d", resp.StatusCode)
	}

	// Parse available models
	var tagsResp struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tagsResp); err != nil {
		return err
	}

	if len(tagsResp.Models) == 0 {
		return fmt.Errorf("no models available in ollama")
	}

	model := tagsResp.Models[0].Name
	if verbose {
		fmt.Fprintf(os.Stderr, "📦 Using model: %s\n", model)
	}

	// Send prompt
	reqBody := map[string]interface{}{
		"model":       model,
		"prompt":      prompt,
		"stream":      false,
		"temperature": temp,
	}

	reqJSON, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", ollamaURL+"/api/generate", strings.NewReader(string(reqJSON)))
	req.Header.Set("Content-Type", "application/json")

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("request error: %w", err)
	}
	defer resp.Body.Close()

	var genResp struct {
		Response string `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&genResp); err != nil {
		return err
	}

	fmt.Println(genResp.Response)
	return nil
}

func promptWithLocalAI(ctx context.Context, prompt string, maxTokens int, temp float64, verbose bool) error {
	localAIURL := config.GetStringWithFallback("LOCALAI_URL", "http://localhost:8080")

	if verbose {
		fmt.Fprintf(os.Stderr, "🌐 Connecting to LocalAI at %s\n", localAIURL)
	}

	// Send prompt via OpenAI-compatible API
	reqBody := map[string]interface{}{
		"model":       "gpt-4",
		"messages":    []map[string]string{{"role": "user", "content": prompt}},
		"temperature": temp,
		"max_tokens":  maxTokens,
		"stream":      false,
	}

	reqJSON, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", localAIURL+"/v1/chat/completions", strings.NewReader(string(reqJSON)))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("localai not available at %s: %w", localAIURL, err)
	}
	defer resp.Body.Close()

	var chatResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return err
	}

	if len(chatResp.Choices) > 0 {
		fmt.Println(chatResp.Choices[0].Message.Content)
	}
	return nil
}

func detectBackend() string {
	// Check which backends are available
	if findExecutable("llama-cli", "llama-server") != "" {
		return "llamacpp"
	}

	ollamaURL := config.GetStringWithFallback("OLLAMA_URL", "http://localhost:11434")
	resp, err := http.Get(ollamaURL + "/api/tags")
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == 200 {
			return "ollama"
		}
	}

	localAIURL := config.GetStringWithFallback("LOCALAI_URL", "http://localhost:8080")
	resp, err = http.Get(localAIURL + "/v1/models")
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == 200 {
			return "localai"
		}
	}

	// Default fallback
	return "llamacpp"
}

func findExecutable(names ...string) string {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
		// Also check absolute paths
		if _, err := os.Stat(name); err == nil {
			return name
		}
	}
	return ""
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(os.Getenv("HOME"), path[2:])
	}
	return path
}
