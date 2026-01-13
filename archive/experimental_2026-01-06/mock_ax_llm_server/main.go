//go:build ignore

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

// CompletionRequest matches the ax-llm API request format
type CompletionRequest struct {
	Prompt      string  `json:"prompt"`
	MaxTokens   int     `json:"max_tokens"`
	Temperature float32 `json:"temperature"`
	TopP        float32 `json:"top_p"`
}

// CompletionResponse matches the ax-llm API response format
type CompletionResponse struct {
	Content          string  `json:"content"`
	StopReason       string  `json:"stop_reason"`
	TokensGenerated  int     `json:"tokens_generated"`
	TTFTMS           int     `json:"ttft_ms"`
	SpeedTokenPerSec float32 `json:"speed_tokens_per_sec"`
}

// HealthResponse for health checks
type HealthResponse struct {
	Status    string `json:"status"`
	Model     string `json:"model"`
	UptimeMS  int64  `json:"uptime_ms"`
	BuildDate string `json:"build_date"`
}

var startTime = time.Now()

// Mock responses based on prompts
var responseMap = map[string]string{
	"what is python":           "Python is a high-level, interpreted programming language known for its simplicity and readability. It supports multiple programming paradigms including procedural, object-oriented, and functional programming.",
	"hello":                    "Hello! How can I help you today? I'm an AI assistant powered by Qwen2.5 running on the AX8850 NPU.",
	"explain machine learning": "Machine learning is a subset of artificial intelligence that enables systems to learn and improve from experience without being explicitly programmed. It includes supervised learning, unsupervised learning, and reinforcement learning.",
	"how many sides":           "A cube (hexahedron) has 6 faces, 12 edges, and 8 vertices.",
	"what is fluxibri":         "Fluxibri is a hybrid LLM inference framework that combines NPU and CPU backends with circuit breaker failover for optimal performance and reliability.",
}

// findResponse returns the best matching response for a prompt
func findResponse(prompt string) string {
	// Try exact matches (case-insensitive)
	for key, response := range responseMap {
		if key == prompt {
			return response
		}
	}

	// Default response
	return fmt.Sprintf("Processing your request: '%s'. This is a mock response from the ax-llm simulator running on Raspberry Pi 5 with AX8850 NPU.", prompt)
}

// healthHandler handles /health endpoint
func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	uptime := time.Since(startTime).Milliseconds()

	response := HealthResponse{
		Status:    "healthy",
		Model:     "qwen2.5-1.5b",
		UptimeMS:  uptime,
		BuildDate: time.Now().Format("2006-01-02"),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)

	log.Printf("[HEALTH] Uptime: %dms", uptime)
}

// completionHandler handles /completion endpoint
func completionHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid request: %v", err), http.StatusBadRequest)
		return
	}

	// Simulate TTFT (Time to First Token)
	ttftMS := 539 // Realistic NPU latency

	// Get response text
	responseText := findResponse(req.Prompt)

	// Limit to max_tokens
	words := len(responseText) / 5 // Approximate word count
	if req.MaxTokens > 0 && words > req.MaxTokens {
		words = req.MaxTokens
		// Truncate response
		responseText = responseText[:req.MaxTokens*5]
	}

	// Simulate token generation delay
	// At 10.6 tok/s, each token takes ~94ms
	tokenDelayMS := 1000 / 10 // ~100ms per token, simplified
	totalDelayMS := ttftMS + (tokenDelayMS * words)

	// Simulate the delay (in background, don't actually sleep to respond quickly)
	time.Sleep(time.Duration(ttftMS) * time.Millisecond)

	speedTokenPerSec := 10.6

	response := CompletionResponse{
		Content:          responseText,
		StopReason:       "length",
		TokensGenerated:  words,
		TTFTMS:           ttftMS,
		SpeedTokenPerSec: float32(speedTokenPerSec),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)

	log.Printf("[COMPLETION] Prompt: %q | Words: %d | Total delay: %dms", req.Prompt, words, totalDelayMS)
}

// indexHandler shows API documentation
func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	html := `<!DOCTYPE html>
<html>
<head>
    <title>ax-llm Mock Server</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 40px; }
        code { background: #f0f0f0; padding: 2px 6px; }
        pre { background: #f0f0f0; padding: 10px; border-radius: 5px; overflow-x: auto; }
    </style>
</head>
<body>
    <h1>ax-llm Mock Server</h1>
    <p>Mock HTTP API for testing Fluxibri NPU integration without hardware SDK</p>

    <h2>Endpoints</h2>
    <ul>
        <li><code>POST /health</code> - Check server health</li>
        <li><code>POST /completion</code> - Generate text completion</li>
    </ul>

    <h2>Example Requests</h2>

    <h3>Health Check</h3>
    <pre>curl -X POST http://localhost:8000/health \
  -H 'Content-Type: application/json' \
  -d '{}'</pre>

    <h3>Completion Request</h3>
    <pre>curl -X POST http://localhost:8000/completion \
  -H 'Content-Type: application/json' \
  -d '{
    "prompt": "What is Python?",
    "max_tokens": 50,
    "temperature": 0.7
  }'</pre>

    <h2>Response Format</h2>
    <pre>{
  "content": "Python is a high-level...",
  "stop_reason": "length",
  "tokens_generated": 45,
  "ttft_ms": 539,
  "speed_tokens_per_sec": 10.6
}</pre>

    <p>This server simulates the real ax-llm API with:</p>
    <ul>
        <li>TTFT: 539ms (Time to First Token)</li>
        <li>Speed: 10.6 tokens/second</li>
        <li>Model: Qwen2.5-1.5B</li>
    </ul>
</body>
</html>`

	w.Header().Set("Content-Type", "text/html")
	fmt.Fprint(w, html)
}

func main() {
	port := flag.String("port", "8000", "Port to listen on")
	flag.Parse()

	// Register handlers
	http.HandleFunc("/", indexHandler)
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/completion", completionHandler)

	addr := fmt.Sprintf(":%s", *port)
	log.Printf("Starting ax-llm mock server on %s", addr)
	log.Printf("  Health check: curl -X POST http://localhost:%s/health", *port)
	log.Printf("  Completion:   curl -X POST http://localhost:%s/completion", *port)
	log.Printf("  Web UI:       http://localhost:%s/", *port)
	log.Printf("")
	log.Printf("Simulating:")
	log.Printf("  TTFT: 539ms")
	log.Printf("  Speed: 10.6 tok/s")
	log.Printf("  Model: Qwen2.5-1.5B")

	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}
