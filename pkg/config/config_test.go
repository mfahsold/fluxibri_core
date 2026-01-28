// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func TestRedisAddrDefault(t *testing.T) {
	envLoaded = false
	viper.Reset()
	// Ensure no Redis URL or port overrides interfere with the test
	t.Setenv("REDIS_URL", "")
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_PORT", "")
	Load()
	got := RedisAddr()
	if got != "localhost:6379" {
		t.Fatalf("addr %s", got)
	}
}

func TestGRPCKeepaliveDefaultsWithoutLoad(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("GRPC_KEEPALIVE_TIME_SEC", "")
	t.Setenv("GRPC_KEEPALIVE_TIMEOUT_SEC", "")
	if got := GRPCKeepaliveTime(); got != 300*time.Second {
		t.Fatalf("keepalive time %v", got)
	}
	if got := GRPCKeepaliveTimeout(); got != 20*time.Second {
		t.Fatalf("keepalive timeout %v", got)
	}
}

func TestGRPCKeepaliveEnvOverride(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("GRPC_KEEPALIVE_TIME_SEC", "42")
	t.Setenv("GRPC_KEEPALIVE_TIMEOUT_SEC", "7")
	Load()
	if got := GRPCKeepaliveTime(); got != 42*time.Second {
		t.Fatalf("keepalive time override %v", got)
	}
	if got := GRPCKeepaliveTimeout(); got != 7*time.Second {
		t.Fatalf("keepalive timeout override %v", got)
	}
}

func TestRedisAddrFromURL(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_URL", "redis://:pw@127.0.0.1:6380/2")
	Load()
	if RedisAddr() != "127.0.0.1:6380" {
		t.Fatalf("addr %s", RedisAddr())
	}
}

func TestApplyCGOEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	t.Setenv("CGO_CFLAGS", "")
	viper.Set("CGO_CFLAGS", "-I/foo")
	ApplyCGOEnv()
	if os.Getenv("CGO_CFLAGS") != "-I/foo" {
		t.Fatalf("flag not applied")
	}
}

func TestRetrieverAddrDefault(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if got := RetrieverAddr(); got != "localhost:9001" {
		t.Fatalf("retriever addr %s", got)
	}
}

func TestLoadConfigFile(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_URL", "")
	t.Setenv("REDIS_PORT", "")
	dir := t.TempDir()
	cfg := []byte("REDIS_PORT = 6380\n")
	os.WriteFile(filepath.Join(dir, "config.toml"), cfg, 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	Load()
	if p := viper.GetInt("REDIS_PORT"); p != 6380 {
		t.Fatalf("got %d", p)
	}
}

func TestModelCacheDirDefault(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("MODEL_CACHE", "")
	t.Setenv("HOME", "/home/test")
	Load()
	got := ModelCacheDir()
	want := filepath.Join("/home/test", "fluxibri-models")
	if got != want {
		t.Fatalf("cache dir %s want %s", got, want)
	}
}

func TestModelCacheDirEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("MODEL_CACHE", "/tmp/cache")
	Load()
	if ModelCacheDir() != "/tmp/cache" {
		t.Fatal("MODEL_CACHE not used")
	}
}

func TestCTXStoreDefault(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("CTX_STORE", "")
	Load()
	if CTXStore() != "warp" {
		t.Fatalf("got %s", CTXStore())
	}
}

func TestHardwareFileDefault(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("HARDWARE_FILE", "")
	Load()
	if HardwareFile() != "infra/hardware.yaml" {
		t.Fatalf("got %s", HardwareFile())
	}
}

func TestNodeRegistryBackendDefault(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if NodeRegistryBackend() != "file" {
		t.Fatalf("expected default backend 'file', got %s", NodeRegistryBackend())
	}
}

func TestNodeRegistryBackendEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("NODE_REGISTRY_BACKEND", "redis")
	Load()
	if NodeRegistryBackend() != "redis" {
		t.Fatalf("expected backend redis, got %s", NodeRegistryBackend())
	}
}

func TestLatentConfidenceAcceptDefaultAndOverride(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if got := LatentConfidenceAccept(); math.Abs(got-0.78) > 1e-6 {
		t.Fatalf("expected default 0.78, got %.4f", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_CONFIDENCE_ACCEPT", "0.66")
	Load()
	if got := LatentConfidenceAccept(); math.Abs(got-0.66) > 1e-6 {
		t.Fatalf("expected override 0.66, got %.4f", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_CONFIDENCE_ACCEPT", "-1")
	Load()
	if got := LatentConfidenceAccept(); math.Abs(got-0.78) > 1e-6 {
		t.Fatalf("expected clamp to default 0.78 on negative input, got %.4f", got)
	}
}

func TestLatentReasoningThresholdClamp(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if got := LatentReasoningThreshold(); math.Abs(got-0.3) > 1e-6 {
		t.Fatalf("expected default 0.3, got %.4f", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_REASONING_THRESHOLD", "0.9")
	Load()
	if got := LatentReasoningThreshold(); math.Abs(got-0.9) > 1e-6 {
		t.Fatalf("expected override 0.9, got %.4f", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_REASONING_THRESHOLD", "2.0")
	Load()
	if got := LatentReasoningThreshold(); got != 1.0 {
		t.Fatalf("expected clamp to 1.0, got %.4f", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_REASONING_THRESHOLD", "-0.2")
	Load()
	if got := LatentReasoningThreshold(); math.Abs(got-0.3) > 1e-6 {
		t.Fatalf("expected clamp to default 0.3 on negative input, got %.4f", got)
	}
}

func TestLatentReasoningMinDocsClamp(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if got := LatentReasoningMinDocs(); got != 0 {
		t.Fatalf("expected default 0, got %d", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_REASONING_MIN_DOCS", "5")
	Load()
	if got := LatentReasoningMinDocs(); got != 5 {
		t.Fatalf("expected override 5, got %d", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_REASONING_MIN_DOCS", "-3")
	Load()
	if got := LatentReasoningMinDocs(); got != 0 {
		t.Fatalf("expected clamp to 0 for negative input, got %d", got)
	}
}

func TestLatentReasoningMode(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if got := LatentReasoningMode(); got != "auto" {
		t.Fatalf("expected default mode auto, got %s", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_REASONING_MODE", "Steer")
	Load()
	if got := LatentReasoningMode(); got != "steer" {
		t.Fatalf("expected lowercase mode steer, got %s", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LATENT_REASONING_MODE", "")
	Load()
	if got := LatentReasoningMode(); got != "auto" {
		t.Fatalf("expected empty env to fall back to auto, got %s", got)
	}
}

func TestLLMDEmbeddingBatchSizeClamp(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if got := LLMDEmbeddingBatchSize(); got != 16 {
		t.Fatalf("expected default batch size 16, got %d", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LLMD_EMBEDDING_BATCH_SIZE", "-4")
	Load()
	if got := LLMDEmbeddingBatchSize(); got != 1 {
		t.Fatalf("expected clamp to 1 for negative batch size, got %d", got)
	}
}

func TestLLMDEmbeddingBatchTimeout(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if got := LLMDEmbeddingBatchTimeout(); got != 50*time.Millisecond {
		t.Fatalf("expected default timeout 50ms, got %v", got)
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("LLMD_EMBEDDING_BATCH_TIMEOUT_MS", "200")
	Load()
	if got := LLMDEmbeddingBatchTimeout(); got != 200*time.Millisecond {
		t.Fatalf("expected override to 200ms, got %v", got)
	}
}

func TestNodeRegistryTTLDefaultAndOverride(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if NodeRegistryTTL() != 45*time.Second {
		t.Fatalf("default ttl %v", NodeRegistryTTL())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("NODE_REGISTRY_TTL_SEC", "120")
	Load()
	if NodeRegistryTTL() != 120*time.Second {
		t.Fatalf("ttl override %v", NodeRegistryTTL())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("NODE_REGISTRY_TTL", "30s")
	Load()
	if NodeRegistryTTL() != 30*time.Second {
		t.Fatalf("duration ttl %v", NodeRegistryTTL())
	}
}

func TestJobTimeoutEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("JOB_TIMEOUT_SEC", "42")
	Load()
	if JobTimeout() != 42*time.Second {
		t.Fatalf("job timeout %v", JobTimeout())
	}
}

func TestJobTimeoutDefaultOnInvalid(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("JOB_TIMEOUT_SEC", "abc")
	Load()
	if JobTimeout() != 180*time.Second {
		t.Fatalf("default timeout %v", JobTimeout())
	}
}

func TestWebResearchProviderPriorityDefault(t *testing.T) {
	envLoaded = false
	viper.Reset()
	// Ensure no web research provider priority overrides interfere with the test
	t.Setenv("WEB_RESEARCH_PROVIDER_PRIORITY", "")
	Load()
	got := WebResearchProviderPriority()
	if len(got) != 2 || got[0] != "brave" || got[1] != "searxng" {
		t.Fatalf("unexpected priority %+v", got)
	}
}

func TestWebResearchProviderPriorityOverride(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("WEB_RESEARCH_PROVIDER_PRIORITY", " searxng , brave , brave , Custom ")
	Load()
	got := WebResearchProviderPriority()
	if len(got) != 3 {
		t.Fatalf("unexpected length %d", len(got))
	}
	want := []string{"searxng", "brave", "custom"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("priority mismatch %v vs %v", got, want)
		}
	}
}

func TestRetrieverTimeoutEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("RETRIEVER_TIMEOUT_SEC", "7")
	Load()
	if RetrieverTimeout() != 7*time.Second {
		t.Fatalf("retriever timeout %v", RetrieverTimeout())
	}
}

func TestClientTimeoutEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("CLIENT_TIMEOUT_SEC", "15")
	Load()
	if ClientTimeout() != 15*time.Second {
		t.Fatalf("client timeout %v", ClientTimeout())
	}
}

func TestRedisPoolSizeEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_POOL_SIZE", "5")
	Load()
	if RedisPoolSize() != 5 {
		t.Fatalf("pool size %d", RedisPoolSize())
	}
}

func TestRedisPoolTimeoutEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_POOL_TIMEOUT_MS", "150")
	Load()
	if RedisPoolTimeout() != 150*time.Millisecond {
		t.Fatalf("pool timeout %v", RedisPoolTimeout())
	}
}

func TestRedisOptionsFromURL(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_URL", "redis://user:pw@localhost:6380/2")
	Load()
	opts, err := RedisOptions()
	if err != nil {
		t.Fatalf("RedisOptions: %v", err)
	}
	if opts.Addr != "localhost:6380" || opts.Password != "pw" || opts.DB != 2 {
		t.Fatalf("unexpected options %+v", opts)
	}
}

func TestRedisOptionsHostPort(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_URL", "")
	t.Setenv("REDIS_HOST", "10.0.0.5")
	t.Setenv("REDIS_PORT", "6390")
	t.Setenv("REDIS_PASSWORD", "secret")
	Load()
	opts, err := RedisOptions()
	if err != nil {
		t.Fatalf("RedisOptions: %v", err)
	}
	if opts.Addr != "10.0.0.5:6390" || opts.Password != "secret" {
		t.Fatalf("unexpected host options %+v", opts)
	}
}

func TestRedisOptionsURLFallbackPassword(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_URL", "redis://localhost:6380/2")
	t.Setenv("REDIS_PASSWORD", "secret")
	Load()
	opts, err := RedisOptions()
	if err != nil {
		t.Fatalf("RedisOptions: %v", err)
	}
	if opts.Password != "secret" {
		t.Fatalf("expected password fallback, got %q", opts.Password)
	}
}

func TestRedisPubSubTimeoutEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_PUBSUB_TIMEOUT", "2.5")
	Load()
	if RedisPubSubTimeout() != 2500*time.Millisecond {
		t.Fatalf("pubsub timeout %v", RedisPubSubTimeout())
	}
}

func TestRedisStreamBlock(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if RedisStreamBlock() != 5*time.Second {
		t.Fatalf("expected default 5s block, got %v", RedisStreamBlock())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_STREAM_BLOCK_MS", "1200")
	Load()
	if RedisStreamBlock() != 1200*time.Millisecond {
		t.Fatalf("expected 1.2s block, got %v", RedisStreamBlock())
	}
}

func TestRedisStreamBackoff(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if RedisStreamBackoff() != 2*time.Second {
		t.Fatalf("expected default 2s backoff, got %v", RedisStreamBackoff())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("REDIS_STREAM_BACKOFF_MS", "750")
	Load()
	if RedisStreamBackoff() != 750*time.Millisecond {
		t.Fatalf("expected 750ms backoff, got %v", RedisStreamBackoff())
	}
}

func TestStreamFlushInterval(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if StreamFlushInterval() != 120*time.Millisecond {
		t.Fatalf("expected default 120ms interval, got %v", StreamFlushInterval())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_FLUSH_INTERVAL_MS", "45")
	Load()
	if StreamFlushInterval() != 45*time.Millisecond {
		t.Fatalf("expected 45ms interval, got %v", StreamFlushInterval())
	}
}

func TestStreamFlushChars(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if StreamFlushChars() != 64 {
		t.Fatalf("expected default 64 chars, got %d", StreamFlushChars())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_FLUSH_CHARS", "8")
	Load()
	if StreamFlushChars() != 16 {
		t.Fatalf("expected minimum clamp to 16, got %d", StreamFlushChars())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_FLUSH_CHARS", "128")
	Load()
	if StreamFlushChars() != 128 {
		t.Fatalf("expected 128 chars, got %d", StreamFlushChars())
	}
}

func TestStreamProgressInterval(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if StreamProgressInterval() != 3*time.Second {
		t.Fatalf("expected default 3s interval, got %v", StreamProgressInterval())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_PROGRESS_INTERVAL_MS", "1500")
	Load()
	if StreamProgressInterval() != 1500*time.Millisecond {
		t.Fatalf("expected 1.5s interval, got %v", StreamProgressInterval())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_PROGRESS_INTERVAL_MS", "10")
	Load()
	if StreamProgressInterval() != 250*time.Millisecond {
		t.Fatalf("expected floor at 250ms, got %v", StreamProgressInterval())
	}
}

func TestStreamProgressTokens(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if StreamProgressTokens() != 80 {
		t.Fatalf("expected default 80 tokens, got %d", StreamProgressTokens())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_PROGRESS_TOKENS", "200")
	Load()
	if StreamProgressTokens() != 200 {
		t.Fatalf("expected 200 tokens, got %d", StreamProgressTokens())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_PROGRESS_TOKENS", "-5")
	Load()
	if StreamProgressTokens() != 80 {
		t.Fatalf("expected default when <=0, got %d", StreamProgressTokens())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("STREAM_PROGRESS_TOKENS", "8")
	Load()
	if StreamProgressTokens() != 16 {
		t.Fatalf("expected floor at 16, got %d", StreamProgressTokens())
	}
}

func TestWorkerMaxRetries(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if WorkerMaxRetries() != 2 {
		t.Fatalf("expected default retries 2, got %d", WorkerMaxRetries())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("WORKER_MAX_RETRIES", "0")
	Load()
	if WorkerMaxRetries() != 0 {
		t.Fatalf("expected retries 0 when env set, got %d", WorkerMaxRetries())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("WORKER_MAX_RETRIES", "-5")
	Load()
	if WorkerMaxRetries() != 0 {
		t.Fatalf("negative retries should clamp to 0, got %d", WorkerMaxRetries())
	}
}

func TestJobDeadLetterStream(t *testing.T) {
	envLoaded = false
	viper.Reset()
	Load()
	if JobDeadLetterStream() != "jobs.dead" {
		t.Fatalf("expected default jobs.dead, got %s", JobDeadLetterStream())
	}

	envLoaded = false
	viper.Reset()
	t.Setenv("JOB_DEAD_STREAM", "jobs.fail")
	Load()
	if JobDeadLetterStream() != "jobs.fail" {
		t.Fatalf("expected jobs.fail, got %s", JobDeadLetterStream())
	}
}

func TestGRPCCertFileEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("GRPC_CERT_FILE", "/tmp/orch.crt")
	Load()
	if GRPCCertFile() != "/tmp/orch.crt" {
		t.Fatalf("got %s", GRPCCertFile())
	}
}

func TestGRPCKeyFileEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("GRPC_KEY_FILE", "/tmp/orch.key")
	Load()
	if GRPCKeyFile() != "/tmp/orch.key" {
		t.Fatalf("got %s", GRPCKeyFile())
	}
}

func TestGRPCCAFileEnv(t *testing.T) {
	envLoaded = false
	viper.Reset()
	t.Setenv("GRPC_CA_FILE", "/tmp/ca.crt")
	Load()
	if GRPCCAFile() != "/tmp/ca.crt" {
		t.Fatalf("got %s", GRPCCAFile())
	}
}

func TestMDNSDefaults(t *testing.T) {
	t.Parallel()
	envLoaded = false
	viper.Reset()
	t.Cleanup(viper.Reset)
	if !MDNSEnabled() {
		t.Fatalf("expected mDNS enabled by default")
	}
	if got := MDNSServiceName(); got != "_fluxibri-orchestrator._tcp" {
		t.Fatalf("unexpected default service %s", got)
	}
	if got := MDNSDomain(); got != "local." {
		t.Fatalf("unexpected default domain %s", got)
	}
	if got := MDNSDiscoverTimeout(); got != 5*time.Second {
		t.Fatalf("unexpected default timeout %s", got)
	}
	if got := MDNSHostName(); got != "" {
		t.Fatalf("expected empty default host, got %q", got)
	}
}

func TestMDNSOverrides(t *testing.T) {
	t.Parallel()
	envLoaded = false
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("MDNS_ENABLED", false)
	viper.Set("MDNS_SERVICE", "_fluxibri._udp")
	viper.Set("MDNS_DOMAIN", "example.local")
	viper.Set("MDNS_DISCOVER_TIMEOUT_MS", 1500)
	viper.Set("MDNS_HOSTNAME", "orch")
	if MDNSEnabled() {
		t.Fatalf("expected override to disable mDNS")
	}
	if got := MDNSServiceName(); got != "_fluxibri._udp" {
		t.Fatalf("service override failed, got %s", got)
	}
	if got := MDNSDomain(); got != "example.local." {
		t.Fatalf("domain override failed, got %s", got)
	}
	if got := MDNSDiscoverTimeout(); got != 1500*time.Millisecond {
		t.Fatalf("timeout override failed, got %s", got)
	}
	if got := MDNSHostName(); got != "orch" {
		t.Fatalf("host override failed, got %q", got)
	}
}
