// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides type definitions and structured configuration for Fluxibri Core.
//
// This package defines all configuration structures used throughout the application,
// providing type-safe access to configuration values with validation and environment
// variable mapping. The types ensure compile-time safety and clear contracts for
// configuration management.
//
// # Configuration Structure
//
// The main configuration is organized hierarchically:
//   - FluxibriConfig: Root configuration containing all subsystems
//   - CoreConfig: Basic application settings (environment, logging, etc.)
//   - RedisConfig: Redis connection and pooling configuration
//   - WorkerConfig: Worker tier definitions and job queue settings
//   - ModelConfig: Model paths, repositories, and LLM settings
//   - WebResearchConfig: Web search and research pipeline settings
//   - FeatureConfig: Feature flags and experimental options
//
// # Type Safety
//
// All configuration types include:
//   - Struct tags for environment variable mapping (env)
//   - Struct tags for YAML/JSON serialization (yaml, json)
//   - Validation tags for required fields and constraints (validate)
//   - Default values for optional fields (env-default)
//
// # Usage Example
//
//	// Load structured configuration with validation
//	cfg, err := config.LoadStructured()
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Access typed configuration
//	redisConfig := cfg.Redis
//	workerConfig := cfg.Workers
//
//	// Type-safe timeout access
//	timeout := workerConfig.GetTimeout("big")
//
// # Validation
//
// Configuration validation ensures:
//   - Required fields are present
//   - Port numbers are in valid range (1-65535)
//   - Time durations are parseable
//   - Enum values are from allowed set
//   - Numeric constraints are met
//
// Validation errors include helpful messages and suggestions for fixing issues.
package config

import (
	"time"
)

// FluxibriConfig represents the complete application configuration structure.
// This provides type-safe access to all configuration options while maintaining
// backward compatibility with existing string-based access patterns.
type FluxibriConfig struct {
	Core        CoreConfig        `mapstructure:"core" validate:"required"`
	Redis       RedisConfig       `mapstructure:"redis" validate:"required"`
	Workers     WorkerConfig      `mapstructure:"workers" validate:"required"`
	Models      ModelConfig       `mapstructure:"models" validate:"required"`
	WebResearch WebResearchConfig `mapstructure:"webresearch"`
	Backends    []BackendConfig   `mapstructure:"backends"`
	Features    FeatureConfig     `mapstructure:"features"`
	Build       BuildConfig       `mapstructure:"build"`
	HealthCheck HealthCheckConfig `mapstructure:"healthcheck"`
}

// CoreConfig contains fundamental application settings
type CoreConfig struct {
	Environment  string `mapstructure:"environment" validate:"required,oneof=development staging production" env:"FLUXIBRI_ENV" env-default:"development"`
	LogLevel     string `mapstructure:"log_level" validate:"required,oneof=debug info warn error" env:"LOG_LEVEL" env-default:"info"`
	Debug        bool   `mapstructure:"debug" env:"FLUXIBRI_DEBUG"`
	DocRoot      string `mapstructure:"doc_root" validate:"required" env:"DOCS_ROOT" env-default:"docs"`
	ContextStore string `mapstructure:"context_store" validate:"required,oneof=warp redis memvid" env:"CTX_STORE" env-default:"warp"`
}

// RedisConfig contains Redis-specific configuration
type RedisConfig struct {
	Host          string        `mapstructure:"host" validate:"required" env:"REDIS_HOST" env-default:"localhost"`
	Port          int           `mapstructure:"port" validate:"min=1,max=65535" env:"REDIS_PORT" env-default:"6379"`
	Password      string        `mapstructure:"password" env:"REDIS_PASSWORD"`
	Database      int           `mapstructure:"database" env:"REDIS_DB"`
	PoolSize      int           `mapstructure:"pool_size" validate:"min=1" env:"REDIS_POOL_SIZE" env-default:"100"`
	PoolTimeout   time.Duration `mapstructure:"pool_timeout" env:"REDIS_POOL_TIMEOUT_MS"`
	URL           string        `mapstructure:"url" env:"REDIS_URL"`
	ContainerName string        `mapstructure:"container_name" env:"REDIS_CONTAINER_NAME"`
}

// WorkerConfig contains worker tier configuration
type WorkerConfig struct {
	Threads   int              `mapstructure:"threads" validate:"min=1" env:"WORKER_THREADS" env-default:"4"`
	Micro     WorkerTierConfig `mapstructure:"micro"`
	Small     WorkerTierConfig `mapstructure:"small"`
	Big       WorkerTierConfig `mapstructure:"big"`
	Voice     WorkerTierConfig `mapstructure:"voice"`
	JobQueues JobQueueConfig   `mapstructure:"job_queues"`
	Timeouts  TimeoutConfig    `mapstructure:"timeouts"`
}

// WorkerTierConfig contains configuration for a specific worker tier
type WorkerTierConfig struct {
	Enabled    bool          `mapstructure:"enabled"`
	Backend    string        `mapstructure:"backend" env:"WORKER_MICRO_BACKEND,WORKER_SMALL_BACKEND,WORKER_BIG_BACKEND"`
	MaxRetries int           `mapstructure:"max_retries" validate:"min=0" env:"WORKER_MAX_RETRIES"`
	IdleExit   time.Duration `mapstructure:"idle_exit" env:"WORKER_IDLE_EXIT_SEC"`
}

// JobQueueConfig contains job queue naming configuration
type JobQueueConfig struct {
	Micro      string `mapstructure:"micro" validate:"required" env:"JOB_QUEUE_MICRO" env-default:"jobs.micro"`
	Small      string `mapstructure:"small" validate:"required" env:"JOB_QUEUE_SMALL" env-default:"jobs.small"`
	Big        string `mapstructure:"big" validate:"required" env:"JOB_QUEUE_BIG" env-default:"jobs.big"`
	Voice      string `mapstructure:"voice" validate:"required" env:"JOB_QUEUE_VOICE" env-default:"jobs.voice"`
	DeadLetter string `mapstructure:"dead_letter" env:"JOB_DEAD_STREAM"`
}

// TimeoutConfig contains timeout settings for different worker tiers
type TimeoutConfig struct {
	Default time.Duration `mapstructure:"default" env:"JOB_TIMEOUT_SEC" env-default:"180s"`
	Micro   time.Duration `mapstructure:"micro" env:"JOB_TIMEOUT_MICRO"`
	Small   time.Duration `mapstructure:"small" env:"JOB_TIMEOUT_SMALL"`
	Big     time.Duration `mapstructure:"big" env:"JOB_TIMEOUT_BIG"`
}

// HealthCheckConfig contains health check retry and timeout settings
type HealthCheckConfig struct {
	MaxRetries    int           `mapstructure:"max_retries" validate:"min=1" env:"HEALTH_CHECK_MAX_RETRIES" env-default:"5"`
	RetryDelay    time.Duration `mapstructure:"retry_delay" env:"HEALTH_CHECK_RETRY_DELAY" env-default:"3s"`
	Timeout       time.Duration `mapstructure:"timeout" env:"HEALTH_CHECK_TIMEOUT" env-default:"5s"`
	SkipTLSVerify bool          `mapstructure:"skip_tls_verify" env:"GRPC_SKIP_VERIFY"`
}

// ModelConfig contains model-related configuration
type ModelConfig struct {
	Cache        ModelCacheConfig      `mapstructure:"cache" validate:"required"`
	Paths        ModelPathConfig       `mapstructure:"paths"`
	Repositories ModelRepositoryConfig `mapstructure:"repositories"`
	LLM          LLMConfig             `mapstructure:"llm"`
	ONNX         ONNXConfig            `mapstructure:"onnx"`
	Latent       LatentConfig          `mapstructure:"latent"`
}

// ModelCacheConfig contains model caching configuration
type ModelCacheConfig struct {
	Directory string `mapstructure:"directory" validate:"required" env:"MODEL_CACHE" env-default:"/home/matthias/fluxibri-models"`
	Server    string `mapstructure:"server" env:"MODEL_CACHE_SERVER"`
	Registry  string `mapstructure:"registry" env:"MODEL_REGISTRY"`
}

// ModelPathConfig contains model file path configuration
type ModelPathConfig struct {
	Micro         string `mapstructure:"micro" env:"MICRO_MODEL_PATH"`
	Small         string `mapstructure:"small" env:"SMALL_MODEL_PATH"`
	Big           string `mapstructure:"big" env:"BIG_MODEL_PATH"`
	LLAMA31       string `mapstructure:"llama31" env:"LLAMA31_MODEL_PATH"`
	QWEN25        string `mapstructure:"qwen25" env:"QWEN25_MODEL_PATH"`
	QWEN25Coder   string `mapstructure:"qwen25_coder" env:"CODER_MODEL_PATH"`
	DeepSeekCoder string `mapstructure:"deepseek_coder" env:"CODER_ALT_MODEL_PATH"`
	GEMMA2        string `mapstructure:"gemma2" env:"GEMMA2_MODEL_PATH"`
	ONNX          string `mapstructure:"onnx" env:"ONNX_MODEL_PATH"`
	Latent        string `mapstructure:"latent" env:"LATENT_MODEL_PATH"`
	Decode        string `mapstructure:"decode" env:"LATENT_DECODE_MODEL_PATH"`
}

// ModelRepositoryConfig contains model repository configuration
type ModelRepositoryConfig struct {
	Micro         string            `mapstructure:"micro" env:"MICRO_MODEL_REPO"`
	Small         string            `mapstructure:"small" env:"SMALL_MODEL_REPO"`
	Big           string            `mapstructure:"big" env:"BIG_MODEL_REPO"`
	LLAMA31       string            `mapstructure:"llama31" env:"LLAMA31_MODEL_REPO"`
	QWEN25        string            `mapstructure:"qwen25" env:"QWEN25_MODEL_REPO"`
	QWEN25Coder   string            `mapstructure:"qwen25_coder" env:"CODER_MODEL_REPO"`
	DeepSeekCoder string            `mapstructure:"deepseek_coder" env:"CODER_ALT_MODEL_REPO"`
	GEMMA2        string            `mapstructure:"gemma2" env:"GEMMA2_MODEL_REPO"`
	ONNX          string            `mapstructure:"onnx" env:"ONNX_MODEL_REPO"`
	Latent        string            `mapstructure:"latent" env:"LATENT_MODEL_REPO"`
	HuggingFace   HuggingFaceConfig `mapstructure:"huggingface"`
}

// HuggingFaceConfig contains Hugging Face token configuration
type HuggingFaceConfig struct {
	Token string `mapstructure:"token" env:"HF_TOKEN,HUGGINGFACE_TOKEN"`
}

// LLMConfig contains LLM service configuration
type LLMConfig struct {
	DefaultMaxTokens int      `mapstructure:"default_max_tokens" validate:"min=1" env:"LLM_DEFAULT_MAX_TOKENS"`
	ServerEndpoint   string   `mapstructure:"server_endpoint" env:"LLAMA_SERVER_ENDPOINT"`
	VLLMEndpoint     string   `mapstructure:"vllm_endpoint" env:"VLLM_ENDPOINT"`
	Backend          string   `mapstructure:"backend" env:"FLUXIBRI_BACKEND"`
	LocalAIEndpoint  string   `mapstructure:"localai_endpoint" env:"LOCALAI_ENDPOINT"`
	LocalAIModel     string   `mapstructure:"localai_model" env:"LOCALAI_MODEL"`
	LocalAIAPIKey    string   `mapstructure:"localai_api_key" env:"LOCALAI_API_KEY"`
	LocalAIStartup   string   `mapstructure:"localai_startup_model" env:"LOCALAI_STARTUP_MODEL"`
	OllamaEndpoint   string   `mapstructure:"ollama_endpoint" env:"OLLAMA_ENDPOINT"`
	OllamaAPIKey     string   `mapstructure:"ollama_api_key" env:"OLLAMA_API_KEY"`
	OllamaModelList  string   `mapstructure:"ollama_models" env:"OLLAMA_MODELS"`
	StopSequences    []string `mapstructure:"stop_sequences" env:"STREAM_STOP_SEQUENCES"`
}

// ONNXConfig contains ONNX model configuration
type ONNXConfig struct {
	ModelPath     string `mapstructure:"model_path" env:"ONNX_MODEL_PATH"`
	ExportEnabled bool   `mapstructure:"export_enabled" env:"LATENT_MODEL_EXPORT_ENABLED"`
}

// LatentConfig contains latent reasoning model configuration
type LatentConfig struct {
	Enabled            bool     `mapstructure:"enabled" env:"LATENT_REASONER_ENABLED"`
	ReasoningEnable    string   `mapstructure:"reasoning_enable" env:"LATENT_REASONING_ENABLE"`
	Address            string   `mapstructure:"address" env:"LATENT_REASONER_ADDR"`
	Endpoint           string   `mapstructure:"endpoint" env:"LATENT_REASONER_ENDPOINT"`
	ConfidenceAccept   float64  `mapstructure:"confidence_accept" validate:"min=0,max=1" env:"LATENT_CONFIDENCE_ACCEPT"`
	ReasoningThreshold float64  `mapstructure:"reasoning_threshold" validate:"min=0,max=1" env:"LATENT_REASONING_THRESHOLD"`
	MinDocs            int      `mapstructure:"min_docs" validate:"min=0" env:"LATENT_REASONING_MIN_DOCS"`
	Modes              []string `mapstructure:"modes" env:"LATENT_REASONER_MODES"`
}

// WebResearchConfig contains web research service configuration
type WebResearchConfig struct {
	Enabled            bool              `mapstructure:"enabled" env:"WEB_RESEARCH_ENABLED" env-default:"true"`
	ProviderPriority   []string          `mapstructure:"provider_priority" env:"WEB_RESEARCH_PROVIDER_PRIORITY" env-default:"searxng,brave"`
	CacheTTL           time.Duration     `mapstructure:"cache_ttl" env:"WEB_RESEARCH_CACHE_TTL" env-default:"5m"`
	MaxParallelFetches int               `mapstructure:"max_parallel_fetches" validate:"min=1" env:"WEB_RESEARCH_MAX_PARALLEL_FETCHES" env-default:"3"`
	MaxSnippets        int               `mapstructure:"max_snippets" validate:"min=1" env:"WEB_RESEARCH_MAX_SNIPPETS" env-default:"6"`
	UserAgent          string            `mapstructure:"user_agent" env:"WEB_RESEARCH_USER_AGENT" env-default:"FluxibriWebResearch/1.0"`
	Brave              BraveConfig       `mapstructure:"brave"`
	SearxNG            SearxNGConfig     `mapstructure:"searxng"`
	Local              LocalSearchConfig `mapstructure:"local"`
}

// BraveConfig contains Brave Search API configuration
type BraveConfig struct {
	APIKey    string `mapstructure:"api_key" env:"BRAVE_API_KEY"`
	Endpoint  string `mapstructure:"endpoint" env:"BRAVE_ENDPOINT"`
	Freshness string `mapstructure:"freshness" env:"BRAVE_FRESHNESS_DEFAULT"`
	Language  string `mapstructure:"language" env:"BRAVE_DEFAULT_LANGUAGE"`
	Country   string `mapstructure:"country" env:"BRAVE_DEFAULT_COUNTRY"`
}

// SearxNGConfig contains SearxNG configuration
type SearxNGConfig struct {
	Endpoint  string   `mapstructure:"endpoint" env:"SEARXNG_ENDPOINT"`
	APIKey    string   `mapstructure:"api_key" env:"SEARXNG_API_KEY"`
	Fallbacks []string `mapstructure:"fallbacks" env:"SEARXNG_FALLBACKS"`
	Discover  bool     `mapstructure:"discover" env:"SEARXNG_DISCOVER"`
}

// LocalSearchConfig contains local search endpoint configuration
type LocalSearchConfig struct {
	Enabled bool `mapstructure:"enabled" env:"WEB_RESEARCH_LOCAL"`
	Port    int  `mapstructure:"port" validate:"min=1,max=65535" env:"SEARCH_ENDPOINT_PORT"`
}

// WebResearchOptions contains web research options derived from configuration
type WebResearchOptions struct {
	UserAgent             string
	CacheTTL              time.Duration
	MaxParallelFetches    int
	MaxSnippetsPerRequest int
	BraveEndpoint         string
	BraveAPIKey           string
	SearxEndpoint         string
	SearxAPIKey           string
	DomainAllowlist       []string
	DomainDenylist        []string
	EnablePIIFilter       bool
	EnableModeration      bool
	RerankProvider        string
	RerankEndpoint        string
	SearxFallbacks        []string
	AllowRobotsBypass     bool
	FreshnessDefault      string
	DefaultLang           string
	DefaultCountry        string
}

// BackendConfig represents a single inference backend configuration
type BackendConfig struct {
	Name                   string   `mapstructure:"name" yaml:"name" validate:"required"`
	Type                   string   `mapstructure:"type" yaml:"type" validate:"required"`
	Endpoint               string   `mapstructure:"endpoint" yaml:"endpoint" validate:"required"`
	JobQueue               string   `mapstructure:"job_queue" yaml:"job_queue"`
	Hardware               string   `mapstructure:"hardware" yaml:"hardware"`
	EnergyProfile          string   `mapstructure:"energy_profile" yaml:"energy_profile"`
	SupportedArchitectures []string `mapstructure:"supported_architectures" yaml:"supported_architectures"`
	Models                 []string `mapstructure:"models" yaml:"models"`
}

// FeatureConfig contains feature flag configuration
type FeatureConfig struct {
	BackendSelector  FeatureFlag `mapstructure:"backend_selector"`
	LatentReasoning  FeatureFlag `mapstructure:"latent_reasoning"`
	WebResearch      FeatureFlag `mapstructure:"web_research"`
	VoiceWebRTC      FeatureFlag `mapstructure:"voice_webrtc"`
	EnergyManagement FeatureFlag `mapstructure:"energy_management"`
}

// FeatureFlag represents a feature toggle with optional metadata
type FeatureFlag struct {
	Enabled     bool   `mapstructure:"enabled"`
	Description string `mapstructure:"description"`
	Owner       string `mapstructure:"owner"`
}

// BuildConfig contains build-time configuration
type BuildConfig struct {
	MakeJobs                int `mapstructure:"make_jobs" env:"MAKE_JOBS"`
	CMakeBuildParallelLevel int `mapstructure:"cmake_build_parallel_level" env:"CMAKE_BUILD_PARALLEL_LEVEL"`
}

// ConfigMetadata contains metadata about the configuration
type ConfigMetadata struct {
	Version     string    `json:"version"`
	LoadedAt    time.Time `json:"loaded_at"`
	Sources     []string  `json:"sources"`     // Files and sources used
	Environment string    `json:"environment"` // development, staging, production
	Validated   bool      `json:"validated"`   // Whether validation passed
}

// ValidationError represents a configuration validation error
type ValidationError struct {
	Field      string `json:"field"`
	Value      any    `json:"value"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

// ValidationResult contains the result of configuration validation
type ValidationResult struct {
	Valid    bool              `json:"valid"`
	Errors   []ValidationError `json:"errors,omitempty"`
	Warnings []ValidationError `json:"warnings,omitempty"`
}

// Helper functions for type conversion and validation

// String returns the string representation of a feature flag
func (f FeatureFlag) String() string {
	if f.Enabled {
		return "enabled"
	}
	return "disabled"
}

// IsEnabled returns true if the feature flag is enabled
func (f FeatureFlag) IsEnabled() bool {
	return f.Enabled
}

// GetTimeout returns the timeout for the specified worker tier
func (w WorkerConfig) GetTimeout(tier string) time.Duration {
	switch tier {
	case "micro":
		if w.Timeouts.Micro > 0 {
			return w.Timeouts.Micro
		}
		return w.Timeouts.Default
	case "small":
		if w.Timeouts.Small > 0 {
			return w.Timeouts.Small
		}
		return w.Timeouts.Default
	case "big":
		if w.Timeouts.Big > 0 {
			return w.Timeouts.Big
		}
		return w.Timeouts.Default
	default:
		return w.Timeouts.Default
	}
}

// GetJobQueue returns the job queue name for the specified tier
func (w WorkerConfig) GetJobQueue(tier string) string {
	switch tier {
	case "micro":
		return w.JobQueues.Micro
	case "small":
		return w.JobQueues.Small
	case "big":
		return w.JobQueues.Big
	case "voice":
		return w.JobQueues.Voice
	default:
		return ""
	}
}
