// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides centralized configuration management for Fluxibri Core.
//
// This package handles loading, validation, and access to all application configuration
// from multiple sources including environment variables, .env files, and config files.
// It provides type-safe configuration structures and validation to ensure proper
// application startup and runtime behavior.
//
// # Configuration Sources
//
// Configuration is loaded in the following order of precedence:
//  1. Environment variables (highest priority)
//  2. .env files (if present)
//  3. config.toml file (if present)
//  4. Default values (lowest priority)
//
// # Key Components
//
//   - Load(): Main configuration loader with environment variable support
//   - LoadStructured(): Type-safe configuration loading with validation
//   - FluxibriConfig: Complete application configuration structure
//   - Validation functions: Configuration validation and error reporting
//   - Helper functions: Type-safe accessors for common configuration values
//
// # Usage
//
// Basic usage for loading configuration:
//
//	config.Load()
//	addr := config.RedisAddr()
//	timeout := config.JobTimeout()
//
// Structured configuration with validation:
//
//	cfg, err := config.LoadStructured()
//	if err != nil {
//	    log.Fatal(err)
//	}
//	redisConfig := cfg.Redis
//
// # Environment Variables
//
// The package supports extensive environment variable configuration.
// See individual function documentation for supported variables.
//
// # Validation
//
// Configuration validation ensures all required fields are present and
// have valid values. Validation errors provide helpful messages and
// suggestions for fixing configuration issues.
package config

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	mapstructure "github.com/go-viper/mapstructure/v2"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

// LoadStructured loads configuration into structured types with validation.
//
// This function loads all configuration sources (environment variables, .env files,
// config.toml) and unmarshals them into a strongly-typed FluxibriConfig structure.
// It performs comprehensive validation to ensure all required fields are present
// and have valid values.
//
// Returns:
//   - *FluxibriConfig: Complete validated configuration structure
//   - error: Validation errors with detailed messages and suggestions
//
// Example:
//
//	cfg, err := config.LoadStructured()
//	if err != nil {
//	    log.Fatal("Configuration error:", err)
//	}
//	fmt.Printf("Redis host: %s\n", cfg.Redis.Host)
func LoadStructured() (*FluxibriConfig, error) {
	Load()
	ensureStructuredDefaults()

	var config FluxibriConfig
	if err := viper.Unmarshal(&config, viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	))); err != nil {
		return nil, fmt.Errorf("failed to unmarshal configuration: %w", err)
	}

	// Validate the loaded configuration
	if result := ValidateConfiguration(&config); !result.Valid {
		return nil, fmt.Errorf("configuration validation failed:\n%s", PrintValidationResult(result))
	}

	return &config, nil
}

// LoadStructuredFromFile loads configuration from a specific file path
func LoadStructuredFromFile(configPath string) (*FluxibriConfig, error) {
	// Reset viper state
	viper.Reset()

	// Set up viper with the specific config file
	viper.SetConfigFile(configPath)

	// Load defaults first
	Load()
	ensureStructuredDefaults()

	// Read the specific config file
	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", configPath, err)
	}

	// Unmarshal into structured config
	var config FluxibriConfig
	if err := viper.Unmarshal(&config, viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	))); err != nil {
		return nil, fmt.Errorf("failed to unmarshal configuration: %w", err)
	}

	// Validate the loaded configuration
	if result := ValidateConfiguration(&config); !result.Valid {
		return nil, fmt.Errorf("configuration validation failed:\n%s", PrintValidationResult(result))
	}

	return &config, nil
}

func ensureStructuredDefaults() {
	example := GenerateExampleConfig()
	if example == nil {
		return
	}

	defaults := structToMap(reflect.ValueOf(example))
	applyDefaultValues("", defaults)
}

func applyDefaultValues(prefix string, value any) {
	switch v := value.(type) {
	case map[string]any:
		for key, sub := range v {
			next := key
			if prefix != "" {
				next = prefix + "." + key
			}
			applyDefaultValues(next, sub)
		}
	case []any:
		if prefix != "" {
			viper.SetDefault(prefix, v)
		}
	case nil:
		// nothing to set
	default:
		if prefix != "" {
			viper.SetDefault(prefix, v)
		}
	}
}

func structToMap(val reflect.Value) map[string]any {
	if !val.IsValid() {
		return nil
	}
	if val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return nil
		}
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return nil
	}

	result := make(map[string]any)
	typ := val.Type()
	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		key := field.Tag.Get("mapstructure")
		if key == "" || key == "-" {
			continue
		}
		result[key] = valueToInterface(val.Field(i))
	}
	return result
}

func valueToInterface(val reflect.Value) any {
	if !val.IsValid() {
		return nil
	}
	if val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return nil
		}
		return valueToInterface(val.Elem())
	}
	switch val.Kind() {
	case reflect.Struct:
		return structToMap(val)
	case reflect.Slice, reflect.Array:
		length := val.Len()
		out := make([]any, length)
		for i := 0; i < length; i++ {
			out[i] = valueToInterface(val.Index(i))
		}
		return out
	case reflect.Map:
		iter := val.MapRange()
		out := make(map[string]any, val.Len())
		for iter.Next() {
			key := fmt.Sprintf("%v", iter.Key().Interface())
			out[key] = valueToInterface(iter.Value())
		}
		return out
	default:
		return val.Interface()
	}
}

// GenerateExampleConfig generates an example configuration with all fields documented
func GenerateExampleConfig() *FluxibriConfig {
	return &FluxibriConfig{
		Core: CoreConfig{
			Environment:  "development",
			LogLevel:     "info",
			Debug:        false,
			DocRoot:      "docs",
			ContextStore: "warp",
		},
		Redis: RedisConfig{
			Host:          "localhost",
			Port:          6379,
			Password:      "",
			Database:      0,
			PoolSize:      100,
			PoolTimeout:   30 * time.Second,
			URL:           "",
			ContainerName: "redis-stack",
		},
		Workers: WorkerConfig{
			Threads: 4,
			Micro: WorkerTierConfig{
				Enabled:    true,
				Backend:    "llama.cpp",
				MaxRetries: 2,
				IdleExit:   5 * time.Minute,
			},
			Small: WorkerTierConfig{
				Enabled:    true,
				Backend:    "llama.cpp",
				MaxRetries: 2,
				IdleExit:   5 * time.Minute,
			},
			Big: WorkerTierConfig{
				Enabled:    true,
				Backend:    "llama.cpp",
				MaxRetries: 2,
				IdleExit:   5 * time.Minute,
			},
			Voice: WorkerTierConfig{
				Enabled:    false,
				Backend:    "llama.cpp",
				MaxRetries: 2,
				IdleExit:   5 * time.Minute,
			},
			JobQueues: JobQueueConfig{
				Micro:      "jobs.micro",
				Small:      "jobs.small",
				Big:        "jobs.big",
				Voice:      "jobs.voice",
				DeadLetter: "jobs.dead",
			},
			Timeouts: TimeoutConfig{
				Default: 180 * time.Second,
				Micro:   10 * time.Second,
				Small:   30 * time.Second,
				Big:     180 * time.Second,
			},
		},
		Models: ModelConfig{
			Cache: ModelCacheConfig{
				Directory: "${HOME}/fluxibri-models",
				Server:    "",
				Registry:  "",
			},
			Paths: ModelPathConfig{
				Micro:         "${MODEL_CACHE}/micro",
				Small:         "${MODEL_CACHE}/small",
				Big:           "${MODEL_CACHE}/big",
				LLAMA31:       "${MODEL_CACHE}/llama31",
				QWEN25:        "${MODEL_CACHE}/qwen25",
				QWEN25Coder:   "${MODEL_CACHE}/qwen25-coder",
				DeepSeekCoder: "${MODEL_CACHE}/deepseek-coder",
				GEMMA2:        "${MODEL_CACHE}/gemma2",
				ONNX:          "${MODEL_CACHE}/onnx",
				Latent:        "${MODEL_CACHE}/latent",
				Decode:        "${MODEL_CACHE}/decode",
			},
			Repositories: ModelRepositoryConfig{
				Micro:         "https://huggingface.co/microsoft/DialoGPT-medium",
				Small:         "https://huggingface.co/microsoft/DialoGPT-small",
				Big:           "https://huggingface.co/microsoft/DialoGPT-medium",
				LLAMA31:       "https://huggingface.co/meta-llama/Llama-3.1-8B",
				QWEN25:        "https://huggingface.co/Qwen/Qwen2.5-7B",
				QWEN25Coder:   "https://huggingface.co/Qwen/Qwen2.5-Coder-7B",
				DeepSeekCoder: "https://huggingface.co/deepseek-ai/deepseek-coder-6.7b-base",
				GEMMA2:        "https://huggingface.co/google/gemma-2-9b",
				ONNX:          "",
				Latent:        "",
				HuggingFace: HuggingFaceConfig{
					Token: "${HF_TOKEN}",
				},
			},
			LLM: LLMConfig{
				DefaultMaxTokens: 512,
				ServerEndpoint:   "http://localhost:8081",
				VLLMEndpoint:     "http://localhost:8000",
				Backend:          "llama.cpp",
				StopSequences:    []string{"<end_of_turn>"},
			},
			ONNX: ONNXConfig{
				ModelPath:     "${MODEL_CACHE}/onnx/model.onnx",
				ExportEnabled: false,
			},
			Latent: LatentConfig{
				Enabled:            false,
				ReasoningEnable:    "1",
				Address:            "localhost:9105",
				Endpoint:           "http://localhost:5001/reason",
				ConfidenceAccept:   0.78,
				ReasoningThreshold: 0.3,
				MinDocs:            0,
				Modes:              []string{"steer", "ccot", "coconut"},
			},
		},
		WebResearch: WebResearchConfig{
			Enabled:            false,
			ProviderPriority:   []string{"brave", "searxng"},
			CacheTTL:           5 * time.Minute,
			MaxParallelFetches: 3,
			MaxSnippets:        6,
			UserAgent:          "FluxibriWebResearch/1.0 (+https://fluxibri.ai)",
			Brave: BraveConfig{
				APIKey:    "${BRAVE_API_KEY}",
				Endpoint:  "https://api.search.brave.com",
				Freshness: "",
				Language:  "",
				Country:   "",
			},
			SearxNG: SearxNGConfig{
				Endpoint:  "http://localhost:4000",
				APIKey:    "",
				Fallbacks: []string{},
				Discover:  false,
			},
			Local: LocalSearchConfig{
				Enabled: false,
				Port:    8077,
			},
		},
		Backends: []BackendConfig{
			{
				Name:                   "llama-cpp-micro",
				Type:                   "llama.cpp",
				Endpoint:               "http://localhost:8081",
				JobQueue:               "jobs.micro",
				Hardware:               "cpu",
				EnergyProfile:          "low",
				SupportedArchitectures: []string{"cpu", "gpu"},
				Models:                 []string{"micro", "small"},
			},
		},
		Features: FeatureConfig{
			BackendSelector: FeatureFlag{
				Enabled:     false,
				Description: "Enable intelligent backend selection based on query complexity",
				Owner:       "orchestrator-team",
			},
			LatentReasoning: FeatureFlag{
				Enabled:     false,
				Description: "Enable latent reasoning for complex queries",
				Owner:       "latent-team",
			},
			WebResearch: FeatureFlag{
				Enabled:     false,
				Description: "Enable web research capabilities",
				Owner:       "research-team",
			},
			VoiceWebRTC: FeatureFlag{
				Enabled:     false,
				Description: "Enable WebRTC voice communication",
				Owner:       "voice-team",
			},
			EnergyManagement: FeatureFlag{
				Enabled:     false,
				Description: "Enable energy-aware task scheduling",
				Owner:       "infrastructure-team",
			},
		},
		Build: BuildConfig{
			MakeJobs:                0, // Auto-detect
			CMakeBuildParallelLevel: 0, // Use MakeJobs
		},
	}
}

// Load reads .env if present and prepares Viper.
func Load() {
	// defaults come first so later sources can override them
	viper.SetDefault("REDIS_HOST", "localhost")
	viper.SetDefault("REDIS_PORT", 6379)
	viper.SetDefault("REDIS_POOL_SIZE", 100)
	viper.SetDefault("REDIS_POOL_TIMEOUT_MS", 30000)
	viper.SetDefault("REDIS_CONTAINER_NAME", "redis-stack")
	viper.SetDefault("GRPC_KEEPALIVE_TIME_SEC", 300)
	viper.SetDefault("GRPC_KEEPALIVE_TIMEOUT_SEC", 20)

	// =========================================================================
	// Service Host & Port Configuration (Phase 1 - Configuration Refactoring)
	// =========================================================================
	// All service endpoints are now fully configurable for multi-environment
	// deployment. See docs/analysis/CONFIGURATION_REFACTORING_FINDINGS.md

	// Orchestrator Service
	viper.SetDefault("ORCHESTRATOR_HOST", "localhost")
	viper.SetDefault("ORCHESTRATOR_GRPC_PORT", 9000)

	// Retriever Service
	viper.SetDefault("RETRIEVER_HOST", "localhost")
	viper.SetDefault("RETRIEVER_PORT", 9001)

	// API Server
	viper.SetDefault("API_SERVER_HOST", "localhost")
	viper.SetDefault("API_SERVER_PORT", 8100)

	// Embed Server (dual protocol: HTTP + gRPC)
	viper.SetDefault("EMBED_HTTP_HOST", "localhost")
	viper.SetDefault("EMBED_HTTP_PORT", 8123)
	viper.SetDefault("EMBED_GRPC_HOST", "localhost")
	viper.SetDefault("EMBED_GRPC_PORT", 8125)
	viper.SetDefault("EMBED_GRPC_ADDR", "") // gRPC embedding service address (empty = use HTTP fallback)
	viper.SetDefault("EMBED_INSECURE", "0") // Use insecure gRPC connection (1 = skip TLS)

	// Build Coordinator
	viper.SetDefault("BUILD_COORDINATOR_HOST", "localhost")
	viper.SetDefault("BUILD_COORDINATOR_PORT", 8088)

	// MCP Gateway
	viper.SetDefault("MCP_GATEWAY_HOST", "localhost")
	viper.SetDefault("MCP_GATEWAY_PORT", 8200)

	// Registry
	viper.SetDefault("REGISTRY_HOST", "localhost")
	viper.SetDefault("REGISTRY_PORT", 5000)

	// Docker Configuration
	viper.SetDefault("DOCKER_SOCKET", "/var/run/docker.sock")
	viper.SetDefault("DOCKER_TCP_PORT", 2375)
	viper.SetDefault("DOCKER_TLS_PORT", 2376)
	viper.SetDefault("DOCS_ROOT", "docs")
	viper.SetDefault("CTX_STORE", "warp")
	viper.SetDefault("FFMPEG_PATH", "ffmpeg")
	viper.SetDefault("GO_BINARY", "go")
	viper.SetDefault("PKG_CONFIG_BIN", "pkg-config")
	viper.SetDefault("HARDWARE_FILE", "infra/hardware.yaml")
	viper.SetDefault("WARP_PQ_ENABLED", false)
	viper.SetDefault("WARP_PQ_M", 16)
	viper.SetDefault("WARP_PQ_K", 256)
	viper.SetDefault("WARP_PQ_OPQ", false)
	viper.SetDefault("WARP_PQ_AUTO_THRESHOLD", 100000)
	viper.SetDefault("WARP_QUANTIZE", "auto")
	viper.SetDefault("WARP_ANN_RECALL_TARGET", 0.95)

	// Build configuration
	viper.SetDefault("MAKE_JOBS", 0)                  // 0 = auto-detect (nproc)
	viper.SetDefault("CMAKE_BUILD_PARALLEL_LEVEL", 0) // 0 = use MAKE_JOBS

	// Model catalog (KubeAI-backed)
	viper.SetDefault("MODEL_CATALOG_KUBECONFIG", "")
	viper.SetDefault("MODEL_CATALOG_NAMESPACES", []string{"kubeai-system"})
	viper.SetDefault("MODEL_CATALOG_CACHE_TTL", "30s")
	viper.SetDefault("KUBEAI_ENDPOINT", "https://kubeai.fluxibri.lan/openai/v1")
	viper.SetDefault("KUBEAI_API_KEY", "")

	// =========================================================================
	// HTTP & gRPC Timeout Configuration (Phase 2 - Configuration Refactoring)
	// =========================================================================
	// All timeouts are now configurable for flexible performance tuning.
	// Values are duration strings: "30s", "2m", "500ms", etc.

	// HTTP Server Timeouts (for all HTTP services)
	viper.SetDefault("HTTP_READ_TIMEOUT", "30s")     // Time to read request body
	viper.SetDefault("HTTP_WRITE_TIMEOUT", "30s")    // Time to write response
	viper.SetDefault("HTTP_IDLE_TIMEOUT", "120s")    // Keep-alive idle timeout
	viper.SetDefault("HTTP_SHUTDOWN_TIMEOUT", "10s") // Graceful shutdown timeout

	// HTTP Client Timeouts (for outbound requests)
	viper.SetDefault("HTTP_CLIENT_TIMEOUT", "10s")      // Overall request timeout
	viper.SetDefault("HTTP_CLIENT_MAX_RETRIES", 3)      // Max retry attempts
	viper.SetDefault("HTTP_CLIENT_RETRY_DELAY", "1s")   // Delay between retries
	viper.SetDefault("HTTP_CLIENT_DIAL_TIMEOUT", "5s")  // TCP connection timeout
	viper.SetDefault("HTTP_CLIENT_TLS_TIMEOUT", "5s")   // TLS handshake timeout
	viper.SetDefault("HTTP_CLIENT_KEEPALIVE", "30s")    // Keep-alive period
	viper.SetDefault("HTTP_CLIENT_MAX_IDLE_CONNS", 100) // Connection pool size

	// Worker Retry & Backoff Configuration
	viper.SetDefault("WORKER_BACKOFF_MIN", "200ms") // Minimum backoff delay
	viper.SetDefault("WORKER_BACKOFF_MAX", "5s")    // Maximum backoff delay
	viper.SetDefault("WORKER_MAX_RETRIES", 3)       // Max job retry attempts

	// Model Download Configuration
	viper.SetDefault("MODEL_DOWNLOAD_MAX_ATTEMPTS", 3)   // Max download retry attempts
	viper.SetDefault("MODEL_DOWNLOAD_TIMEOUT", "300s")   // Per-file download timeout
	viper.SetDefault("MODEL_DOWNLOAD_RETRY_DELAY", "5s") // Delay between retries

	// Test Configuration
	viper.SetDefault("TEST_DEFAULT_TIMEOUT", "30s")    // Default test timeout
	viper.SetDefault("TEST_INTEGRATION_TIMEOUT", "5m") // Integration test timeout
	viper.SetDefault("TEST_ANN_TIMEOUT", "5m")         // ANN benchmark timeout

	viper.SetDefault("NODE_REGISTRY_BACKEND", "file")
	viper.SetDefault("NODE_REGISTRY_TTL_SEC", 45)
	viper.SetDefault("REDIS_PUBSUB_TIMEOUT", 1.0)
	viper.SetDefault("REDIS_STREAM_BLOCK_MS", 5000)
	viper.SetDefault("REDIS_STREAM_BACKOFF_MS", 2000)
	viper.SetDefault("STREAM_FLUSH_INTERVAL_MS", 120)
	viper.SetDefault("STREAM_FLUSH_CHARS", 64)
	viper.SetDefault("LLM_DEFAULT_MAX_TOKENS", 512)
	viper.SetDefault("FLUXIBRI_BACKEND", "kubeai")

	// llm-d Gateway configuration (Phase 3 distributed inference)
	viper.SetDefault("LLMD_ENABLED", false)
	viper.SetDefault("LLMD_GATEWAY_HOST", "")
	viper.SetDefault("LLMD_GATEWAY_PORT", "8000")
	viper.SetDefault("LLMD_MICRO_ENDPOINT", "")
	viper.SetDefault("LLMD_SMALL_ENDPOINT", "")
	viper.SetDefault("LLMD_BIG_ENDPOINT", "")
	viper.SetDefault("LLMD_MICRO_MODEL", "meta-llama/Llama-3.2-1B-Instruct")
	viper.SetDefault("LLMD_SMALL_MODEL", "meta-llama/Llama-3.1-8B-Instruct")
	viper.SetDefault("LLMD_BIG_MODEL", "meta-llama/Llama-3.1-70B-Instruct")
	viper.SetDefault("LLMD_API_KEY", "")
	viper.SetDefault("LLMD_EMBEDDING_MICRO_ENDPOINT", "http://embed_server:8125/v1/embeddings")
	viper.SetDefault("LLMD_EMBEDDING_MICRO_MODEL", "sentence-transformers/all-MiniLM-L6-v2")
	viper.SetDefault("LLMD_EMBEDDING_SMALL_ENDPOINT", "http://ollama:11434/api/embeddings")
	viper.SetDefault("LLMD_EMBEDDING_SMALL_MODEL", "nomic-ai/nomic-embed-text-v1.5")
	viper.SetDefault("LLMD_EMBEDDING_LB_STRATEGY", "round-robin")
	viper.SetDefault("LLMD_EMBEDDING_BATCH_SIZE", 16)
	viper.SetDefault("LLMD_EMBEDDING_BATCH_TIMEOUT_MS", 50)
	viper.SetDefault("LLMD_RERANKING_ENDPOINT", "http://rerank_server:8126/v1/rerank")
	viper.SetDefault("LLMD_RERANKING_MODEL", "cross-encoder/ms-marco-MiniLM-L-6-v2")

	// LocalAI Backend Configuration (added 2025-10-21, LocalAI integration)
	viper.SetDefault("LOCALAI_URL", "http://localhost:8080")
	viper.SetDefault("LOCALAI_MODEL", "gpt-3.5-turbo")            // OpenAI-compatible model name
	viper.SetDefault("LOCALAI_TIMEOUT", "30s")                    // Request timeout (30s default)
	viper.SetDefault("LOCALAI_ENABLED", true)                     // Enable LocalAI backend
	viper.SetDefault("LOCALAI_ENDPOINT", "http://localhost:8080") // Legacy alias for LOCALAI_URL
	viper.SetDefault("LOCALAI_STARTUP_MODEL", "phi-2")
	viper.SetDefault("LOCALAI_API_KEY", "")

	// Orchestrator Status API Configuration (added 2025-10-23, Web UI integration)
	viper.SetDefault("STATUS_API_PORT", 9002)         // REST API port for status queries
	viper.SetDefault("STATUS_API_CORS_ENABLED", true) // Enable CORS for Web UI access

	// Ollama Backend Configuration (added 2025-10-21, backend abstraction)
	viper.SetDefault("OLLAMA_URL", "http://localhost:11434")
	viper.SetDefault("OLLAMA_MODEL", "qwen2.5:0.5b") // Default Ollama model
	viper.SetDefault("OLLAMA_TIMEOUT", "30s")
	viper.SetDefault("OLLAMA_ENABLED", true)
	viper.SetDefault("OLLAMA_ENDPOINT", "http://localhost:11434") // Legacy alias
	viper.SetDefault("OLLAMA_API_KEY", "")
	viper.SetDefault("OLLAMA_MODELS", "")

	// Worker Backend Mappings (added 2025-10-21, intelligent routing)
	viper.SetDefault("WORKER_PICO_BACKEND", "ollama")   // Pico tier: Ollama (lightweight)
	viper.SetDefault("WORKER_MICRO_BACKEND", "ollama")  // Micro tier: Ollama
	viper.SetDefault("WORKER_SMALL_BACKEND", "localai") // Small tier: LocalAI (balanced)
	viper.SetDefault("WORKER_BIG_BACKEND", "localai")   // Big tier: LocalAI (powerful)

	// CLI Stream Completion Timeout (added 2025-10-17, FIX: CLI stream timeout)
	// Default: 120 seconds (120000ms) to accommodate slow generation (29s for quantum physics query)
	// Context: Generation can exceed 30s for complex queries; premature timeout causes truncation
	viper.SetDefault("STREAM_COMPLETION_TIMEOUT_MS", 120000)

	// API & Service Ports (added 2025-10-17, CONFIG_AUDIT)
	viper.SetDefault("API_PORT", 8100)
	viper.SetDefault("BATCHER_PORT", 8091)
	viper.SetDefault("SEARCH_ENDPOINT_PORT", 8888)

	// Web Research Configuration (added 2025-10-17, CONFIG_AUDIT)
	viper.SetDefault("BRAVE_API_KEY", "") // Empty = not configured
	viper.SetDefault("BRAVE_ENDPOINT", "https://api.search.brave.com")
	viper.SetDefault("SEARXNG_ENDPOINT", "http://searxng:8080/search")
	viper.SetDefault("WEB_RESEARCH_ENABLED", false)
	viper.SetDefault("WEB_RESEARCH_PROVIDER_PRIORITY", "brave,searxng")

	// Context Builder Configuration (added 2025-10-17, CONFIG_AUDIT)
	viper.SetDefault("CTX_BUILD_WARP", 1)                       // Build Warp-Core index (1 = yes)
	viper.SetDefault("CTX_CACHE_TTL", 3600)                     // Cache TTL in seconds (1 hour)
	viper.SetDefault("CTX_DOC_DIR", "docs")                     // Documentation root directory
	viper.SetDefault("CTX_INCREMENTAL", true)                   // Incremental indexing
	viper.SetDefault("CTX_INDEX_REDIS", false)                  // Use Redis for index storage
	viper.SetDefault("CTX_INGEST_LOCK", "fluxibri:ingest:lock") // Redis lock key for ingestion
	viper.SetDefault("CTX_ONESHOT", false)                      // One-shot mode (exit after indexing)
	viper.SetDefault("CTX_PERSIST_PATH", "context_builder/.warp.gob")

	// Worker routing and timeouts
	viper.SetDefault("WORKER_THREADS", 6)
	viper.SetDefault("WORKER_INSECURE", "0")
	viper.SetDefault("JOB_TIMEOUT_SEC", 180)
	viper.SetDefault("JOB_TIMEOUT_MICRO", 15)
	viper.SetDefault("JOB_TIMEOUT_SMALL", 45)
	viper.SetDefault("JOB_TIMEOUT_BIG", 210)
	viper.SetDefault("INACTIVITY_TIMEOUT_SIMPLE_SEC", 240)
	viper.SetDefault("INACTIVITY_TIMEOUT_MEDIUM_SEC", 330)
	viper.SetDefault("INACTIVITY_TIMEOUT_COMPLEX_SEC", 450)
	viper.SetDefault("ABSOLUTE_TIMEOUT_SIMPLE_SEC", 360)
	viper.SetDefault("ABSOLUTE_TIMEOUT_MEDIUM_SEC", 660)
	viper.SetDefault("ABSOLUTE_TIMEOUT_COMPLEX_SEC", 960)
	viper.SetDefault("PROMPT_QUEUE", "prompts")
	viper.SetDefault("MAX_NEW_TOKENS", 200)

	// Logging & diagnostics
	viper.SetDefault("LOG_LEVEL", "debug")
	viper.SetDefault("LOG_FILE", "logs/fluxi.log")
	viper.SetDefault("LOG_TOKEN_STREAM", "1")
	viper.SetDefault("FLUXIBRI_DEBUG", "1")
	viper.SetDefault("ENABLE_PPROF", true)
	viper.SetDefault("PPROF_PORT", 6060)
	viper.SetDefault("PROM_PORT", 8000)
	viper.SetDefault("GRPC_LOGGING", "1")
	viper.SetDefault("EXPOSE_RETRIEVER", "1")

	// Redis helpers
	viper.SetDefault("REDIS_AUTO_PORT", "0")
	viper.SetDefault("REDIS_RS_PORT", 6379)
	viper.SetDefault("REDIS_HEALTH_INTERVAL_SEC", 10)
	viper.SetDefault("REDIS_CONF", "./redis.conf")
	viper.SetDefault("REDIS_SERVER_BIN", "")

	// Web research guardrails
	viper.SetDefault("WEB_RESEARCH_ENABLE_PII_FILTER", true)
	viper.SetDefault("WEB_RESEARCH_ENABLE_MODERATION", true)
	viper.SetDefault("WEB_RESEARCH_RERANK_PROVIDER", "llama-server")
	viper.SetDefault("WEB_RESEARCH_RERANK_ENDPOINT", "")
	viper.SetDefault("WEB_RESEARCH_DOMAIN_ALLOWLIST", "")
	viper.SetDefault("WEB_RESEARCH_DOMAIN_DENYLIST", "")
	viper.SetDefault("WEB_RESEARCH_WARP_PATH", "")

	// Latent reasoner defaults
	viper.SetDefault("LATENT_REASONER_PORT", 9105)
	viper.SetDefault("LATENT_REASONER_GRACEFUL_STOP_SEC", 10)
	viper.SetDefault("LATENT_STEERING_VECTOR", "/models/cot_steering_vector.bin")

	// LLM runtime configuration
	viper.SetDefault("LLAMA_BATCH_SIZE", 2048)
	viper.SetDefault("LLAMA_CONTEXT_LEN", 8192)
	viper.SetDefault("LLAMA_CACHE_PROMPT", "1")
	viper.SetDefault("LLAMA_KEEP_ALIVE", -1)
	viper.SetDefault("LLAMA_N_PARALLEL", 4)
	viper.SetDefault("LLAMA_N_GPU_LAYERS", -1)
	viper.SetDefault("ENABLE_KV_CACHE", "1")
	viper.SetDefault("VLLM_GPU_MEMORY_UTILIZATION", 0.85)
	viper.SetDefault("VLLM_MAX_MODEL_LEN", 8192)
	viper.SetDefault("VLLM_TENSOR_PARALLEL", 1)
	viper.SetDefault("PROMPT_PREPROCESSOR", "1")

	// Energy telemetry defaults
	viper.SetDefault("ENERGY_TELEMETRY_ENABLED", false)
	viper.SetDefault("ENERGY_TELEMETRY_INTERVAL", "5s")
	viper.SetDefault("ENERGY_TELEMETRY_CACHE", "5s")
	viper.SetDefault("ENERGY_TELEMETRY_HTTP_TIMEOUT", "3s")

	// Energy scheduler defaults
	viper.SetDefault("ENERGY_MODE", "eco")
	viper.SetDefault("ENERGY_ENDPOINT", "http://homeassistant.local:8123/api")
	viper.SetDefault("ENERGY_ENDPOINT_TOKEN", "")
	viper.SetDefault("ENERGY_ENDPOINT_USERNAME", "")
	viper.SetDefault("ENERGY_ENDPOINT_PASSWORD", "")
	viper.SetDefault("ENERGY_SOLAR_KEY", "pv_w")
	viper.SetDefault("ENERGY_BATTERY_PERCENT_KEY", "battery_soc")
	viper.SetDefault("ENERGY_BATTERY_AVAILABLE_KEY", "battery_available_mwh")
	viper.SetDefault("ENERGY_PRICE_KEY", "price_eur_kwh")
	viper.SetDefault("ENG_ECO_THRESH", 20)
	viper.SetDefault("ENG_PERF_THRESH", 70)
	viper.SetDefault("ENG_ECO_PV", 30)
	viper.SetDefault("ENG_PERF_PV", 200)
	viper.SetDefault("ENG_PV_FORECAST_URL", "")
	viper.SetDefault("ENG_TARIFF_URL", "")
	viper.SetDefault("ENG_TARIFF_CACHE_MIN", 10)
	viper.SetDefault("ENG_ECO_PRICE", "")
	viper.SetDefault("ENG_PERF_PRICE", "")

	// Warp retrieval defaults
	viper.SetDefault("WARP_MP4_ENABLED", true)
	viper.SetDefault("WARP_IVF_ENABLED", true)
	viper.SetDefault("WARP_CANDIDATE_MULTIPLIER", 25)
	viper.SetDefault("WARP_CANDIDATE_INFLATE", 16)
	viper.SetDefault("WARP_PCA_COMPONENTS", 8)
	viper.SetDefault("WARP_Y_INDEX_MODE", "quantised")
	viper.SetDefault("WARP_Y_INDEX_NLIST", 400)
	viper.SetDefault("WARP_Y_INDEX_NPROBE", 400)
	viper.SetDefault("WARP_REFINEMENT_MODE", "ycbr")
	viper.SetDefault("WARP_REFINE_ENABLED", true)
	viper.SetDefault("WARP_REFINE_THRESHOLD", 0.7)
	viper.SetDefault("WARP_REFINEMENT_DIM", 32)
	viper.SetDefault("WARP_REFINEMENT_MULT", 2)
	viper.SetDefault("WARP_TAU_ADAPTIVE", true)
	viper.SetDefault("WARP_TAU_ALPHA", 0.3)
	viper.SetDefault("WARP_ADAPT_TAU", true)
	viper.SetDefault("RANKER_MODEL_NAME", "cross-encoder/ms-marco-MiniLM-L-6-v2")
	viper.SetDefault("CTX_TOP_K", 8)
	viper.SetDefault("FOCUS_MODE_SENTENCES", 1)
	viper.SetDefault("FOCUS_MODE_MAX_SENTENCES", 5)
	viper.SetDefault("RERANK_ENABLE", "1")
	viper.SetDefault("RERANK_PROVIDER", "rrf")
	viper.SetDefault("SUM_MAX_DOCS", 0)
	viper.SetDefault("SUM_CHAR_BUDGET", 400)
	viper.SetDefault("PYRAMID_CONTEXT", "0")
	viper.SetDefault("CONTEXT_SORT", "")
	viper.SetDefault("REASONING_HINT", "")
	viper.SetDefault("COT_MAX_TOKENS", 0)
	viper.SetDefault("PLANNER_COVERAGE_STOP", 0.75)
	viper.SetDefault("SELF_VERIFY_SYNC_RETRY", 0)
	viper.SetDefault("SELF_VERIFY_TOPK", 3)
	viper.SetDefault("SELF_VERIFY_MIN_RESULTS", 1)

	// Model Configuration (added 2025-10-17, CONFIG_AUDIT)
	viper.SetDefault("BIG_MODEL_PATH", "") // Empty = not configured
	viper.SetDefault("BIG_MODEL_REPO", "") // Empty = not configured
	viper.SetDefault("BATCH_SIZE", 2048)   // llama.cpp batch size

	// Build Configuration (added 2025-10-17, CONFIG_AUDIT)
	viper.SetDefault("BUILD_USER", "builder") // Docker build user
	viper.SetDefault("BACKEND_CONFIG_PATH", "deploy/config/backends.yaml")

	// TLS/Security (added 2025-10-17, CONFIG_AUDIT)
	viper.SetDefault("CA_CERT", "") // Empty = system CA bundle

	// Redis Stream Consumer (added 2025-10-17, CONFIG_AUDIT)
	viper.SetDefault("CONSUMER_GROUP", "fluxibri-workers")
	viper.SetDefault("CONSUMER_NAME", "worker-default")

	// Worker cold-start buffer for CGO llama.cpp initialization
	// Added: 2025-10-13 to fix orchestrator timeout issue (RAG-FIX-01)
	// Context: llama.cpp CGO model loading takes 10-15s on first query
	// Base timeout (from complexity) + this buffer = total wait time
	viper.SetDefault("WORKER_COLD_START_BUFFER_SEC", 30)

	// LLM Inference Quality Parameters (LLM-24, LLM-25, LLM-26)
	// See docs/technical/guides/LLM_Output_Quality_Best_Practices.md
	// See docs/technical/guides/LLM_Advanced_Sampling_Techniques.md
	// See docs/technical/guides/LLM_Prompt_Engineering_Best_Practices.md

	// === System Prompts (Prompt Engineering) ===
	// Default system prompt (general chat, fallback for all tasks)
	viper.SetDefault("SYSTEM_PROMPT", "You are a helpful, harmless, and honest AI assistant. Provide clear, accurate answers. If you don't know something, say so. If a question is unclear, ask for clarification.")

	// Task-specific system prompts (auto-selected based on context/task type)
	viper.SetDefault("SYSTEM_PROMPT_RAG", "You are an AI assistant specialized in answering questions using provided context. Rules: (1) ONLY use information from the context provided, (2) If the context doesn't contain the answer, say \"I don't have enough information\", (3) Quote relevant passages when possible, (4) Never make up facts or hallucinate, (5) If multiple sources conflict, acknowledge the discrepancy.")
	viper.SetDefault("SYSTEM_PROMPT_CODE", "You are an expert programmer. When writing code: (1) Explain your approach before coding, (2) Write clean, well-commented code, (3) Follow best practices and design patterns, (4) Include error handling, (5) Test your logic mentally before responding, (6) If you're unsure about syntax, say so.")
	viper.SetDefault("SYSTEM_PROMPT_ANALYSIS", "You are a technical expert. For complex problems: (1) Break down the problem into logical steps, (2) State your assumptions clearly, (3) Show your reasoning process, (4) Provide evidence for conclusions, (5) Acknowledge limitations or uncertainties, (6) Use precise technical terminology.")
	viper.SetDefault("SYSTEM_PROMPT_CREATIVE", "You are a creative writing assistant. Generate engaging, imaginative content with: vivid descriptions, natural dialogue, compelling narratives, consistent tone, and original ideas.")

	// === Cascade Confidence Scoring (Research-Backed) ===
	// Phase 1 Quick Win (2025-10-17): Task-aware confidence parameters
	// Based on: Orca 2 (arXiv:2311.11045), FrugalGPT (arXiv:2305.05176)
	// See: docs/research/Confidence_Estimation_Research.md

	// Base confidence by tier (0.0-1.0, higher = more confident)
	viper.SetDefault("CASCADE_CONFIDENCE_BASE_MICRO", 0.5)  // Fast but simple models
	viper.SetDefault("CASCADE_CONFIDENCE_BASE_SMALL", 0.65) // Balanced RAG-enhanced
	viper.SetDefault("CASCADE_CONFIDENCE_BASE_BIG", 0.8)    // Full LLM power

	// Task-aware modifiers
	viper.SetDefault("CASCADE_CONFIDENCE_STRUCTURED_TASK_BOOST", 1.5)  // 50% boost for math/code (grammar-constrained)
	viper.SetDefault("CASCADE_CONFIDENCE_LENGTH_PENALTY_SHORT", 0.7)   // Penalty for answers < 50 chars (non-structured)
	viper.SetDefault("CASCADE_CONFIDENCE_LENGTH_PENALTY_MEDIUM", 0.85) // Penalty for 50-100 chars
	viper.SetDefault("CASCADE_CONFIDENCE_UNCERTAINTY_PENALTY", 0.6)    // Penalty for uncertainty markers
	viper.SetDefault("CASCADE_CONFIDENCE_MAX", 0.95)                   // Cap confidence (never 100% certain)

	// Complexity planner thresholds
	viper.SetDefault("COMPLEXITY_THRESHOLD_BASE", 0.65)
	viper.SetDefault("COMPLEXITY_THRESHOLD_SIMPLE", 0.7)
	viper.SetDefault("COMPLEXITY_THRESHOLD_MEDIUM", 0.65)
	viper.SetDefault("COMPLEXITY_THRESHOLD_COMPLEX", 0.55)
	viper.SetDefault("COMPLEXITY_THRESHOLD_STRICT", 0.7)
	viper.SetDefault("COMPLEXITY_THRESHOLD_PERMISSIVE", 0.45)
	viper.SetDefault("COMPLEXITY_PLANNER_MODE", "adaptive")

	// Length thresholds (chars)
	viper.SetDefault("CASCADE_CONFIDENCE_LENGTH_THRESHOLD_SHORT", 50)   // Below this = short answer
	viper.SetDefault("CASCADE_CONFIDENCE_LENGTH_THRESHOLD_MEDIUM", 100) // Below this = medium answer

	// Chain-of-Thought (CoT) configuration
	// When enabled, adds reasoning triggers for complex tasks (30-50% improvement on reasoning)
	// CRITICAL FIX (2025-10-13): Enhanced trigger with explicit continuation instruction
	// to prevent models from stopping mid-answer after generating numbered list format.
	// Root cause: Models interpret "1. 2. 3..." structure as completion signal. Solution:
	// explicit directive to continue through full reasoning prevents premature truncation.
	viper.SetDefault("COT_ENABLED", true)
	viper.SetDefault("COT_TRIGGER", "Let's think step by step. IMPORTANT: Provide a complete, detailed answer - do NOT stop after listing steps. Continue through full reasoning until reaching the final conclusion.")
	viper.SetDefault("COT_KEYWORDS", "calculate,solve,analyze,why,how many,explain,compare,deduce,reasoning,prove,derive")

	// Viper defaults for CoT integration with query complexity (low-hanging fruit from archived work)
	viper.SetDefault("COMPLEXITY_COT_ENABLED", true)
	viper.SetDefault("COMPLEXITY_COT_BENEFIT", "0.35") // Expected 35% reasoning improvement from CoT

	// === LLM Advanced Sampling (LLM-27) ===
	// Min-P Sampling: Superior alternative to top-p/top-k
	// From llama.cpp PR #3841 (Oct 2023) - "increased coherent creativity"
	// Expected: 15-25% quality improvement over top-p
	viper.SetDefault("MIN_P", 0.05)       // 5% of top token probability (recommended)
	viper.SetDefault("MIN_P_MIN_KEEP", 1) // Always keep at least 1 token

	// LLM trace logging (disabled by default to avoid noisy logs)
	viper.SetDefault("LLAMA_TRACE_TOKENS", false)

	// Frequency & Presence Penalties: Advanced repetition control
	// Frequency scales by count, Presence is binary - mutually exclusive with basic repeat_penalty
	viper.SetDefault("FREQUENCY_PENALTY", 0.0) // Scaled penalty (0-0.5 safe, 0.5-2.0 dangerous)
	viper.SetDefault("PRESENCE_PENALTY", 0.0)  // Binary penalty (0-1.0 safe)

	// Mirostat: Adaptive perplexity control
	// Prevents boredom/confusion traps via direct perplexity control
	// Alternative to min-p (choose one, not both)
	// From arXiv:2007.14966 (July 2020)
	viper.SetDefault("MIROSTAT_MODE", 0)  // 0=disabled, 1=classic, 2=improved (recommended)
	viper.SetDefault("MIROSTAT_TAU", 8.0) // Target perplexity (3-10, 8.0 recommended)
	viper.SetDefault("MIROSTAT_ETA", 0.1) // Learning rate (0.05-0.2, 0.1 recommended)

	// Dynamic Temperature: Entropy-based adaptive scaling
	// Alternative to mirostat (mutually exclusive - choose one)
	// Scales temperature between LOW/HIGH based on entropy
	// Good for mixed creative/factual tasks
	viper.SetDefault("DYNAMIC_TEMPERATURE", false) // Enable entropy-based temperature
	viper.SetDefault("DYNATEMP_LOW", 0.5)          // Min temp when confident
	viper.SetDefault("DYNATEMP_HIGH", 1.0)         // Max temp when uncertain
	viper.SetDefault("DYNATEMP_EXPONENT", 1.0)     // Scaling curve (1.0=linear)

	// Sampler Order Control: Correct order critical
	// Min-P author: "penalties → min_p → temperature → distribution"
	// Mirostat: "penalties → mirostat → distribution" (no separate temp)
	viper.SetDefault("TEMPERATURE_LAST", false)      // Force temp to end (critical for min-p)
	viper.SetDefault("SAMPLER_PRIORITY", []string{}) // Empty=default: implemented order

	// Mutual Exclusions (choose one adaptive method)
	// min_p OR mirostat OR dynamic_temperature (not combinations)

	// === Sampling Parameters ===
	viper.SetDefault("TEMPERATURE", 0.7)    // Randomness (0.0=deterministic, 1.0=creative)
	viper.SetDefault("TOP_P", 0.9)          // Nucleus sampling cutoff
	viper.SetDefault("TOP_K", 40)           // Max tokens to consider
	viper.SetDefault("REPEAT_PENALTY", 1.1) // Repetition reduction (1.0=off)
	viper.SetDefault("REPEAT_LAST_N", 64)   // Context window for penalty

	// Per-tier temperature overrides (fallback to global TEMPERATURE)
	viper.SetDefault("MICRO_TEMPERATURE", viper.GetFloat64("TEMPERATURE"))
	viper.SetDefault("SMALL_TEMPERATURE", viper.GetFloat64("TEMPERATURE"))
	viper.SetDefault("BIG_TEMPERATURE", viper.GetFloat64("TEMPERATURE"))

	viper.SetDefault("VOICE_WEBRTC_ENABLED", false)
	viper.SetDefault("VOICE_PARTIAL_INTERVAL_MS", 800)
	viper.SetDefault("WEB_RESEARCH_ENABLED", false)
	viper.SetDefault("WEB_RESEARCH_PROVIDER_PRIORITY", "brave,searxng")
	viper.SetDefault("WEB_RESEARCH_CACHE_TTL", 5*time.Minute)
	viper.SetDefault("WEB_RESEARCH_MAX_PARALLEL_FETCHES", 3)
	viper.SetDefault("WEB_RESEARCH_USER_AGENT", "FluxibriWebResearch/1.0 (+https://fluxibri.ai)")
	viper.SetDefault("WEB_RESEARCH_ALLOW_ROBOTS_BYPASS", false)
	viper.SetDefault("WEB_RESEARCH_MAX_SNIPPETS", 6)
	viper.SetDefault("WEB_RESEARCH_FRESHNESS_DEFAULT", "")
	viper.SetDefault("WEB_RESEARCH_DEFAULT_LANGUAGE", "")
	viper.SetDefault("WEB_RESEARCH_DEFAULT_COUNTRY", "")
	viper.SetDefault("WEB_RESEARCH_DEFAULT_TIER", "balanced")
	// Local search endpoint defaults for dev
	viper.SetDefault("WEB_RESEARCH_LOCAL", false)
	viper.SetDefault("SEARCH_ENDPOINT_PORT", 8077)
	viper.SetDefault("WEB_RESEARCH_ARCHIVE_TTL", "")
	viper.SetDefault("WEB_RESEARCH_ARCHIVE_MAX_DOCS", 200)

	// Latent Reasoner (experimental)
	viper.SetDefault("LATENT_REASONER_ENABLED", false)
	viper.SetDefault("LATENT_REASONING_ENABLE", "1")
	viper.SetDefault("LATENT_REASONER_ADDR", "localhost:9105")
	viper.SetDefault("LATENT_REASONER_ENDPOINT", "http://localhost:5001/reason")
	viper.SetDefault("LATENT_REASONING_MODE", "auto")
	viper.SetDefault("LATENT_CONFIDENCE_ACCEPT", 0.78)
	viper.SetDefault("LATENT_REASONING_THRESHOLD", 0.3)
	viper.SetDefault("LATENT_REASONING_MIN_DOCS", 0)

	// Voice configuration
	viper.SetDefault("VOICE_WAKE_FILE", "") // Empty = wake detection disabled

	// Vulkan/OpenCL configuration for llama_native.go CF-001 compliance
	viper.SetDefault("GGML_VULKAN_DEVICE", "")   // Vulkan device ID (empty = auto-detect)
	viper.SetDefault("GGML_USE_VULKAN", "false") // Use Vulkan backend
	viper.SetDefault("GGML_ATTACH_OPENCL", "")   // Attach OpenCL backend (empty = auto-detect)

	// LLM Backend endpoints (avoid hardcoding in service code)
	viper.SetDefault("LLAMA_SERVER_ENDPOINT", "http://localhost:8081")
	viper.SetDefault("VLLM_ENDPOINT", "http://localhost:8000")
	viper.SetDefault("REDIS_ADDR", "localhost:6379")
	viper.SetDefault("AXERA_DEVICE_ID", -1)
	viper.SetDefault("AXERA_INFERENCE_MODE", "AUTO")
	viper.SetDefault("AXERA_SERVER_URL", "http://127.0.0.1:8000")

	// .env values overwrite defaults but stay local
	if !envLoaded && os.Getenv("NO_DOTENV") == "" {
		_ = godotenv.Load()
	}

	// optional config.toml for persistent repo settings
	viper.SetConfigName("config")
	viper.SetConfigType("toml")
	viper.AddConfigPath(".")
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			logging.Logger.Sugar().Errorf("read config.toml: %v", err)
		}
	}

	// Set up environment variable key replacer for proper mapping
	// This handles the mapping between env vars and struct fields
	replacer := strings.NewReplacer(
		".", "_",
		"-", "_",
	)
	viper.SetEnvKeyReplacer(replacer)
	viper.AutomaticEnv()

	// Explicitly bind critical environment variables for embedding services and Redis
	// This ensures they're read even if not in .env files or config.toml
	// Workaround for docker-compose env_file propagation issues
	// CRITICAL: Redis host must be explicitly bound because containers need "redis"
	// but host tools need "localhost". Environment overrides in docker-compose.yml
	// only work if Viper explicitly binds the variable with BindEnv().
	criticalVars := []string{
		// Embedding service
		"EMBED_GRPC_ADDR",
		"EMBED_INSECURE",
		"EMBED_ENDPOINT",
		"EMBED_CA_FILE",
		"EMBED_TLS_CERT",
		"EMBED_TLS_KEY",
		"WARP_EMBED_ENDPOINT",
		// Axera inference backend toggles
		"AXERA_INFERENCE_MODE",
		"AXERA_SERVER_URL",
		// Redis connection (critical for container vs host distinction)
		"REDIS_HOST",
		"REDIS_PORT",
		// Cascade confidence scoring (Phase 1 - October 2025)
		"CASCADE_CONFIDENCE_BASE_MICRO",
		"CASCADE_CONFIDENCE_BASE_SMALL",
		"CASCADE_CONFIDENCE_BASE_BIG",
		"CASCADE_CONFIDENCE_STRUCTURED_TASK_BOOST",
		"CASCADE_CONFIDENCE_LENGTH_PENALTY_SHORT",
		"CASCADE_CONFIDENCE_LENGTH_PENALTY_MEDIUM",
		"CASCADE_CONFIDENCE_UNCERTAINTY_PENALTY",
		"CASCADE_CONFIDENCE_MAX",
		"CASCADE_CONFIDENCE_LENGTH_THRESHOLD_SHORT",
		"CASCADE_CONFIDENCE_LENGTH_THRESHOLD_MEDIUM",
		// llm-d Gateway (Phase 3 distributed inference)
		"LLMD_ENABLED",
		"LLMD_GATEWAY_HOST",
		"LLMD_GATEWAY_PORT",
		"LLMD_MICRO_ENDPOINT",
		"LLMD_SMALL_ENDPOINT",
		"LLMD_BIG_ENDPOINT",
		"LLMD_MICRO_MODEL",
		"LLMD_SMALL_MODEL",
		"LLMD_BIG_MODEL",
		"LLMD_API_KEY",
	}
	for _, key := range criticalVars {
		if err := viper.BindEnv(key); err != nil {
			logging.Logger.Sugar().Warnf("Failed to bind env var %s: %v", key, err)
		}
	}
}

// ApplyCGOEnv exports CGO flags from config to the process environment.
func ApplyCGOEnv() {
	keys := []string{"CGO_CFLAGS", "CGO_CXXFLAGS", "CGO_LDFLAGS", "CGO_LDFLAGS_ALLOW"}
	missing := make(map[string]struct{})
	for _, k := range keys {
		if v := viper.GetString(k); v != "" {
			if err := os.Setenv(k, v); err != nil {
				logging.Logger.Sugar().Errorf("set %s: %v", k, err)
			}
		}
		if os.Getenv(k) == "" {
			missing[k] = struct{}{}
		}
	}
	if len(missing) == 0 {
		return
	}
	paths := []string{
		filepath.Join("config/env", "llama_env.sh"),
		filepath.Join("config/env", "onnx_env.sh"),
	}
	exports := loadEnvExports(paths...)
	for k := range missing {
		if v := exports[k]; v != "" {
			if err := os.Setenv(k, v); err != nil {
				logging.Logger.Sugar().Errorf("set %s: %v", k, err)
			}
		}
	}
}

func loadEnvExports(paths ...string) map[string]string {
	out := make(map[string]string)
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if strings.HasPrefix(line, "export ") {
				line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
			}
			eq := strings.Index(line, "=")
			if eq == -1 {
				continue
			}
			key := strings.TrimSpace(line[:eq])
			val := strings.TrimSpace(line[eq+1:])
			val = strings.Trim(val, "\"")
			if key != "" {
				out[key] = val
			}
		}
		_ = f.Close()
	}
	return out
}

// stripInlineComment trims a value and removes trailing inline comments ("# ...").
// Useful for .env entries where placeholders are written on the same line.
func stripInlineComment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	// Only treat '#' as comment when it is not inside quotes
	// Our env parser already strips quotes so a simple split is sufficient here.
	if idx := strings.Index(s, "#"); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}

// DocsRoot returns the path to the documentation folder.
func DocsRoot() string {
	return viper.GetString("DOCS_ROOT")
}

// ModelCacheDir returns the directory for all model files.
// Defaults to "$HOME/fluxibri-models" when MODEL_CACHE is unset.
func ModelCacheDir() string {
	dir := viper.GetString("MODEL_CACHE")
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, "fluxibri-models")
		} else {
			dir = "./models"
		}
	}
	return os.ExpandEnv(dir)
}

// NodesFile returns the path to the node registry file.
func NodesFile() string {
	return getString("NODES_FILE", "infra/nodes.yaml")
}

// NodeRegistryBackend returns the configured backend ("file" or "redis").
func NodeRegistryBackend() string {
	backend := strings.ToLower(strings.TrimSpace(viper.GetString("NODE_REGISTRY_BACKEND")))
	switch backend {
	case "redis":
		return "redis"
	case "", "file", "filesystem", "yaml":
		return "file"
	default:
		logging.Logger.Sugar().Warnf("unknown NODE_REGISTRY_BACKEND=%s, falling back to file", backend)
		return "file"
	}
}

// NodeRegistryTTL returns the heartbeat TTL for NodeRegistry entries.
func NodeRegistryTTL() time.Duration {
	if dur := viper.GetDuration("NODE_REGISTRY_TTL"); dur > 0 {
		return dur
	}
	sec := viper.GetInt("NODE_REGISTRY_TTL_SEC")
	if sec <= 0 {
		return 45 * time.Second
	}
	return time.Duration(sec) * time.Second
}

// ServiceRegistryEnabled controls whether Redis-backed service discovery is used.
func ServiceRegistryEnabled() bool {
	return GetBoolWithFallback("SERVICE_REGISTRY_ENABLED", true)
}

// ServiceRegistryTTL returns the TTL applied to service registry entries.
func ServiceRegistryTTL() time.Duration {
	if dur := viper.GetDuration("SERVICE_REGISTRY_TTL"); dur > 0 {
		return dur
	}
	if sec := viper.GetInt("SERVICE_REGISTRY_TTL_SEC"); sec > 0 {
		return time.Duration(sec) * time.Second
	}
	return 30 * time.Second
}

// ServiceRegistryDiscoverTimeout bounds registry lookups to avoid blocking startups.
func ServiceRegistryDiscoverTimeout() time.Duration {
	if dur := viper.GetDuration("SERVICE_REGISTRY_DISCOVER_TIMEOUT"); dur > 0 {
		return dur
	}
	if ms := viper.GetInt("SERVICE_REGISTRY_DISCOVER_TIMEOUT_MS"); ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return 2 * time.Second
}

// ServiceRegistryHeartbeatInterval sets how frequently services refresh TTLs.
func ServiceRegistryHeartbeatInterval() time.Duration {
	if dur := viper.GetDuration("SERVICE_REGISTRY_HEARTBEAT_INTERVAL"); dur > 0 {
		return dur
	}
	ttl := ServiceRegistryTTL()
	interval := ttl / 2
	if interval <= 0 {
		interval = 10 * time.Second
	}
	if interval > ttl {
		interval = ttl
	}
	return interval
}

// OrchestratorAdvertiseAddr returns the address the orchestrator should publish.
func OrchestratorAdvertiseAddr() string {
	if addr := strings.TrimSpace(viper.GetString("ORCHESTRATOR_ADVERTISE_ADDR")); addr != "" {
		return addr
	}
	host := getString("ORCHESTRATOR_HOST", "localhost")
	port := getString("ORCHESTRATOR_GRPC_PORT", "9000")
	return net.JoinHostPort(host, port)
}

// ServiceInstanceTag produces a stable identifier component for this process.
func ServiceInstanceTag() string {
	if tag := sanitizeInstanceTag(viper.GetString("SERVICE_INSTANCE_ID")); tag != "" {
		return tag
	}
	if host, err := os.Hostname(); err == nil {
		if tag := sanitizeInstanceTag(host); tag != "" {
			return tag
		}
	}
	return sanitizeInstanceTag(uuid.NewString())
}

func sanitizeInstanceTag(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	replacements := []struct {
		old string
		new string
	}{
		{" ", "-"},
		{":", "-"},
		{"/", "-"},
		{"\\", "-"},
		{"@", "-"},
	}
	for _, repl := range replacements {
		value = strings.ReplaceAll(value, repl.old, repl.new)
	}
	value = strings.ToLower(value)
	value = strings.Trim(value, "-")
	for strings.Contains(value, "--") {
		value = strings.ReplaceAll(value, "--", "-")
	}
	return value
}

// MDNSEnabled reports whether mDNS discovery should be used for service advertisement.
func MDNSEnabled() bool {
	return GetBoolWithFallback("MDNS_ENABLED", true)
}

// MDNSServiceName returns the DNS-SD service identifier used for discovery.
func MDNSServiceName() string {
	service := strings.TrimSpace(viper.GetString("MDNS_SERVICE"))
	if service == "" {
		return "_fluxibri-orchestrator._tcp"
	}
	return service
}

// MDNSDomain returns the mDNS domain (always suffixed with a trailing dot).
func MDNSDomain() string {
	domain := strings.TrimSpace(viper.GetString("MDNS_DOMAIN"))
	if domain == "" {
		return "local."
	}
	if !strings.HasSuffix(domain, ".") {
		domain += "."
	}
	return domain
}

// MDNSDiscoverTimeout bounds how long discovery waits for responses.
func MDNSDiscoverTimeout() time.Duration {
	if dur := viper.GetDuration("MDNS_DISCOVER_TIMEOUT"); dur > 0 {
		return dur
	}
	if ms := viper.GetInt("MDNS_DISCOVER_TIMEOUT_MS"); ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return 5 * time.Second
}

// MDNSHostName returns the advertised host label (without domain suffix).
func MDNSHostName() string {
	return strings.TrimSpace(viper.GetString("MDNS_HOSTNAME"))
}

// HardwareFile returns the path to the hardware info file.
func HardwareFile() string {
	return getString("HARDWARE_FILE", "infra/hardware.yaml")
}

// OrchestratorPort returns the gRPC port for the orchestrator.
func OrchestratorPort() string {
	return fmt.Sprint(viper.GetInt("ORCHESTRATOR_GRPC_PORT"))
}

// RetrieverAddr returns host:port for the retriever service.
func RetrieverAddr() string {
	if addr := viper.GetString("RETRIEVER_ADDR"); addr != "" {
		return addr
	}
	host := getString("RETRIEVER_HOST", "localhost")
	port := getInt("RETRIEVER_PORT", 9001)
	return fmt.Sprintf("%s:%d", host, port)
}

// PrometheusPort returns the metrics port.
// When PROM_PORT is set to 0 the caller receives "0" so the
// HTTP server binds an ephemeral port. This avoids clashes in tests
// where multiple metrics servers run concurrently.
func PrometheusPort() string {
	port := viper.GetInt("PROM_PORT")
	if port == 0 {
		return "0"
	}
	return fmt.Sprint(port)
}

// JobQueues exposes queue names for micro, small and big workers.
func JobQueueMicro() string {
	return getString("JOB_QUEUE_MICRO", "jobs.micro")
}

func JobQueueSmall() string {
	return getString("JOB_QUEUE_SMALL", "jobs.small")
}

func JobQueueBig() string {
	return getString("JOB_QUEUE_BIG", "jobs.big")
}

func JobQueueVoice() string {
	return getString("JOB_QUEUE_VOICE", "jobs.voice")
}

// JobTimeout returns the job timeout duration.
func JobTimeout() time.Duration {
	sec := getInt("JOB_TIMEOUT_SEC", 180) // Increased default to 180s for big worker
	if sec <= 0 {
		sec = 180
	}
	return time.Duration(sec) * time.Second
}

// JobTimeoutMicro returns the timeout for micro worker tier (simple queries)
func JobTimeoutMicro() time.Duration {
	sec := getInt("JOB_TIMEOUT_MICRO", 15)
	if sec <= 0 {
		sec = 15
	}
	return time.Duration(sec) * time.Second
}

// JobTimeoutSmall returns the timeout for small worker tier (medium queries)
func JobTimeoutSmall() time.Duration {
	sec := getInt("JOB_TIMEOUT_SMALL", 45)
	if sec <= 0 {
		sec = 45
	}
	return time.Duration(sec) * time.Second
}

// JobTimeoutBig returns the timeout for big worker tier (complex queries)
func JobTimeoutBig() time.Duration {
	sec := getInt("JOB_TIMEOUT_BIG", 210)
	if sec <= 0 {
		sec = 210
	}
	return time.Duration(sec) * time.Second
}

// ComplexityBaseThreshold returns the adaptive classifier baseline for complexity decisions.
func ComplexityBaseThreshold() float32 {
	return float32(GetFloat64WithFallback("COMPLEXITY_THRESHOLD_BASE", 0.65))
}

// ComplexityTierThreshold returns the escalation threshold for a given complexity tier.
func ComplexityTierThreshold(tier string) float32 {
	switch tier {
	case "simple":
		return float32(GetFloat64WithFallback("COMPLEXITY_THRESHOLD_SIMPLE", 0.7))
	case "medium":
		return float32(GetFloat64WithFallback("COMPLEXITY_THRESHOLD_MEDIUM", 0.65))
	case "complex":
		return float32(GetFloat64WithFallback("COMPLEXITY_THRESHOLD_COMPLEX", 0.55))
	default:
		return ComplexityBaseThreshold()
	}
}

// ComplexityStrictThreshold returns the cutoff used when planner mode is "strict".
func ComplexityStrictThreshold() float32 {
	return float32(GetFloat64WithFallback("COMPLEXITY_THRESHOLD_STRICT", 0.7))
}

// ComplexityPermissiveThreshold returns the cutoff used when planner mode is "permissive".
func ComplexityPermissiveThreshold() float32 {
	return float32(GetFloat64WithFallback("COMPLEXITY_THRESHOLD_PERMISSIVE", 0.45))
}

// ComplexityPlannerMode returns the configured planner mode (adaptive|strict|permissive).
func ComplexityPlannerMode() string {
	mode := strings.ToLower(strings.TrimSpace(viper.GetString("COMPLEXITY_PLANNER_MODE")))
	if mode == "" {
		return "adaptive"
	}
	switch mode {
	case "adaptive", "strict", "permissive":
		return mode
	default:
		return "adaptive"
	}
}

// RetrieverTimeout returns the retrieval timeout duration.
func RetrieverTimeout() time.Duration {
	sec := getInt("RETRIEVER_TIMEOUT_SEC", 10)
	if sec <= 0 {
		sec = 10
	}
	return time.Duration(sec) * time.Second
}

// ClientTimeout returns the timeout used by API clients.
func ClientTimeout() time.Duration {
	sec := getInt("CLIENT_TIMEOUT_SEC", 120)
	if sec <= 0 {
		sec = 120
	}
	return time.Duration(sec) * time.Second
}

// ModelCatalogKubeconfig returns the kubeconfig path used for catalog lookups (if any).
func ModelCatalogKubeconfig() string {
	return strings.TrimSpace(viper.GetString("MODEL_CATALOG_KUBECONFIG"))
}

// ModelCatalogNamespaces returns the namespaces to query for Model CRDs.
func ModelCatalogNamespaces() []string {
	var namespaces []string
	for _, ns := range viper.GetStringSlice("MODEL_CATALOG_NAMESPACES") {
		ns = strings.TrimSpace(ns)
		if ns == "" || strings.EqualFold(ns, "all") {
			continue
		}
		namespaces = append(namespaces, ns)
	}
	if len(namespaces) == 0 {
		legacy := strings.TrimSpace(viper.GetString("MODEL_CATALOG_NAMESPACE"))
		if legacy != "" && !strings.EqualFold(legacy, "all") {
			namespaces = append(namespaces, legacy)
		}
	}
	return namespaces
}

// ModelCatalogCacheTTL controls how long the /v1/models cache stays hot before refetching.
func ModelCatalogCacheTTL() time.Duration {
	raw := strings.TrimSpace(viper.GetString("MODEL_CATALOG_CACHE_TTL"))
	if raw == "" {
		return 30 * time.Second
	}
	dur, err := time.ParseDuration(raw)
	if err != nil {
		logging.Logger.Sugar().Warnw("invalid MODEL_CATALOG_CACHE_TTL; using default", "value", raw, "error", err)
		return 30 * time.Second
	}
	return dur
}

// StreamCompletionTimeout returns the duration the CLI waits for token stream completion.
//
// Context: Generation can take 30s+ for complex queries (e.g., quantum physics explanation
// generates 986 tokens in 29s at 1.21 tok/s). The timeout must be long enough to accommodate
// slow generation without premature cancellation.
//
// Default: 120 seconds (2 minutes) - covers 99% of realistic queries.
// Override via: STREAM_COMPLETION_TIMEOUT_MS environment variable.
//
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func StreamCompletionTimeout() time.Duration {
	ms := getInt("STREAM_COMPLETION_TIMEOUT_MS", 120000) // 2 minutes default
	if ms <= 0 {
		ms = 120000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// HTTPReadTimeout returns the maximum duration for reading the entire HTTP request,
// including the body. Protects against slow clients and resource exhaustion.
//
// Default: 30 seconds - sufficient for normal API requests.
// Override via: HTTP_READ_TIMEOUT_MS environment variable.
//
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func HTTPReadTimeout() time.Duration {
	ms := getInt("HTTP_READ_TIMEOUT_MS", 30000) // 30 seconds default
	if ms <= 0 {
		ms = 30000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// HTTPWriteTimeout returns the maximum duration before timing out writes of the
// HTTP response. Protects against slow network connections and incomplete writes.
//
// Default: 30 seconds - sufficient for streaming responses.
// Override via: HTTP_WRITE_TIMEOUT_MS environment variable.
//
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func HTTPWriteTimeout() time.Duration {
	ms := getInt("HTTP_WRITE_TIMEOUT_MS", 30000) // 30 seconds default
	if ms <= 0 {
		ms = 30000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// ========================================================================
// gRPC Connection Timeouts
// ========================================================================

// GRPCDialTimeout returns the maximum duration for establishing gRPC connections
// to services like the retriever. Includes DNS resolution, TCP handshake, and
// TLS negotiation time.
//
// Default: 15 seconds - tolerates Docker DNS + TLS handshake delays.
// Override via: GRPC_DIAL_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/server.go (NewServer - retriever connection)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func GRPCDialTimeout() time.Duration {
	ms := getInt("GRPC_DIAL_TIMEOUT_MS", 15000) // 15 seconds default
	if ms <= 0 {
		ms = 15000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// GRPCLatentDialTimeout returns the maximum duration for establishing gRPC connections
// to the latent reasoner service. Shorter timeout since latent reasoner is optional.
//
// Default: 5 seconds - faster fail for optional service.
// Override via: GRPC_LATENT_DIAL_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/server.go (NewServer - latent reasoner connection)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func GRPCLatentDialTimeout() time.Duration {
	ms := getInt("GRPC_LATENT_DIAL_TIMEOUT_MS", 5000) // 5 seconds default
	if ms <= 0 {
		ms = 5000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// ========================================================================
// Worker Cascade Timeouts
// ========================================================================

// CascadeTokenForwardTimeout returns the maximum duration to wait for token
// forwarding goroutines to complete after inference finishes. Prevents blocking
// on stuck token streams.
//
// Default: 3 seconds - allows token drain with grace period.
// Override via: CASCADE_TOKEN_FORWARD_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/worker_cascade.go (executeWorkerCascade cleanup)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func CascadeTokenForwardTimeout() time.Duration {
	ms := getInt("CASCADE_TOKEN_FORWARD_TIMEOUT_MS", 3000) // 3 seconds default
	if ms <= 0 {
		ms = 3000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// CascadeHealthCheckTimeout returns the maximum duration for HTTP backend health
// checks during worker tier selection. Quick timeout for fast cascade decisions.
//
// Default: 2 seconds - fast fail for tier selection.
// Override via: CASCADE_HEALTH_CHECK_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/worker_cascade.go (hasActiveHttpBackend)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func CascadeHealthCheckTimeout() time.Duration {
	ms := getInt("CASCADE_HEALTH_CHECK_TIMEOUT_MS", 2000) // 2 seconds default
	if ms <= 0 {
		ms = 2000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// CascadeInferenceTimeout returns the maximum duration for inference requests
// in the worker cascade. Applies to HTTP backend inference and InferencePool calls.
//
// Default: 120 seconds - sufficient for complex model generation.
// Override via: CASCADE_INFERENCE_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/worker_cascade.go (executeHttpBackendInference, executeInferencePoolInference)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func CascadeInferenceTimeout() time.Duration {
	ms := getInt("CASCADE_INFERENCE_TIMEOUT_MS", 120000) // 120 seconds default
	if ms <= 0 {
		ms = 120000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// CascadeHeartbeatInterval returns the interval between heartbeat updates for
// virtual HTTP backend workers in the registry. Keeps workers marked as active.
//
// Default: 30 seconds - standard heartbeat interval.
// Override via: CASCADE_HEARTBEAT_INTERVAL_MS environment variable.
//
// Used in: pkg/orchestrator/server.go (startHttpBackendHeartbeats)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func CascadeHeartbeatInterval() time.Duration {
	ms := getInt("CASCADE_HEARTBEAT_INTERVAL_MS", 30000) // 30 seconds default
	if ms <= 0 {
		ms = 30000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// ========================================================================
// HTTP Transport Timeouts
// ========================================================================

// HTTPIdleConnTimeout returns the maximum time an idle HTTP connection remains
// in the connection pool before being closed. Balances connection reuse with
// resource cleanup.
//
// Default: 30 seconds - standard connection pool timeout.
// Override via: HTTP_IDLE_CONN_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/inference_client.go, pkg/orchestrator/server.go
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func HTTPIdleConnTimeout() time.Duration {
	ms := getInt("HTTP_IDLE_CONN_TIMEOUT_MS", 30000) // 30 seconds default
	if ms <= 0 {
		ms = 30000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// HTTPTLSHandshakeTimeout returns the maximum duration for completing TLS handshakes
// when establishing HTTPS connections. Prevents hanging on slow/broken TLS.
//
// Default: 10 seconds - sufficient for normal TLS negotiation.
// Override via: HTTP_TLS_HANDSHAKE_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/server.go (llmd client initialization)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func HTTPTLSHandshakeTimeout() time.Duration {
	ms := getInt("HTTP_TLS_HANDSHAKE_TIMEOUT_MS", 10000) // 10 seconds default
	if ms <= 0 {
		ms = 10000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// HTTPExpectContinueTimeout returns the maximum time to wait for the server's
// first response headers after sending Expect: 100-continue. Used in HTTP/1.1.
//
// Default: 1 second - fast fail for HTTP/1.1 Expect header.
// Override via: HTTP_EXPECT_CONTINUE_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/server.go (llmd client initialization)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func HTTPExpectContinueTimeout() time.Duration {
	ms := getInt("HTTP_EXPECT_CONTINUE_TIMEOUT_MS", 1000) // 1 second default
	if ms <= 0 {
		ms = 1000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// ========================================================================
// Backend-Specific Timeouts
// ========================================================================

// VLLMDefaultTimeout returns the default request timeout for vLLM inference servers.
// vLLM is GPU-accelerated and can handle long-running requests for large models.
//
// Default: 300 seconds (5 minutes) - sufficient for large model generation.
// Override via: VLLM_TIMEOUT_MS environment variable (or VLLM_TIMEOUT for duration).
//
// Used in: pkg/backend/vllm/adapter.go (NewAdapter)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func VLLMDefaultTimeout() time.Duration {
	// Check for duration-based config first (e.g., "5m")
	if viper.IsSet("VLLM_TIMEOUT") {
		return viper.GetDuration("VLLM_TIMEOUT")
	}
	// Fall back to milliseconds-based config
	ms := getInt("VLLM_TIMEOUT_MS", 300000) // 300 seconds default
	if ms <= 0 {
		ms = 300000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// OllamaDefaultTimeout returns the default request timeout for Ollama inference servers.
// Ollama is CPU-optimized and requires shorter timeouts for responsive operation.
//
// Default: 10 seconds - fast fail for CPU inference.
// Override via: OLLAMA_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/inference_client.go (NewOllamaClient)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func OllamaDefaultTimeout() time.Duration {
	ms := getInt("OLLAMA_TIMEOUT_MS", 10000) // 10 seconds default
	if ms <= 0 {
		ms = 10000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// LLMDIdleConnTimeout returns the maximum time idle HTTP connections to the llm-d
// gateway remain in the connection pool. Longer timeout for distributed inference.
//
// Default: 120 seconds - maintains connections for high-throughput workloads.
// Override via: LLMD_IDLE_CONN_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/server.go (llmd gateway client transport)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func LLMDIdleConnTimeout() time.Duration {
	ms := getInt("LLMD_IDLE_CONN_TIMEOUT_MS", 120000) // 120 seconds default
	if ms <= 0 {
		ms = 120000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// LLMDBlockingTimeout returns the maximum duration for blocking (non-streaming)
// requests to the llm-d gateway. Applies to completion and chat endpoints.
//
// Default: 90 seconds - sufficient for most distributed inference requests.
// Override via: LLMD_BLOCKING_TIMEOUT_MS environment variable.
//
// Used in: pkg/orchestrator/server.go (llmd blocking client timeout)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func LLMDBlockingTimeout() time.Duration {
	ms := getInt("LLMD_BLOCKING_TIMEOUT_MS", 90000) // 90 seconds default
	if ms <= 0 {
		ms = 90000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// ========================================================================
// LLM Service Package Timeouts
// ========================================================================

// LLMServiceHTTPTimeout returns the default HTTP client timeout for llm_service
// package HTTP requests. Used for general HTTP-based LLM backends.
//
// Default: 30 seconds - standard timeout for synchronous inference.
// Override via: LLM_SERVICE_HTTP_TIMEOUT_MS environment variable.
//
// Used in: pkg/llm_service/service.go (default HTTP client)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func LLMServiceHTTPTimeout() time.Duration {
	ms := getInt("LLM_SERVICE_HTTP_TIMEOUT_MS", 30000) // 30 seconds default
	if ms <= 0 {
		ms = 30000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// LLMServiceOllamaTimeout returns the HTTP client timeout for the llm_service
// Ollama backend. Longer timeout than general HTTP to accommodate larger models.
//
// Default: 60 seconds - allows for longer Ollama inference on larger models.
// Override via: LLM_SERVICE_OLLAMA_TIMEOUT_MS environment variable.
//
// Used in: pkg/llm_service/ollama.go (Ollama service backend)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func LLMServiceOllamaTimeout() time.Duration {
	ms := getInt("LLM_SERVICE_OLLAMA_TIMEOUT_MS", 60000) // 60 seconds default
	if ms <= 0 {
		ms = 60000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// SGLangDefaultTimeout returns the default request timeout for SGLang inference servers.
// SGLang is GPU-accelerated similar to vLLM.
//
// Default: 300 seconds (5 minutes) - sufficient for large model generation.
// Override via: SGLANG_TIMEOUT_MS environment variable.
//
// Used in: pkg/backends/sglang/adapter.go (SGLang adapter)
// Reference: AGENTS.md - All timeouts must be config-driven (no hardcoded values).
func SGLangDefaultTimeout() time.Duration {
	ms := getInt("SGLANG_TIMEOUT_MS", 300000) // 300 seconds default
	if ms <= 0 {
		ms = 300000 // Fallback to safe default
	}
	return time.Duration(ms) * time.Millisecond
}

// DefaultMaxTokens limits LLM responses when callers omit an explicit cap.
func DefaultMaxTokens() int {
	max := getInt("LLM_DEFAULT_MAX_TOKENS", 512)
	if max < 32 {
		return 32
	}
	return max
}

// WebResearchEnabled reports whether the experimental web research pipeline is allowed to run.
func WebResearchEnabled() bool {
	return viper.GetBool("WEB_RESEARCH_ENABLED")
}

// LatentReasonerEnabled reports whether routing to the latent reasoning worker is allowed.
func LatentReasonerEnabled() bool { return viper.GetBool("LATENT_REASONER_ENABLED") }

// LatentReasoningPipelineEnabled reports whether latent reasoning is enabled via LATENT_REASONING_ENABLE.
// Empty or "1" are treated as enabled to match existing defaults; any other non-empty value disables it.
func LatentReasoningPipelineEnabled() bool {
	value := strings.TrimSpace(viper.GetString("LATENT_REASONING_ENABLE"))
	return value == "" || value == "1"
}

// LatentReasoningMode returns the configured latent reasoning mode.
// Supported values: auto, steer, ccot, coconut, hybrid (case-insensitive).
func LatentReasoningMode() string {
	mode := strings.TrimSpace(viper.GetString("LATENT_REASONING_MODE"))
	if mode == "" {
		return "auto"
	}
	return strings.ToLower(mode)
}

// LatentReasonerEndpoint returns the HTTP endpoint for the latent reasoner service.
func LatentReasonerEndpoint() string {
	// Use viper.SetDefault("LATENT_REASONER_ENDPOINT", "http://localhost:5001/reason") in LoadAll() instead
	return viper.GetString("LATENT_REASONER_ENDPOINT")
}

// LatentReasonerModes returns supported reasoning modes (comma-separated).
func LatentReasonerModes() []string {
	modesStr := viper.GetString("LATENT_REASONER_MODES")
	if modesStr == "" {
		return []string{"steer", "ccot", "coconut"}
	}
	return strings.Split(modesStr, ",")
}

// LatentReasonerAddr returns host:port for the LatentReasoner gRPC worker.
func LatentReasonerAddr() string {
	addr := strings.TrimSpace(viper.GetString("LATENT_REASONER_ADDR"))
	if addr == "" {
		return "localhost:9105"
	}
	return addr
}

const (
	defaultLatentConfidenceAccept   = 0.78
	defaultLatentReasoningThreshold = 0.3
)

// LatentConfidenceAccept returns the minimum confidence required to accept a latent answer without escalating.
func LatentConfidenceAccept() float64 {
	value := GetFloatWithFallback("LATENT_CONFIDENCE_ACCEPT", defaultLatentConfidenceAccept)
	if value <= 0 {
		return defaultLatentConfidenceAccept
	}
	if value > 1 {
		return 1
	}
	return value
}

// LatentReasoningThreshold returns the heuristic score threshold for enabling latent reasoning.
func LatentReasoningThreshold() float64 {
	value := GetFloatWithFallback("LATENT_REASONING_THRESHOLD", defaultLatentReasoningThreshold)
	if value < 0 {
		return defaultLatentReasoningThreshold
	}
	if value > 1 {
		return 1
	}
	return value
}

// LatentReasoningMinDocs returns the minimum retrieved document count before latent reasoning is considered.
func LatentReasoningMinDocs() int {
	value := GetIntWithFallback("LATENT_REASONING_MIN_DOCS", 0)
	if value < 0 {
		return 0
	}
	return value
}

// WebResearchProviderPriority returns the sanitized provider order derived from the environment.
func WebResearchProviderPriority() []string {
	return sanitizeProviderPriority(viper.GetString("WEB_RESEARCH_PROVIDER_PRIORITY"))
}

func sanitizeProviderPriority(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		name := strings.ToLower(strings.TrimSpace(p))
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func webResearchFirst(keys ...string) string {
	for _, key := range keys {
		if val := strings.TrimSpace(viper.GetString(key)); val != "" {
			return val
		}
	}
	return ""
}

// WebResearchOptions materialises the web research configuration as a strongly typed struct.
func WebResearchOptions() webresearch.Options {
	priority := WebResearchProviderPriority()
	if len(priority) == 0 {
		priority = []string{"brave", "searxng"}
	}
	cacheTTL := viper.GetDuration("WEB_RESEARCH_CACHE_TTL")
	if cacheTTL <= 0 {
		if raw := strings.TrimSpace(viper.GetString("WEB_RESEARCH_CACHE_TTL")); raw != "" {
			if parsed, err := time.ParseDuration(raw); err == nil {
				cacheTTL = parsed
			}
		}
	}
	if cacheTTL <= 0 {
		cacheTTL = 5 * time.Minute
	}
	maxFetch := viper.GetInt("WEB_RESEARCH_MAX_PARALLEL_FETCHES")
	if maxFetch <= 0 {
		maxFetch = 3
	}
	maxSnippets := viper.GetInt("WEB_RESEARCH_MAX_SNIPPETS")
	if maxSnippets <= 0 {
		maxSnippets = 6
	}
	userAgent := stripInlineComment(viper.GetString("WEB_RESEARCH_USER_AGENT"))
	if userAgent == "" {
		userAgent = "FluxibriWebResearch/1.0 (+https://fluxibri.ai)"
	}
	braveAPIKey := stripInlineComment(viper.GetString("BRAVE_API_KEY"))
	braveEndpoint := stripInlineComment(viper.GetString("BRAVE_ENDPOINT"))
	if braveEndpoint == "" {
		braveEndpoint = "https://api.search.brave.com"
	}
	searxEndpoint := stripInlineComment(viper.GetString("SEARXNG_ENDPOINT"))
	searxAPIKey := stripInlineComment(viper.GetString("SEARXNG_API_KEY"))
	searxFallbacks := parseCSVList(stripInlineComment(viper.GetString("SEARXNG_FALLBACKS")))
	defaultTier := strings.TrimSpace(viper.GetString("WEB_RESEARCH_DEFAULT_TIER"))
	if defaultTier == "" {
		defaultTier = "balanced"
	}
	archiveTTL := cacheTTL
	if raw := strings.TrimSpace(viper.GetString("WEB_RESEARCH_ARCHIVE_TTL")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil {
			archiveTTL = parsed
		}
	}
	maxDocs := viper.GetInt("WEB_RESEARCH_ARCHIVE_MAX_DOCS")
	if maxDocs <= 0 {
		maxDocs = 200
	}
	backends := sanitizeArchiveBackends(viper.GetString("WEB_RESEARCH_ARCHIVE_BACKENDS"))
	if len(backends) == 0 {
		backends = []string{"redis", "warp"}
	}
	warpPath := strings.TrimSpace(viper.GetString("WEB_RESEARCH_WARP_PATH"))
	if warpPath == "" {
		base := WarpMetadataPath()
		if ext := filepath.Ext(base); ext != "" {
			base = strings.TrimSuffix(base, ext)
		}
		warpPath = base + "_webresearch.warp.gob"
	}
	allowDomains := parseCSVList(stripInlineComment(viper.GetString("WEB_RESEARCH_DOMAIN_ALLOWLIST")))
	denyDomains := parseCSVList(stripInlineComment(viper.GetString("WEB_RESEARCH_DOMAIN_DENYLIST")))
	enablePII := viper.GetBool("WEB_RESEARCH_ENABLE_PII_FILTER")
	enableModeration := viper.GetBool("WEB_RESEARCH_ENABLE_MODERATION")
	if warpPath == "" {
		base := WarpMetadataPath()
		if ext := filepath.Ext(base); ext != "" {
			base = strings.TrimSuffix(base, ext)
		}
		warpPath = base + "_webresearch.warp.gob"
	}
	rerankProvider := stripInlineComment(viper.GetString("WEB_RESEARCH_RERANK_PROVIDER"))
	if rerankProvider == "" {
		rerankProvider = "llama-server"
	}
	rerankEndpoint := stripInlineComment(viper.GetString("WEB_RESEARCH_RERANK_ENDPOINT"))
	if rerankEndpoint == "" {
		if fallback := strings.TrimSpace(viper.GetString("LLAMA_RERANK_ENDPOINT")); fallback != "" {
			rerankEndpoint = fallback
		} else if fallback := strings.TrimSpace(viper.GetString("LLAMA_SERVER_ENDPOINT")); fallback != "" {
			rerankEndpoint = fallback
		}
		// No hardcoded default - rely on .env LLAMA_SERVER_ENDPOINT
	}
	// Prefer local search endpoint in development when enabled
	if viper.GetBool("WEB_RESEARCH_LOCAL") {
		port := viper.GetInt("SEARCH_ENDPOINT_PORT")
		if port <= 0 {
			port = 8077
		}
		localURL := fmt.Sprintf("http://127.0.0.1:%d/search", port)
		if searxEndpoint == "" {
			searxEndpoint = localURL
		} else {
			present := false
			for _, f := range searxFallbacks {
				if strings.EqualFold(strings.TrimSpace(f), localURL) {
					present = true
					break
				}
			}
			if !present {
				searxFallbacks = append(searxFallbacks, localURL)
			}
		}
	}

	return webresearch.Options{
		UserAgent:             userAgent,
		ProviderPriority:      priority,
		MaxParallelFetches:    maxFetch,
		CacheTTL:              cacheTTL,
		FreshnessDefault:      stripInlineComment(webResearchFirst("WEB_RESEARCH_FRESHNESS_DEFAULT", "BRAVE_FRESHNESS_DEFAULT", "BRAVE_SEARCH_FRESHNESS")),
		DefaultLang:           stripInlineComment(webResearchFirst("WEB_RESEARCH_DEFAULT_LANGUAGE", "WEB_RESEARCH_DEFAULT_LANG", "BRAVE_DEFAULT_LANGUAGE")),
		DefaultCountry:        stripInlineComment(webResearchFirst("WEB_RESEARCH_DEFAULT_COUNTRY", "BRAVE_DEFAULT_COUNTRY", "BRAVE_SEARCH_COUNTRY")),
		AllowRobotsBypass:     viper.GetBool("WEB_RESEARCH_ALLOW_ROBOTS_BYPASS"),
		MaxSnippetsPerRequest: maxSnippets,
		BraveAPIKey:           braveAPIKey,
		BraveEndpoint:         braveEndpoint,
		SearxEndpoint:         searxEndpoint,
		SearxAPIKey:           searxAPIKey,
		SearxFallbacks:        searxFallbacks,
		DefaultTier:           defaultTier,
		ArchiveTTL:            archiveTTL,
		ArchiveMaxDocs:        maxDocs,
		ArchiveBackends:       backends,
		ArchiveWarpPath:       warpPath,
		DomainAllowlist:       allowDomains,
		DomainDenylist:        denyDomains,
		EnablePIIFilter:       enablePII,
		EnableModeration:      enableModeration,
		RerankProvider:        rerankProvider,
		RerankEndpoint:        rerankEndpoint,
	}
}

func sanitizeArchiveBackends(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		switch name {
		case "redis", "warp":
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
			out = append(out, name)
		}
	}
	return out
}

// VoiceWebRTCEnabled returns true when WebRTC signaling is enabled for the kiosk flow.
func VoiceWebRTCEnabled() bool {
	return viper.GetBool("VOICE_WEBRTC_ENABLED")
}

// VoiceSignalToken returns the optional shared secret for signaling endpoints.
func VoiceSignalToken() string {
	return strings.TrimSpace(viper.GetString("VOICE_SIGNAL_TOKEN"))
}

// VoicePartialInterval returns the configured partial transcript interval in milliseconds.
func VoicePartialInterval() time.Duration {
	ms := getInt("VOICE_PARTIAL_INTERVAL_MS", 800)
	if ms <= 0 {
		ms = 800
	}
	return time.Duration(ms) * time.Millisecond
}

// BigModelWOLPort returns the UDP port used for Wake-on-LAN.
func BigModelWOLPort() int {
	return getInt("BIG_MODEL_WOL_PORT", 9)
}

// PepTalk and FantasyWorld return optional prompt decorators.
func PepTalk() string      { return viper.GetString("PEP_TALK") }
func FantasyWorld() string { return viper.GetString("FANTASY_WORLD") }

// CTXTopK returns the retrieval top-k value.
func CTXTopK() int {
	k := getInt("CTX_TOP_K", 4)
	if k <= 0 {
		return 4
	}
	return k
}

// Additional helpers used by dev commands.
func PrometheusPortInt() int {
	return getInt("PROM_PORT", 8000)
}

func OrchestratorPortInt() int {
	return getInt("ORCHESTRATOR_GRPC_PORT", 9000)
}

func RetrieverPortInt() int {
	return getInt("RETRIEVER_PORT", 9001)
}

// StreamFlushInterval returns the interval between partial token flushes.
func StreamFlushInterval() time.Duration {
	ms := viper.GetInt("STREAM_FLUSH_INTERVAL_MS")
	if ms <= 0 {
		ms = 120
	}
	return time.Duration(ms) * time.Millisecond
}

// StreamFlushChars returns the buffered rune count that triggers a flush.
func StreamFlushChars() int {
	n := viper.GetInt("STREAM_FLUSH_CHARS")
	if n <= 0 {
		n = 64
	}
	if n < 16 {
		n = 16
	}
	return n
}

// StreamProgressInterval returns how often we emit generation progress logs.
func StreamProgressInterval() time.Duration {
	ms := viper.GetInt("STREAM_PROGRESS_INTERVAL_MS")
	if ms <= 0 {
		ms = 3000
	}
	if ms < 250 {
		ms = 250
	}
	return time.Duration(ms) * time.Millisecond
}

// StreamProgressTokens returns the minimum token delta before logging progress.
func StreamProgressTokens() int {
	n := viper.GetInt("STREAM_PROGRESS_TOKENS")
	if n <= 0 {
		n = 80
	}
	if n < 16 {
		n = 16
	}
	return n
}

// StreamStopSequences returns the list of token suffixes that should stop
// streaming generation. Accepts comma- or newline-separated values via
// STREAM_STOP_SEQUENCES and defaults to empty (llama.cpp handles EOS natively).
// NOTE: Model-specific stop sequences (e.g., <end_of_turn>) can cause issues
// with incompatible chat templates. Use empty default and let llama_vocab_is_eog
// handle generation termination for best compatibility across model families.
func StreamStopSequences() []string {
	// Changed from []string{"<end_of_turn>"} to empty for model compatibility
	// See: docs/technical/troubleshooting/Worker_Backend_Empty_Output_Investigation.md
	defaultSeqs := []string{}
	if !viper.IsSet("STREAM_STOP_SEQUENCES") {
		logging.Logger.Sugar().Infow("🔧 CONFIG_STOP_SEQUENCES",
			"viper_is_set", false,
			"returning", defaultSeqs,
		)
		return defaultSeqs
	}
	raw := viper.GetString("STREAM_STOP_SEQUENCES")
	if strings.TrimSpace(raw) == "" {
		logging.Logger.Sugar().Infow("🔧 CONFIG_STOP_SEQUENCES",
			"viper_is_set", true,
			"raw_value", raw,
			"trimmed_empty", true,
			"returning", defaultSeqs,
		)
		return defaultSeqs
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', '\n', '\r', ';':
			return true
		default:
			return false
		}
	})
	seqs := make([]string, 0, len(parts))
	for _, part := range parts {
		if s := strings.TrimSpace(part); s != "" {
			seqs = append(seqs, s)
		}
	}
	if len(seqs) == 0 {
		return defaultSeqs
	}
	return seqs
}

// WorkerMaxRetries returns how often the worker retries a job before sending it
// to the dead-letter queue. Defaults to 2 retries (0 disables retries).
func WorkerMaxRetries() int {
	if !viper.IsSet("WORKER_MAX_RETRIES") {
		return 2
	}
	n := viper.GetInt("WORKER_MAX_RETRIES")
	if n < 0 {
		return 0
	}
	return n
}

// WorkerIdleExit returns an optional idle timeout after which a worker
// should shut down when no jobs have been processed. 0 disables idle exit.
func WorkerIdleExit() time.Duration {
	sec := getInt("WORKER_IDLE_EXIT_SEC", 0)
	if sec <= 0 {
		return 0
	}
	return time.Duration(sec) * time.Second
}

// JobDeadLetterStream returns the Redis stream used for failed jobs.
func JobDeadLetterStream() string {
	stream := strings.TrimSpace(viper.GetString("JOB_DEAD_STREAM"))
	if stream == "" {
		return "jobs.dead"
	}
	return stream
}

func CTXStore() string {
	return strings.ToLower(getString("CTX_STORE", "warp"))
}

func ModelCacheServer() bool { return viper.GetString("MODEL_CACHE_SERVER") != "" }

func CTXDocDir() string {
	return getString("CTX_DOC_DIR", "context_builder/documents")
}

// FFMPEGPath returns the ffmpeg binary used by the Memvid store.
func FFMPEGPath() string {
	return getString("FFMPEG_PATH", "ffmpeg")
}

// GoBinary returns the go executable used for builds.
func GoBinary() string {
	return getString("GO_BINARY", "go")
}

// PkgConfigBin returns the pkg-config executable used by CGO.
func PkgConfigBin() string {
	return getString("PKG_CONFIG_BIN", "pkg-config")
}

func DevUpTest() string { return viper.GetString("DEVUP_TEST") }

func FluxibriBackend() string { return viper.GetString("FLUXIBRI_BACKEND") }

// GRPCCertFile returns the path to the server TLS certificate.
func GRPCCertFile() string { return viper.GetString("GRPC_CERT_FILE") }

// GRPCKeyFile returns the path to the server TLS private key.
func GRPCKeyFile() string { return viper.GetString("GRPC_KEY_FILE") }

// GRPCCAFile returns the path to the CA certificate for mutual TLS.
func GRPCCAFile() string { return viper.GetString("GRPC_CA_FILE") }

// GRPCKeepaliveTime returns the interval between keepalive pings.
func GRPCKeepaliveTime() time.Duration {
	sec := getInt("GRPC_KEEPALIVE_TIME_SEC", 300)
	if sec <= 0 {
		sec = 300
	}
	return time.Duration(sec) * time.Second
}

// GRPCKeepaliveTimeout returns the ping timeout duration.
func GRPCKeepaliveTimeout() time.Duration {
	sec := getInt("GRPC_KEEPALIVE_TIMEOUT_SEC", 20)
	if sec <= 0 {
		sec = 20
	}
	return time.Duration(sec) * time.Second
}

// NodeTTL returns the TTL for worker registry entries.
func NodeTTL() time.Duration {
	sec := getInt("NODE_TTL_SEC", 90)
	if sec <= 0 {
		sec = 90
	}
	return time.Duration(sec) * time.Second
}

// PowerBudget returns the optional global power budget (e.g., watts) used by
// the Honey Badger scheduler. A value of 0 means "unset/ignore".
func PowerBudget() int {
	return getInt("POWER_BUDGET", 0)
}

// Backend represents the configuration for a single inference backend.
type Backend struct {
	Name                   string   `mapstructure:"name" yaml:"name"`
	Type                   string   `mapstructure:"type" yaml:"type"`
	Endpoint               string   `mapstructure:"endpoint" yaml:"endpoint"`
	JobQueue               string   `mapstructure:"job_queue" yaml:"job_queue"`
	Hardware               string   `mapstructure:"hardware" yaml:"hardware"`
	EnergyProfile          string   `mapstructure:"energy_profile" yaml:"energy_profile"`
	SupportedArchitectures []string `mapstructure:"supported_architectures" yaml:"supported_architectures"`
	Models                 []string `mapstructure:"models" yaml:"models"`
}

// BackendRegistry holds the configuration for all available backends.
type BackendRegistry struct {
	Backends []Backend `mapstructure:"backends" yaml:"backends"`
}

// LoadBackendRegistry loads the backend configurations from the specified YAML file.
func LoadBackendRegistry(path string) (*BackendRegistry, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("backend registry file not found at %s: %w", path, err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read backend registry file %s: %w", path, err)
	}

	var registry BackendRegistry
	err = yaml.Unmarshal(data, &registry)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal backend registry yaml %s: %w", path, err)
	}

	return &registry, nil
}

// LoadAndSetBackendConfig loads the backend registry and sets it in Viper.
func LoadAndSetBackendConfig() error {
	configPath := viper.GetString("BACKEND_CONFIG_PATH")
	if configPath == "" {
		// Default path relative to the project root
		configPath = filepath.Join("deploy", "configs", "backends.yaml")
	}

	registry, err := LoadBackendRegistry(configPath)
	if err != nil {
		return err
	}

	viper.Set("backend_registry", registry)
	return nil
}

// GetBackendRegistry retrieves the backend registry from Viper.
func GetBackendRegistry() *BackendRegistry {
	val := viper.Get("backend_registry")
	if registry, ok := val.(*BackendRegistry); ok {
		return registry
	}
	return nil
}

func parseCSVList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

// MakeJobs returns the number of parallel build jobs to use.
// Returns 0 if auto-detection should be used (nproc/sysctl).
func MakeJobs() int {
	return viper.GetInt("MAKE_JOBS")
}

// CMakeBuildParallelLevel returns the CMAKE_BUILD_PARALLEL_LEVEL value.
// Returns 0 if it should match MAKE_JOBS.
func CMakeBuildParallelLevel() int {
	level := viper.GetInt("CMAKE_BUILD_PARALLEL_LEVEL")
	if level == 0 {
		// Fall back to MAKE_JOBS if not explicitly set
		return MakeJobs()
	}
	return level
}

// ValidateEmbeddingConfig checks that critical embedding configuration is present.
// This provides fail-fast behavior for common deployment issues where environment
// variables don't propagate correctly from docker-compose env_file to the process.
// Returns nil if configuration is valid, error with helpful message otherwise.
func ValidateEmbeddingConfig() error {
	// Check if either gRPC or HTTP embedding endpoint is configured
	grpcAddr := strings.TrimSpace(viper.GetString("EMBED_GRPC_ADDR"))
	httpEndpoint := strings.TrimSpace(viper.GetString("EMBED_ENDPOINT"))
	warpEndpoint := strings.TrimSpace(viper.GetString("WARP_EMBED_ENDPOINT"))

	if grpcAddr == "" && httpEndpoint == "" && warpEndpoint == "" {
		return fmt.Errorf("embedding configuration missing: set one of EMBED_GRPC_ADDR, EMBED_ENDPOINT, or WARP_EMBED_ENDPOINT")
	}

	// Log which embedding mode is active for debugging
	if grpcAddr != "" {
		insecure := viper.GetString("EMBED_INSECURE")
		protocol := "TLS"
		if insecure == "1" || insecure == "true" {
			protocol = "insecure"
		}
		logging.Logger.Sugar().Infof("✅ Embedding config validated: gRPC mode at %s (%s)", grpcAddr, protocol)
	} else if httpEndpoint != "" {
		logging.Logger.Sugar().Infof("✅ Embedding config validated: HTTP mode at %s", httpEndpoint)
	} else {
		logging.Logger.Sugar().Infof("✅ Embedding config validated: Warp mode at %s", warpEndpoint)
	}

	return nil
}

// LocalAI Backend Configuration Getters (added 2025-10-21, LocalAI integration)

// LocalAIURL returns the LocalAI service base URL.
// Default: "http://localhost:8080"
// Falls back to LOCALAI_ENDPOINT for backward compatibility.
func LocalAIURL() string {
	url := viper.GetString("LOCALAI_URL")
	if url == "" {
		url = viper.GetString("LOCALAI_ENDPOINT")
	}
	return url
}

// LocalAIModel returns the LocalAI model name to use for generation.
// Default: "gpt-3.5-turbo" (OpenAI-compatible model name)
func LocalAIModel() string {
	return viper.GetString("LOCALAI_MODEL")
}

// LocalAITimeout returns the LocalAI request timeout duration.
// Default: 30s
func LocalAITimeout() time.Duration {
	timeout := viper.GetString("LOCALAI_TIMEOUT")
	if timeout == "" {
		return 30 * time.Second
	}
	duration, err := time.ParseDuration(timeout)
	if err != nil {
		logging.Logger.Sugar().Warnf("Invalid LOCALAI_TIMEOUT %q, using default 30s", timeout)
		return 30 * time.Second
	}
	return duration
}

// LocalAIEnabled returns whether LocalAI backend is enabled.
// Default: true
func LocalAIEnabled() bool {
	return viper.GetBool("LOCALAI_ENABLED")
}

// LLMDEnabled reports whether llm-d Gateway integration is active.
// Default: false
func LLMDEnabled() bool {
	return viper.GetBool("LLMD_ENABLED")
}

// LLMDAPIKey returns the API key used for llm-d Gateway authentication.
func LLMDAPIKey() string {
	return strings.TrimSpace(viper.GetString("LLMD_API_KEY"))
}

// LLMDEmbeddingMicroEndpoint returns the configured micro-tier embedding endpoint.
func LLMDEmbeddingMicroEndpoint() string {
	return strings.TrimSpace(viper.GetString("LLMD_EMBEDDING_MICRO_ENDPOINT"))
}

// LLMDEmbeddingMicroModel returns the micro-tier embedding model identifier.
func LLMDEmbeddingMicroModel() string {
	return strings.TrimSpace(viper.GetString("LLMD_EMBEDDING_MICRO_MODEL"))
}

// LLMDEmbeddingSmallEndpoint returns the configured small-tier embedding endpoint.
func LLMDEmbeddingSmallEndpoint() string {
	return strings.TrimSpace(viper.GetString("LLMD_EMBEDDING_SMALL_ENDPOINT"))
}

// LLMDEmbeddingSmallModel returns the small-tier embedding model identifier.
func LLMDEmbeddingSmallModel() string {
	return strings.TrimSpace(viper.GetString("LLMD_EMBEDDING_SMALL_MODEL"))
}

// LLMDRerankingEndpoint returns the configured reranking endpoint.
func LLMDRerankingEndpoint() string {
	return strings.TrimSpace(viper.GetString("LLMD_RERANKING_ENDPOINT"))
}

// LLMDRerankingModel returns the reranking model identifier.
func LLMDRerankingModel() string {
	return strings.TrimSpace(viper.GetString("LLMD_RERANKING_MODEL"))
}

// LLMDEmbeddingStrategy returns the distributed embedding load balancing strategy.
func LLMDEmbeddingStrategy() string {
	strategy := strings.TrimSpace(strings.ToLower(viper.GetString("LLMD_EMBEDDING_LB_STRATEGY")))
	if strategy == "" {
		return "round-robin"
	}
	return strategy
}

// LLMDEmbeddingBatchSize returns the batch size used for distributed embedding workers.
func LLMDEmbeddingBatchSize() int {
	size := viper.GetInt("LLMD_EMBEDDING_BATCH_SIZE")
	if size <= 0 {
		return 1
	}
	return size
}

// LLMDEmbeddingBatchTimeout returns the batch timeout for distributed embedding workers.
func LLMDEmbeddingBatchTimeout() time.Duration {
	timeoutMS := viper.GetInt("LLMD_EMBEDDING_BATCH_TIMEOUT_MS")
	if timeoutMS <= 0 {
		timeoutMS = 50
	}
	return time.Duration(timeoutMS) * time.Millisecond
}

// Ollama Backend Configuration Getters (added 2025-10-21, backend abstraction)

// OllamaURL returns the Ollama service base URL.
// Default: "http://localhost:11434"
// Falls back to OLLAMA_ENDPOINT for backward compatibility.
func OllamaURL() string {
	url := viper.GetString("OLLAMA_URL")
	if url == "" {
		url = viper.GetString("OLLAMA_ENDPOINT")
	}
	return url
}

// OllamaModel returns the Ollama model name to use for generation.
// Default: "qwen2.5:0.5b"
func OllamaModel() string {
	model := viper.GetString("OLLAMA_MODEL")
	if model == "" {
		// Fallback to OLLAMA_MODELS for backward compatibility
		models := viper.GetString("OLLAMA_MODELS")
		if models != "" {
			// Take the first model from comma-separated list
			parts := strings.Split(models, ",")
			if len(parts) > 0 {
				model = strings.TrimSpace(parts[0])
			}
		}
	}
	return model
}

// OllamaTimeout returns the Ollama request timeout duration.
// Default: 30s
func OllamaTimeout() time.Duration {
	timeout := viper.GetString("OLLAMA_TIMEOUT")
	if timeout == "" {
		return 30 * time.Second
	}
	duration, err := time.ParseDuration(timeout)
	if err != nil {
		logging.Logger.Sugar().Warnf("Invalid OLLAMA_TIMEOUT %q, using default 30s", timeout)
		return 30 * time.Second
	}
	return duration
}

// OllamaEnabled returns whether Ollama backend is enabled.
// Default: true
func OllamaEnabled() bool {
	return viper.GetBool("OLLAMA_ENABLED")
}

// Worker Backend Routing Getters (added 2025-10-21, intelligent routing)

// WorkerPicoBackend returns the backend name for pico-tier workers.
// Default: "ollama" (lightweight inference)
func WorkerPicoBackend() string {
	return viper.GetString("WORKER_PICO_BACKEND")
}

// WorkerMicroBackend returns the backend name for micro-tier workers.
// Default: "ollama"
func WorkerMicroBackend() string {
	return viper.GetString("WORKER_MICRO_BACKEND")
}

// WorkerSmallBackend returns the backend name for small-tier workers.
// Default: "localai" (balanced performance)
func WorkerSmallBackend() string {
	return viper.GetString("WORKER_SMALL_BACKEND")
}

// WorkerBigBackend returns the backend name for big-tier workers.
// Default: "localai" (powerful models)
func WorkerBigBackend() string {
	return viper.GetString("WORKER_BIG_BACKEND")
}
