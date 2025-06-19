package llmservice

import (
	"bufio"
	"bytes"
	json "github.com/goccy/go-json"
	"io"
	"net/http"
	"os"
	"strings"
)

type Service interface {
	Generate(prompt string, threads int, cb func(string) bool) error
}

type vllmService struct{ endpoint string }
type llamaServerService struct{ endpoint string }

func NewVLLM(url string) Service { return &vllmService{endpoint: strings.TrimRight(url, "/")} }
func NewLlamaServer(url string) Service {
	return &llamaServerService{endpoint: strings.TrimRight(url, "/")}
}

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

func (l *llamaServerService) Generate(prompt string, _ int, cb func(string) bool) error {
	data, _ := json.Marshal(map[string]string{"prompt": prompt})
	resp, err := http.Post(l.endpoint+"/generate", "application/json", bytes.NewReader(data))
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

func NewFromEnv(modelPath string) (Service, error) {
	switch strings.ToLower(os.Getenv("FLUXIBRI_BACKEND")) {
	case "llama-server":
		url := os.Getenv("LLAMA_SERVER_ENDPOINT")
		if url == "" {
			url = "http://localhost:8080"
		}
		return NewLlamaServer(url), nil
	case "vllm", "tensorrt":
		url := os.Getenv("VLLM_ENDPOINT")
		if url == "" {
			url = "http://localhost:8000"
		}
		return NewVLLM(url), nil
	default:
		return NewLLama(modelPath)
	}
}
