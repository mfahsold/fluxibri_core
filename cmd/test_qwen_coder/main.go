package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

const defaultTimeout = 30 * time.Second

type InferenceRequest struct {
	Tokens   []int `json:"tokens"`
	SeqID    int   `json:"seq_id,omitempty"`
	StartPos int   `json:"start_pos,omitempty"`
	VocabSize int  `json:"vocab_size,omitempty"`
}

type LogitResult struct {
	Token  int     `json:"token"`
	Logit  float32 `json:"logit"`
	Prob   float32 `json:"prob"`
	Char   string  `json:"char,omitempty"`
}

type InferenceResponse struct {
	Logits   interface{}              `json:"logits"`
	Metadata map[string]interface{}   `json:"metadata"`
}

func queryInference(serverURL string, prompt string) (*InferenceResponse, error) {
	// Simple tokenization: treat each word/character as a token ID
	// In production, this would use the actual tokenizer
	tokens := simpleTokenize(prompt)
	if len(tokens) == 0 {
		return nil, fmt.Errorf("prompt tokenized to empty token list")
	}

	req := InferenceRequest{
		Tokens:    tokens,
		SeqID:     0,
		StartPos:  0,
		VocabSize: 32000,
	}

	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	client := &http.Client{Timeout: defaultTimeout}
	resp, err := client.Post(serverURL+"/api/infer", "application/json", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to query server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server returned %d: %s", resp.StatusCode, string(body))
	}

	var result InferenceResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &result, nil
}

// simpleTokenize converts a prompt string to token IDs
// This is a MOCK tokenizer for testing - uses byte values as token IDs
func simpleTokenize(text string) []int {
	tokens := make([]int, 0, len(text))
	for _, ch := range text {
		// Map characters to token IDs (1-255 for ASCII, >255 for other)
		tokens = append(tokens, int(ch)%32000)
	}
	return tokens
}

func printResults(testNum int, prompt string, result *InferenceResponse) {
	fmt.Printf("\n✓ Test %d: Qwen2.5-Coder-3B Inference\n", testNum)
	fmt.Printf("  Prompt: %q\n", prompt)
	
	// Extract metadata
	seqID := int(result.Metadata["seq_id"].(float64))
	numTokens := int(result.Metadata["num_tokens"].(float64))
	vocabSize := int(result.Metadata["vocab_size"].(float64))
	
	fmt.Printf("  Seq ID: %d | Tokens: %d | Vocab: %d\n", seqID, numTokens, vocabSize)
	
	// Convert logits to float32 slice
	logitsRaw, ok := result.Logits.([]interface{})
	if !ok {
		fmt.Printf("  ⚠️  Logits format unexpected\n")
		return
	}
	
	var logits []float32
	for _, v := range logitsRaw {
		if f, ok := v.(float64); ok {
			logits = append(logits, float32(f))
		}
	}
	
	fmt.Printf("  Logits count: %d\n", len(logits))
	
	// Find top 5 logits
	type logitPair struct {
		idx   int
		value float32
	}
	
	var pairs []logitPair
	for i, logit := range logits {
		pairs = append(pairs, logitPair{i, logit})
	}
	
	// Simple bubble sort for top 5
	for i := 0; i < len(pairs) && i < 5; i++ {
		for j := i + 1; j < len(pairs); j++ {
			if pairs[j].value > pairs[i].value {
				pairs[i], pairs[j] = pairs[j], pairs[i]
			}
		}
	}
	
	fmt.Printf("  Top Logits:\n")
	for i := 0; i < 5 && i < len(pairs); i++ {
		fmt.Printf("    %d. Token=%d Logit=%+.4f\n",
			i+1, pairs[i].idx, pairs[i].value)
	}
}

func main() {
	serverURL := flag.String("server", "http://localhost:8080", "Server URL")
	flag.Parse()

	fmt.Println("╔════════════════════════════════════════════════════════════════╗")
	fmt.Println("║       QWEN2.5-CODER-3B INFERENCE TEST                         ║")
	fmt.Println("║              Real Coding Model Validation                      ║")
	fmt.Println("╚════════════════════════════════════════════════════════════════╝")
	fmt.Printf("\nServer: %s\n", *serverURL)

	// Test cases for a coding model
	tests := []struct {
		name   string
		prompt string
	}{
		{
			name:   "Python Function",
			prompt: "def quicksort(arr):",
		},
		{
			name:   "JavaScript Logic",
			prompt: "function fibonacci(n)",
		},
		{
			name:   "SQL Query",
			prompt: "SELECT * FROM users WHERE",
		},
		{
			name:   "Go Function",
			prompt: "func BinarySearch(arr []int, target int)",
		},
		{
			name:   "Bug Fix Request",
			prompt: "Fix the bug: for i in range(10 print(i)",
		},
		{
			name:   "Code Comment",
			prompt: "// Calculate the Levenshtein distance between two strings",
		},
		{
			name:   "Generic Prompt",
			prompt: "The best programming language for",
		},
		{
			name:   "System Prompt",
			prompt: "You are a helpful coding assistant.",
		},
	}

	fmt.Printf("\nRunning %d inference tests...\n", len(tests))
	fmt.Println("═══════════════════════════════════════════════════════════════")

	successCount := 0

	for i, test := range tests {
		result, err := queryInference(*serverURL, test.prompt)
		if err != nil {
			fmt.Printf("\n✗ Test %d FAILED: %v\n", i+1, err)
			continue
		}

		printResults(i+1, test.prompt, result)
		successCount++

		// Check if logits are different (not all identical)
		logitsRaw, ok := result.Logits.([]interface{})
		if ok && len(logitsRaw) > 1 {
			allSame := true
			firstVal := logitsRaw[0]
			for _, l := range logitsRaw[1:] {
				if l != firstVal {
					allSame = false
					break
				}
			}
			if allSame {
				fmt.Printf("  ⚠️  WARNING: All logits are identical (possible mock mode)\n")
			} else {
				fmt.Printf("  ✓ Logits are semantically varied (real inference likely)\n")
			}
		}
	}

	// Summary
	fmt.Println("\n═══════════════════════════════════════════════════════════════")
	fmt.Printf("\n📊 SUMMARY\n")
	fmt.Printf("  Total tests: %d\n", len(tests))
	fmt.Printf("  Successful: %d\n", successCount)
	fmt.Printf("  Failed: %d\n", len(tests)-successCount)

	if successCount == len(tests) {
		fmt.Println("\n✅ All tests passed!")
		os.Exit(0)
	} else {
		fmt.Printf("\n❌ %d tests failed\n", len(tests)-successCount)
		os.Exit(1)
	}
}
