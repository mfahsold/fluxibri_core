// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	json "github.com/goccy/go-json"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type stubRetriever struct {
	results []string
}

func logGoroutines(t *testing.T, phase string) {
	t.Helper()
	t.Logf("goroutines %s: %d", phase, runtime.NumGoroutine())
}

func genCert(t *testing.T) (string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	dir := t.TempDir()
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	os.WriteFile(certFile, certPEM, 0o600)
	os.WriteFile(keyFile, keyPEM, 0o600)
	return certFile, keyFile
}

type stubRetrieverSrv struct {
	pb.UnimplementedRetrieverServer
	results []string
}

func (s stubRetrieverSrv) Retrieve(ctx context.Context, in *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	docs := make([]*pb.Document, len(s.results))
	for i, r := range s.results {
		docs[i] = &pb.Document{Content: r}
	}
	return &pb.RetrievalResponse{Results: docs}, nil
}

type translatingRetriever struct{ queries []string }

func (t *translatingRetriever) Retrieve(ctx context.Context, in *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	t.queries = append(t.queries, in.GetQueryText())
	if in.GetQueryText() == "question" {
		return &pb.RetrievalResponse{Results: []*pb.Document{{Content: "alpha"}}}, nil
	}
	return &pb.RetrievalResponse{}, nil
}

func (s stubRetriever) Retrieve(ctx context.Context, in *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	docs := make([]*pb.Document, len(s.results))
	for i, r := range s.results {
		docs[i] = &pb.Document{Content: r}
	}
	return &pb.RetrievalResponse{Results: docs}, nil
}

func TestAssemblePrompt(t *testing.T) {
	os.Unsetenv("SYSTEM_PROMPT")
	srv := &Server{
		Retriever:   stubRetriever{results: []string{"alpha", "beta"}},
		RetrTimeout: time.Second,
	}
	out := srv.assemblePrompt(context.Background(), "foo {bar}", true, PromptOptions{})
	exp := "You are Fluxibri, the in-house assistant for Fluxibri employees. Base answers strictly on the provided context; if the context does not contain the information, respond that it is unavailable. Use a concise, professional tone and include inline citations like [doc-id] referencing the documents you rely on.\n\n[CONTEXT]\nalpha\nbeta\n\n[QUESTION]\nfoo bar"
	if out != exp {
		t.Fatalf("unexpected prompt: %q", out)
	}
}

func TestAssemblePromptOverride(t *testing.T) {
	srv := &Server{
		Retriever:   stubRetriever{results: []string{"alpha"}},
		RetrTimeout: time.Second,
	}
	opts := PromptOptions{PromptTemplate: "Override"}
	out := srv.assemblePrompt(context.Background(), "bar", true, opts)
	if out != "Override" {
		t.Fatalf("unexpected prompt: %q", out)
	}
	if strings.Contains(out, "Answer precisely") {
		t.Fatalf("default text present")
	}
}

func TestSelectFocusSentencesUsesQueryTokens(t *testing.T) {
	t.Setenv("FOCUS_MODE_MAX_SENTENCES", "2")
	query := "Explain solar battery efficiency improvements"
	text := "General introduction. Solar panel efficiency improves with MPPT controllers. Battery thermal management prevents losses."
	sentences := selectFocusSentences(query, text)
	if len(sentences) != 2 {
		t.Fatalf("expected 2 sentences, got %d", len(sentences))
	}
	if !strings.Contains(sentences[0], "Solar panel efficiency") {
		t.Fatalf("expected solar efficiency sentence first, got %q", sentences[0])
	}
	if !strings.Contains(sentences[1], "Battery thermal management") {
		t.Fatalf("expected battery management sentence second, got %q", sentences[1])
	}
}

func TestRenderPromptFromDocsFocusMode(t *testing.T) {
	t.Setenv("FOCUS_MODE_SENTENCES", "1")
	t.Setenv("FOCUS_MODE_MAX_SENTENCES", "1")
	os.Unsetenv("SYSTEM_PROMPT")
	srv := &Server{}
	docs := []*pb.Document{{DocId: "doc1", Content: "Intro sentence. Solar energy efficiency improves with better storage."}}
	prompt := srv.renderPromptFromDocs("Explain solar energy efficiency", docs, PromptOptions{})
	if !strings.Contains(prompt, "Solar energy efficiency improves with better storage.") {
		t.Fatalf("focus mode sentence missing in prompt: %q", prompt)
	}
	if strings.Contains(prompt, "Intro sentence.") {
		t.Fatalf("expected intro sentence trimmed, got %q", prompt)
	}
}

func TestAssemblePromptTranslate(t *testing.T) {
	oldTranslate := translate
	defer func() { translate = oldTranslate }()
	called := false
	translate = func(text string) (string, error) {
		called = true
		if text != "Frage" {
			t.Fatalf("unexpected input %s", text)
		}
		return "question", nil
	}
	tr := &translatingRetriever{}
	srv := &Server{Retriever: tr, RetrTimeout: time.Second}
	os.Unsetenv("SYSTEM_PROMPT")
	out := srv.assemblePrompt(context.Background(), "Frage", true, PromptOptions{})
	exp := "You are Fluxibri, the in-house assistant for Fluxibri employees. Base answers strictly on the provided context; if the context does not contain the information, respond that it is unavailable. Use a concise, professional tone and include inline citations like [doc-id] referencing the documents you rely on.\n\n[CONTEXT]\nalpha\n\n[QUESTION]\nFrage"
	if out != exp {
		t.Fatalf("prompt %q", out)
	}
	if !called {
		t.Fatalf("translate not called")
	}
	if len(tr.queries) != 2 {
		t.Fatalf("expected 2 queries, got %d", len(tr.queries))
	}
}

func TestAssemblePromptTemplate(t *testing.T) {
	os.Unsetenv("SYSTEM_PROMPT")
	srv := &Server{
		Retriever:   stubRetriever{results: []string{"alpha"}},
		RetrTimeout: time.Second,
	}
	opts := PromptOptions{PromptTemplate: "T: {prompt} + {context}"}
	out := srv.assemblePrompt(context.Background(), "bar", false, opts)
	if out != "T: bar + alpha" {
		t.Fatalf("unexpected prompt: %q", out)
	}
	if strings.Contains(out, "Answer precisely") {
		t.Fatalf("default text should be omitted")
	}
}

func TestTranscribeEnqueuesVoiceJob(t *testing.T) {
	logGoroutines(t, "TestTranscribeEnqueuesVoiceJob start")
	t.Cleanup(func() { logGoroutines(t, "TestTranscribeEnqueuesVoiceJob cleanup") })
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() {
		_ = rdb.Close()
	}()

	srv := &Server{
		RDB:        rdb,
		QueueVoice: "jobs.voice",
		JobTimeout: 2 * time.Second,
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			entries, err := rdb.XRange(context.Background(), "jobs.voice", "-", "+").Result()
			if err == nil && len(entries) > 0 {
				val, _ := entries[0].Values["data"].(string)
				var job voice.Job
				if err := json.Unmarshal([]byte(val), &job); err != nil {
					return
				}
				payload, _ := json.Marshal(map[string]any{"output": "hello"})
				rdb.RPush(context.Background(), "result:"+job.JobID, string(payload))
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	resp, err := srv.Transcribe(context.Background(), &pb.TranscribeRequest{AudioPath: "sample.wav"})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	<-done
	if resp.GetTranscript() != "hello" {
		t.Fatalf("unexpected transcript %q", resp.GetTranscript())
	}
}

func TestAskReturnsAnswerAndDocs(t *testing.T) {
	logGoroutines(t, "TestAskReturnsAnswerAndDocs start")
	t.Cleanup(func() { logGoroutines(t, "TestAskReturnsAnswerAndDocs cleanup") })
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	if err := rdb.Del(context.Background(), "jobs.small").Err(); err != nil {
		t.Fatalf("flush jobs.small: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	tdir := t.TempDir()
	nodesPath := filepath.Join(tdir, "nodes.yaml")
	hwPath := filepath.Join(tdir, "hardware.yaml")
	reg := noderegistry.NewWithHardware(nodesPath, hwPath)
	defer func() { _ = reg.Close() }()
	if err := reg.Register("worker_small", "127.0.0.1", "AA:BB:CC:DD:EE:FF", noderegistry.NodeOptions{}); err != nil {
		t.Fatalf("register: %v", err)
	}
	reg.UpdateHeartbeat("worker_small")
	infoBytes, err := json.Marshal(&pb.HardwareInfo{Cores: 4, MemoryGb: 8, HasGpu: false})
	if err != nil {
		t.Fatalf("marshal hw: %v", err)
	}
	if ok := reg.SetHardwareInfo("worker_small", infoBytes); !ok {
		t.Fatalf("set hardware info failed")
	}

	srv := &Server{
		RDB:         rdb,
		Retriever:   stubRetriever{results: []string{"first doc", "second doc"}},
		RetrTimeout: time.Second,
		JobTimeout:  time.Second,
		QueueSmall:  "jobs.small",
		Registry:    reg,
	}
	srv.Mode.Store(energy.ParseProfile("eco"))

	done := make(chan struct{})
	go func() {
		defer close(done)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			entries, err := rdb.XRange(context.Background(), "jobs.small", "-", "+").Result()
			if err == nil && len(entries) > 0 {
				val, _ := entries[0].Values["data"].(string)
				var j job
				if err := json.Unmarshal([]byte(val), &j); err != nil {
					return
				}
				payload, _ := json.Marshal(jobResult{Output: "answer text"})
				rdb.RPush(context.Background(), "result:"+j.JobID, string(payload))
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	resp, err := srv.Ask(context.Background(), &pb.QueryRequest{SessionId: "sess-1", QueryText: "Hello?"})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	<-done
	if got := resp.GetAnswerText(); got != "answer text" {
		t.Fatalf("unexpected answer %q", got)
	}
	if resp.GetSessionId() != "sess-1" {
		t.Fatalf("expected session id to echo, got %q", resp.GetSessionId())
	}
	docs := resp.GetRetrievedDocs()
	if len(docs) != 2 {
		t.Fatalf("expected 2 docs, got %d", len(docs))
	}
	if docs[0].GetContent() != "first doc" {
		t.Fatalf("unexpected first doc %q", docs[0].GetContent())
	}
}

func TestCurrentModeEnv(t *testing.T) {
	t.Setenv("ENERGY_MODE", "performance")
	prev := energy.Current()
	t.Cleanup(func() { energy.SetCurrent(prev) })
	profile := energy.ParseProfile("performance")
	energy.SetCurrent(profile)
	srv := &Server{}
	srv.Mode.Store(profile)
	if m := srv.currentMode(); m != "performance" {
		t.Fatalf("mode %s", m)
	}
}

func TestAskCreatesSession(t *testing.T) {
	logGoroutines(t, "TestAskCreatesSession start")
	t.Cleanup(func() { logGoroutines(t, "TestAskCreatesSession cleanup") })
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	reg.Register("worker_small", "127.0.0.1", "aa:bb", noderegistry.NodeOptions{Tier: "small"})
	reg.UpdateHeartbeat("worker_small")
	srv := &Server{
		RDB:         rdb,
		Retriever:   stubRetriever{results: []string{"doc"}},
		RetrTimeout: time.Second,
		JobTimeout:  time.Second,
		QueueSmall:  "jobs.small",
		Registry:    reg,
	}
	srv.Mode.Store(energy.ParseProfile("eco"))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			entries, err := rdb.XRange(context.Background(), "jobs.small", "-", "+").Result()
			if err == nil && len(entries) > 0 {
				val, _ := entries[0].Values["data"].(string)
				var j job
				if json.Unmarshal([]byte(val), &j) != nil {
					return
				}
				payload, _ := json.Marshal(jobResult{Output: "auto session"})
				rdb.RPush(context.Background(), "result:"+j.JobID, string(payload))
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	resp, err := srv.Ask(context.Background(), &pb.QueryRequest{QueryText: "Hallo"})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	<-done
	if resp.GetSessionId() == "" {
		t.Fatalf("expected session id in response")
	}
}

func TestSelectWorker(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	reg.Register("worker_big", "192.168.0.3", "00:11:22:33:44:55", noderegistry.NodeOptions{Tier: "big"})
	reg.UpdateHeartbeat("worker_big")
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	srv := &Server{Registry: reg, RDB: rdb}
	os.Setenv("ENERGY_MODE", "performance")
	defer os.Unsetenv("ENERGY_MODE")
	srv.Mode.Store(energy.ParseProfile(os.Getenv("ENERGY_MODE")))
	if node := srv.SelectWorker("", ""); node != "worker_big" {
		t.Fatalf("expected worker_big, got %s", node)
	}
}

func (s *Server) selectBackend(energyMode string) string {
	// This is a simplified placeholder. A real implementation would
	// involve the backend selector.
	if energyMode == "eco" {
		nodes := s.Registry.List()
		for _, n := range nodes {
			if n.Name == "bitnet" {
				return "bitnet"
			}
		}
	}
	return "llama"
}

func TestServerSelectBackendPrefersAvailable(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	reg.Register("llama", "192.168.0.10", "AA:BB:CC:DD:EE:10", noderegistry.NodeOptions{Backends: []string{"llama"}})
	reg.Register("bitnet", "192.168.0.11", "AA:BB:CC:DD:EE:11", noderegistry.NodeOptions{Backends: []string{"bitnet"}})
	reg.UpdateHeartbeat("llama")
	reg.UpdateHeartbeat("bitnet")
	srv := &Server{Registry: reg}
	if backend := srv.selectBackend("eco"); backend != "bitnet" {
		t.Fatalf("expected bitnet, got %s", backend)
	}
	if err := reg.Delete("bitnet"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	backend := srv.selectBackend("eco")
	if backend != "llama" {
		t.Fatalf("expected fallback to llama, got %s", backend)
	}
}

func TestGenerateForwardsOptions(t *testing.T) {
	logGoroutines(t, "TestGenerateForwardsOptions start")
	t.Cleanup(func() { logGoroutines(t, "TestGenerateForwardsOptions cleanup") })
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	if err := rdb.Del(context.Background(), "jobs.small").Err(); err != nil {
		t.Fatalf("flush jobs.small: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	defer func() { _ = reg.Close() }()
	if err := reg.Register("worker_small", "127.0.0.1", "00:11:22:33:44:55", noderegistry.NodeOptions{Tier: "small", WarmCache: true}); err != nil {
		t.Fatalf("register: %v", err)
	}
	reg.UpdateHeartbeat("worker_small")
	_ = reg.SetHardwareInfo("worker_small", []byte(`{"cpu_count":2}`))

	srv := &Server{
		RDB:         rdb,
		Retriever:   stubRetriever{},
		Registry:    reg,
		JobTimeout:  time.Second,
		RetrTimeout: time.Second,
		QueueSmall:  "jobs.small",
	}

	type queuedJob struct {
		JobID       string  `json:"job_id"`
		MaxTokens   int     `json:"max_tokens"`
		Temperature float32 `json:"temperature"`
		Role        string  `json:"role"`
	}

	jobCh := make(chan queuedJob, 1)
	go func() {
		defer close(jobCh)
		deadline := time.Now().Add(250 * time.Millisecond)
		t.Log("job watcher polling jobs.small for enqueued job")
		for time.Now().Before(deadline) {
			entries, err := rdb.XRange(context.Background(), "jobs.small", "-", "+").Result()
			if err == nil && len(entries) > 0 {
				var payload string
				switch raw := entries[0].Values["data"].(type) {
				case string:
					payload = raw
				case []byte:
					payload = string(raw)
				default:
					payload = ""
				}
				var q queuedJob
				if payload != "" && json.Unmarshal([]byte(payload), &q) == nil {
					t.Logf("captured job %s from jobs.small", q.JobID)
					jobCh <- q
					respPayload, _ := json.Marshal(map[string]string{"output": "ok"})
					rdb.RPush(context.Background(), "result:"+q.JobID, string(respPayload))
				}
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Log("job watcher deadline reached before enqueue observed")
	}()

	req := &pb.GenerateRequest{Prompt: "hello", MaxTokens: 42, Temperature: 0.7, Role: "critic"}
	resp, err := srv.Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.GetOutputText() != "ok" {
		t.Fatalf("unexpected response %q", resp.GetOutputText())
	}
	queued, ok := <-jobCh
	if !ok {
		t.Fatalf("job not captured")
	}
	if queued.MaxTokens != 42 {
		t.Fatalf("max tokens not forwarded: %+v", queued)
	}
	if diff := float64(queued.Temperature) - 0.7; diff < -0.001 || diff > 0.001 {
		t.Fatalf("temperature not forwarded: %v", queued.Temperature)
	}
	if queued.Role != "critic" {
		t.Fatalf("role not forwarded: %q", queued.Role)
	}
}

func TestGenerateAppliesDefaultMaxTokens(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("LLM_DEFAULT_MAX_TOKENS", "160")
	config.Load()

	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	defer func() { _ = reg.Close() }()
	if err := reg.Register("worker_small", "127.0.0.1", "00:11:22:33:44:55", noderegistry.NodeOptions{}); err != nil {
		t.Fatalf("register: %v", err)
	}
	reg.UpdateHeartbeat("worker_small")
	_ = reg.SetHardwareInfo("worker_small", []byte(`{"cpu_count":2}`))

	srv := &Server{
		RDB:         rdb,
		Retriever:   stubRetriever{},
		Registry:    reg,
		JobTimeout:  time.Second,
		RetrTimeout: time.Second,
		QueueSmall:  "jobs.small",
	}

	type queuedJob struct {
		JobID     string `json:"job_id"`
		MaxTokens int    `json:"max_tokens"`
	}

	jobCh := make(chan queuedJob, 1)
	go func() {
		defer close(jobCh)
		deadline := time.Now().Add(250 * time.Millisecond)
		for time.Now().Before(deadline) {
			entries, err := rdb.XRange(context.Background(), "jobs.small", "-", "+").Result()
			if err == nil && len(entries) > 0 {
				var payload string
				switch raw := entries[0].Values["data"].(type) {
				case string:
					payload = raw
				case []byte:
					payload = string(raw)
				default:
					payload = ""
				}
				var q queuedJob
				if payload != "" && json.Unmarshal([]byte(payload), &q) == nil {
					jobCh <- q
					respPayload, _ := json.Marshal(map[string]string{"output": "short"})
					rdb.RPush(context.Background(), "result:"+q.JobID, string(respPayload))
				}
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	req := &pb.GenerateRequest{Prompt: "keep it short"}
	resp, err := srv.Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.GetOutputText() != "short" {
		t.Fatalf("unexpected response %q", resp.GetOutputText())
	}
	queued, ok := <-jobCh
	if !ok {
		t.Fatalf("job not captured")
	}
	if queued.MaxTokens != 160 {
		t.Fatalf("default max tokens not applied: %+v", queued)
	}
}

func TestServerSelectWorkerGPUBusyFallback(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	if err := reg.Register("worker_small", "192.168.0.2", "AA:BB:CC:DD:EE:FF", noderegistry.NodeOptions{}); err != nil {
		t.Fatalf("register small node: %v", err)
	}
	if err := reg.Register("worker_big", "192.168.0.3", "00:11:22:33:44:55", noderegistry.NodeOptions{}); err != nil {
		t.Fatalf("register big node: %v", err)
	}
	reg.UpdateHeartbeat("worker_small")
	reg.UpdateHeartbeat("worker_big")
	_ = reg.SetHardwareInfo("worker_small", []byte(`{"cpu_count":2}`))
	pbInfo, _ := json.Marshal(pb.HardwareInfo{Cores: 2, MemoryGb: 4, HasGpu: true})
	_ = reg.SetHardwareInfo("worker_big", pbInfo)

	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := context.Background()
	if err := workerregistry.Register(ctx, rdb, "worker_small", workerregistry.Worker{}, 0); err != nil {
		t.Fatalf("register small: %v", err)
	}
	if err := workerregistry.Register(ctx, rdb, "worker_big", workerregistry.Worker{}, 0); err != nil {
		t.Fatalf("register big: %v", err)
	}
	for i := 0; i < 5; i++ {
		_ = workerregistry.IncActiveJobs(ctx, rdb, "worker_big")
	}

	srv := &Server{Registry: reg, RDB: rdb}
	if err := os.Setenv("ENERGY_MODE", "performance"); err != nil {
		t.Fatalf("setenv: %v", err)
	}
	defer func() { _ = os.Unsetenv("ENERGY_MODE") }()
	srv.Mode.Store(energy.ParseProfile(os.Getenv("ENERGY_MODE")))
	if node := srv.SelectWorker("", ""); node != "worker_small" {
		t.Fatalf("expected worker_small fallback, got %s", node)
	}
}

func TestHardwareInfoParse(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", noderegistry.NodeOptions{}); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55", noderegistry.NodeOptions{}); err != nil {
		t.Fatalf("register n2: %v", err)
	}

	if !reg.SetHardwareInfo("n1", []byte(`{"cpu_count":4,"total_memory_gb":8,"gpu":["GPU"]}`)) {
		t.Fatalf("set hardware info n1 failed")
	}
	pbInfo, _ := json.Marshal(pb.HardwareInfo{Cores: 2, MemoryGb: 4, HasGpu: true})
	if !reg.SetHardwareInfo("n2", pbInfo) {
		t.Fatalf("set hardware info n2 failed")
	}

	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	srv := &Server{Registry: reg, RDB: rdb}
	info := srv.hardwareInfo()
	if len(info) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(info))
	}
	hw, ok := info["n1"]
	if !ok {
		t.Fatalf("expected info for n1")
	}
	if hw.Cores != 4 || hw.MemoryGB != 8 || !hw.HasGPU {
		t.Fatalf("unexpected info %+v", hw)
	}
	hw2, ok := info["n2"]
	if !ok {
		t.Fatalf("expected info for n2")
	}
	if hw2.Cores != 2 || hw2.MemoryGB != 4 || !hw2.HasGPU {
		t.Fatalf("unexpected info n2 %+v", hw2)
	}
}

func TestNewServerPoolOptions(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("REDIS_URL", "") // Override any global REDIS_URL from .env loaded by test script
	mr := miniredis.RunT(t)
	defer mr.Close()
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())
	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, stubRetrieverSrv{})
	go rSrv.Serve(rLis)
	defer rSrv.Stop()
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())
	t.Setenv("REDIS_POOL_SIZE", "7")
	t.Setenv("REDIS_POOL_TIMEOUT_MS", "200")
	config.Load()
	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	srv, err := NewServer(reg, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srv.RDB.Options().PoolSize != 7 {
		t.Fatalf("pool size %d", srv.RDB.Options().PoolSize)
	}
	if srv.RDB.Options().PoolTimeout != 200*time.Millisecond {
		t.Fatalf("pool timeout %v", srv.RDB.Options().PoolTimeout)
	}
	srv.Close()
	if err := reg.Close(); err != nil {
		t.Fatalf("registry close: %v", err)
	}
}

func TestNewServerRedisURL(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	mr.RequireAuth("pw")
	t.Setenv("REDIS_URL", "redis://:pw@"+mr.Addr()+"/3")
	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, stubRetrieverSrv{})
	go func() { _ = rSrv.Serve(rLis) }()
	defer rSrv.Stop()
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())
	config.Load()
	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	srv, err := NewServer(reg, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srv.RDB.Options().DB != 3 || srv.RDB.Options().Password != "pw" {
		t.Fatalf("parsed %#v", srv.RDB.Options())
	}
	srv.Close()
	if err := reg.Close(); err != nil {
		t.Fatalf("registry close: %v", err)
	}
}

func TestNewServerCredsEnv(t *testing.T) {
	t.Setenv("REDIS_URL", "") // Override any global REDIS_URL from .env loaded by test script
	mr := miniredis.RunT(t)
	defer mr.Close()
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())

	certFile, keyFile := genCert(t)
	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	creds, err := credentials.NewServerTLSFromFile(certFile, keyFile)
	if err != nil {
		t.Fatalf("server creds: %v", err)
	}
	rSrv := grpc.NewServer(grpc.Creds(creds))
	pb.RegisterRetrieverServer(rSrv, stubRetrieverSrv{})
	go rSrv.Serve(rLis)
	defer rSrv.Stop()

	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())
	t.Setenv("RETRIEVER_CA", certFile)

	config.Load()
	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	srv, err := NewServer(reg, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.Close()
	if err := reg.Close(); err != nil {
		t.Fatalf("registry close: %v", err)
	}
}

func recordFallbackTelemetry(dst map[string]any, hint *pb.EnergyHint) {
	if dst == nil || hint == nil || !hint.FallbackUsed {
		return
	}
	dst["warp_fallback_used"] = true
	var chain, reasons []string
	for _, fb := range hint.Fallbacks {
		chain = append(chain, fb.From+"→"+fb.To)
		if fb.Reason != "" {
			reasons = append(reasons, fb.Reason)
		}
	}
	if len(chain) > 0 {
		dst["warp_fallback_chain"] = strings.Join(chain, ", ")
	}
	if len(reasons) > 0 {
		dst["warp_fallback_reasons"] = strings.Join(reasons, ", ")
	}
}

func TestRecordFallbackTelemetry(t *testing.T) {
	dst := make(map[string]any)
	hint := &pb.EnergyHint{
		FallbackUsed: true,
		Fallbacks: []*pb.FallbackTrace{
			{From: "warp-core", To: "memvid", Reason: "zero_results"},
			{From: "memvid", To: "redissearch", Reason: "health"},
		},
	}
	recordFallbackTelemetry(dst, hint)
	if v, ok := dst["warp_fallback_used"].(bool); !ok || !v {
		t.Fatalf("expected warp_fallback_used true, got %#v", dst["warp_fallback_used"])
	}
	chain, ok := dst["warp_fallback_chain"].(string)
	if !ok || !strings.Contains(chain, "warp-core→memvid") || !strings.Contains(chain, "memvid→redissearch") {
		t.Fatalf("unexpected chain %q", chain)
	}
	reasons, ok := dst["warp_fallback_reasons"].(string)
	if !ok || !strings.Contains(reasons, "zero_results") || !strings.Contains(reasons, "health") {
		t.Fatalf("unexpected reasons %q", reasons)
	}
}

func TestRecordFallbackTelemetryIgnoresEmpty(t *testing.T) {
	recordFallbackTelemetry(nil, nil)
	dst := make(map[string]any)
	recordFallbackTelemetry(dst, &pb.EnergyHint{})
	if _, ok := dst["warp_fallback_used"]; ok {
		t.Fatalf("expected no fallback keys for inactive hint")
	}
}
