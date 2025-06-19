package llmservice

import (
	"bufio"
	"bytes"
	json "github.com/goccy/go-json"
	"io"
	"net/http"
	"os"
	"strings"

	llama "github.com/go-skynet/go-llama.cpp"
)

type Service interface {
	Generate(prompt string, threads int, cb func(string) bool) error
}

type llamaService struct{ model *llama.LLama }

func NewLLama(path string) (Service, error) {
	m, err := llama.New(path)
	if err != nil {
		return nil, err
	}
	return &llamaService{model: m}, nil
}

func (l *llamaService) Generate(prompt string, threads int, cb func(string) bool) error {
	_, err := l.model.Predict(prompt,
		llama.SetThreads(threads),
		llama.SetTokenCallback(cb))
	return err
}

type vllmService struct{ endpoint string }

func NewVLLM(url string) Service { return &vllmService{endpoint: strings.TrimRight(url, "/")} }

func (v *vllmService) Generate(prompt string, _ int, cb func(string) bool) error {
	data, _ := json.Marshal(map[string]string{"prompt": prompt})
	resp, err := http.Post(v.endpoint+"/generate", "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	cb(string(b))
	return nil
}

type llamaServerService struct{ endpoint string }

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

	r := bufio.NewReader(resp.Body)
	for {
		line, err := r.ReadString('\n')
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

func NewFromEnv(modelPath string) (Service, error) {
	switch strings.ToLower(os.Getenv("FLUXIBRI_BACKEND")) {
	case "vllm", "tensorrt":
		url := os.Getenv("VLLM_ENDPOINT")
		if url == "" {
			url = "http://localhost:8000"
		}
		return NewVLLM(url), nil
	case "llama-server":
		url := os.Getenv("LLAMASERVER_ENDPOINT")
		if url == "" {
			url = "http://localhost:8081"
		}
		return NewLlamaServer(url), nil
	default:
		return NewLLama(modelPath)
	}
}
