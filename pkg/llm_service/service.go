// pkg/llm_service/service.go
package llm_service

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// Service is the interface für alle LLM-Backends.
type Service interface {
	Generate(prompt string, threads int, cb func(string) bool) error
	Embed(input string) ([]float64, error)
	Close() error
}

// --- VLLM HTTP‐Client ---
type vllmService struct{ endpoint string }

// NewVLLM returns a Service that calls a vLLM HTTP endpoint.
func NewVLLM(url string) Service { return &vllmService{endpoint: strings.TrimRight(url, "/")} }

func (v *vllmService) Generate(prompt string, _ int, cb func(string) bool) error {
	data, _ := json.Marshal(map[string]any{"prompt": prompt, "stream": true})
	resp, err := http.Post(v.endpoint+"/generate", "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			payload := strings.TrimPrefix(line, "data: ")
			if payload == "[DONE]" {
				break
			}
			var msg struct {
				Choices []struct {
					Text string `json:"text"`
				} `json:"choices"`
			}
			if err := json.Unmarshal([]byte(payload), &msg); err != nil {
				continue
			}
			for _, c := range msg.Choices {
				if !cb(c.Text) {
					return nil
				}
			}
		}
		return scanner.Err()
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	cb(string(b))
	return nil
}

func (v *vllmService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("vllm backend has no embedding endpoint")
}

func (v *vllmService) Close() error { return nil }

// --- Llama-Server REST-Client ---
type llamaServerService struct{ endpoint string }

// NewLlamaServer returns a Service für die llama-server REST API.
func NewLlamaServer(url string) Service {
	return &llamaServerService{endpoint: strings.TrimRight(url, "/")}
}

func (s *llamaServerService) Generate(prompt string, _ int, cb func(string) bool) error {
	req := map[string]any{"prompt": prompt, "stream": true}
	data, _ := json.Marshal(req)
	resp, err := http.Post(s.endpoint+"/v1/completions", "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("llama-server: %s", strings.TrimSpace(string(b)))
	}

	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" || payload == "" {
			continue
		}
		var msg struct {
			Choices []struct {
				Text  string `json:"text"`
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &msg); err != nil {
			continue
		}
		if len(msg.Choices) == 0 {
			continue
		}
		tok := msg.Choices[0].Text
		if tok == "" {
			tok = msg.Choices[0].Delta.Content
		}
		if tok != "" {
			if !cb(tok) {
				break
			}
		}
	}
	return nil
}

func (s *llamaServerService) Embed(input string) ([]float64, error) {
	req := map[string]any{"input": input}
	data, _ := json.Marshal(req)
	resp, err := http.Post(s.endpoint+"/v1/embeddings", "application/json", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("llama-server: %s", strings.TrimSpace(string(b)))
	}

	var res struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}
	var vec []float64
	if err := json.Unmarshal(res.Data, &vec); err == nil {
		return vec, nil
	}
	var arr []struct {
		Embedding []float64 `json:"embedding"`
	}
	if err := json.Unmarshal(res.Data, &arr); err == nil && len(arr) > 0 {
		return arr[0].Embedding, nil
	}
	return nil, fmt.Errorf("llama-server: invalid embedding response")
}

func (s *llamaServerService) Close() error { return nil }

// --- llama.cpp-Backend Stubs ---
type llamaService struct{ modelPath string }

// NewLLama returns a Service für das lokale llama.cpp-Backend.
func NewLLama(modelPath string) (Service, error) {
	return &llamaService{modelPath: modelPath}, nil
}

func (l *llamaService) Generate(prompt string, threads int, cb func(string) bool) error {
	return fmt.Errorf("llama.cpp Generate not implemented")
}

func (l *llamaService) Embed(input string) ([]float64, error) {
	return nil, fmt.Errorf("llama.cpp Embed not implemented")
}

func (l *llamaService) Close() error {
	return nil
}

// NewONNXService ist ein Stub für den ONNX-Backend.
func NewONNXService(path string) (Service, error) {
	return nil, fmt.Errorf("onnx backend not implemented")
}

// NewFromEnv wählt das Backend anhand von ENV aus.
func NewFromEnv(modelPath string) (Service, error) {
	backend := strings.ToLower(os.Getenv("FLUXIBRI_BACKEND"))
	if backend == "" {
		backend = "llama.cpp"
	}
	switch backend {
	case "onnx":
		path := os.Getenv("ONNX_MODEL_PATH")
		if path == "" {
			path = os.Getenv("SMALL_MODEL_PATH")
		}
		svc, err := NewONNXService(path)
		if err == nil {
			return svc, nil
		}
		if os.Getenv("FLUXIBRI_BACKEND") != "" {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "onnx backend unavailable: %v, falling back to llama.cpp\n", err)
		if modelPath == "" {
			modelPath = os.Getenv("SMALL_MODEL_PATH")
		}
		if modelPath == "" {
			return nil, fmt.Errorf("model path not specified; set SMALL_MODEL_PATH")
		}
		return NewLLama(modelPath)
	case "vllm", "tensorrt":
		url := os.Getenv("VLLM_ENDPOINT")
		if url == "" {
			url = "http://localhost:8000"
		}
		return NewVLLM(url), nil
	case "llama-server":
		url := os.Getenv("LLAMA_SERVER_ENDPOINT")
		if url == "" {
			url = os.Getenv("LLAMASERVER_ENDPOINT")
		}
		if url == "" {
			url = "http://localhost:8081"
		}
		return NewLlamaServer(url), nil
	default:
		if modelPath == "" {
			modelPath = os.Getenv("SMALL_MODEL_PATH")
		}
		if modelPath == "" {
			return nil, fmt.Errorf("model path not specified; set SMALL_MODEL_PATH")
		}
		return NewLLama(modelPath)
	}
}
