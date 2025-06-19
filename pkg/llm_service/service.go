package llmservice

import (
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
type llamaServerService struct{ endpoint string }

func NewVLLM(url string) Service { return &vllmService{endpoint: strings.TrimRight(url, "/")} }
func NewLlamaServer(url string) Service {
	return &llamaServerService{endpoint: strings.TrimRight(url, "/")}
}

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
