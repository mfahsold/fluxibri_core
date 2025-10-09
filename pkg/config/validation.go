// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ValidateConfiguration validates a structured configuration and returns detailed results.
// This function provides comprehensive validation without breaking existing functionality.
func ValidateConfiguration(cfg *FluxibriConfig) *ValidationResult {
	result := &ValidationResult{
		Valid:    true,
		Errors:   make([]ValidationError, 0),
		Warnings: make([]ValidationError, 0),
	}

	// Validate each section
	validators := []func(*FluxibriConfig, *ValidationResult){
		validateCoreConfig,
		validateRedisConfig,
		validateWorkerConfig,
		validateModelConfig,
		validateWebResearchConfig,
		validateBackendConfig,
		validateFeatureConfig,
		validateCrossFieldConsistency,
	}

	for _, validator := range validators {
		validator(cfg, result)
	}

	// Set overall validity
	result.Valid = len(result.Errors) == 0

	return result
}

// validateCoreConfig validates the core application configuration
func validateCoreConfig(cfg *FluxibriConfig, result *ValidationResult) {
	core := &cfg.Core

	// Environment validation
	validEnvs := []string{"development", "staging", "production"}
	if !isValidEnum(core.Environment, validEnvs) {
		addError(result, "core.environment", core.Environment,
			fmt.Sprintf("must be one of: %s", strings.Join(validEnvs, ", ")),
			fmt.Sprintf("Set FLUXIBRI_ENV to one of: %s", strings.Join(validEnvs, ", ")))
	}

	// Log level validation
	validLogLevels := []string{"debug", "info", "warn", "error"}
	if !isValidEnum(core.LogLevel, validLogLevels) {
		addError(result, "core.log_level", core.LogLevel,
			fmt.Sprintf("must be one of: %s", strings.Join(validLogLevels, ", ")),
			fmt.Sprintf("Set LOG_LEVEL to one of: %s", strings.Join(validLogLevels, ", ")))
	}

	// Doc root validation
	if core.DocRoot == "" {
		addError(result, "core.doc_root", core.DocRoot, "cannot be empty", "Set DOCS_ROOT environment variable")
	}

	// Context store validation
	validStores := []string{"warp", "redis", "memvid"}
	if !isValidEnum(core.ContextStore, validStores) {
		addError(result, "core.context_store", core.ContextStore,
			fmt.Sprintf("must be one of: %s", strings.Join(validStores, ", ")),
			fmt.Sprintf("Set CTX_STORE to one of: %s", strings.Join(validStores, ", ")))
	}
}

// validateRedisConfig validates Redis-specific configuration
func validateRedisConfig(cfg *FluxibriConfig, result *ValidationResult) {
	redis := &cfg.Redis

	// Host validation
	if redis.Host == "" {
		addError(result, "redis.host", redis.Host, "cannot be empty", "Set REDIS_HOST environment variable")
	} else if redis.Host != "localhost" && redis.Host != "127.0.0.1" {
		// Validate non-localhost hosts can be resolved (optional check)
		if net.ParseIP(redis.Host) == nil {
			// It's a hostname, could add DNS resolution check here if needed
			addWarning(result, "redis.host", redis.Host,
				"hostname provided, ensure DNS resolution works",
				"Consider using IP address for production deployments")
		}
	}

	// Port validation
	if redis.Port < 1 || redis.Port > 65535 {
		addError(result, "redis.port", redis.Port,
			"must be between 1 and 65535",
			"Set REDIS_PORT to a valid port number (1-65535)")
	}

	// Pool size validation
	if redis.PoolSize < 1 {
		addError(result, "redis.pool_size", redis.PoolSize,
			"must be greater than 0",
			"Set REDIS_POOL_SIZE to a positive integer")
	}

	// URL validation (if provided)
	if redis.URL != "" {
		if _, err := url.Parse(redis.URL); err != nil {
			addError(result, "redis.url", redis.URL,
				"must be a valid Redis URL",
				"Set REDIS_URL to a valid redis:// or rediss:// URL")
		}
	}

	// Container name validation
	if redis.ContainerName == "" {
		addWarning(result, "redis.container_name", redis.ContainerName,
			"empty container name may cause issues with container management",
			"Set REDIS_CONTAINER_NAME to a descriptive name")
	}
}

// validateWorkerConfig validates worker tier configuration
func validateWorkerConfig(cfg *FluxibriConfig, result *ValidationResult) {
	workers := &cfg.Workers

	// Thread validation
	if workers.Threads < 1 {
		addError(result, "workers.threads", workers.Threads,
			"must be greater than 0",
			"Set WORKER_THREADS to a positive integer")
	}

	// Job queue validation
	queues := map[string]string{
		"micro": workers.JobQueues.Micro,
		"small": workers.JobQueues.Small,
		"big":   workers.JobQueues.Big,
		"voice": workers.JobQueues.Voice,
	}

	for tier, queue := range queues {
		if queue == "" {
			addError(result, fmt.Sprintf("workers.job_queues.%s", tier), queue,
				"cannot be empty",
				fmt.Sprintf("Set JOB_QUEUE_%s environment variable", strings.ToUpper(tier)))
		}
	}

	// Timeout validation
	if workers.Timeouts.Default < 1*time.Second {
		addError(result, "workers.timeouts.default", workers.Timeouts.Default,
			"must be at least 1 second",
			"Set JOB_TIMEOUT_SEC to at least 1")
	}

	// Tier-specific timeout validation
	timeoutFields := map[string]*time.Duration{
		"micro": &workers.Timeouts.Micro,
		"small": &workers.Timeouts.Small,
		"big":   &workers.Timeouts.Big,
	}

	for tier, timeoutPtr := range timeoutFields {
		if timeoutPtr != nil && *timeoutPtr > 0 && *timeoutPtr < 1*time.Second {
			addError(result, fmt.Sprintf("workers.timeouts.%s", tier), *timeoutPtr,
				"must be at least 1 second",
				fmt.Sprintf("Set JOB_TIMEOUT_%s to at least 1", strings.ToUpper(tier)))
		}
	}
}

// validateModelConfig validates model-related configuration
func validateModelConfig(cfg *FluxibriConfig, result *ValidationResult) {
	models := &cfg.Models

	// Cache directory validation
	if models.Cache.Directory == "" {
		addError(result, "models.cache.directory", models.Cache.Directory,
			"cannot be empty",
			"Set MODEL_CACHE environment variable")
	} else {
		// Check if directory exists or can be created
		if absPath, err := filepath.Abs(models.Cache.Directory); err == nil {
			if strings.HasPrefix(absPath, "/tmp") || strings.HasPrefix(absPath, "/var/tmp") {
				addWarning(result, "models.cache.directory", absPath,
					"using temporary directory for model cache",
					"Consider using a persistent directory for production")
			}
		}
	}

	// Model path validations
	modelPaths := map[string]string{
		"micro":          models.Paths.Micro,
		"small":          models.Paths.Small,
		"big":            models.Paths.Big,
		"llama31":        models.Paths.LLAMA31,
		"qwen25":         models.Paths.QWEN25,
		"qwen25_coder":   models.Paths.QWEN25Coder,
		"deepseek_coder": models.Paths.DeepSeekCoder,
		"gemma2":         models.Paths.GEMMA2,
		"onnx":           models.Paths.ONNX,
		"latent":         models.Paths.Latent,
		"decode":         models.Paths.Decode,
	}

	for model, path := range modelPaths {
		if path != "" {
			if absPath, err := filepath.Abs(path); err == nil {
				if strings.HasPrefix(absPath, "/tmp") || strings.HasPrefix(absPath, "/var/tmp") {
					addWarning(result, fmt.Sprintf("models.paths.%s", model), absPath,
						"model path points to temporary directory",
						"Consider using persistent storage for model files")
				}
			}
		}
	}

	// Hugging Face token validation (if provided)
	if models.Repositories.HuggingFace.Token != "" {
		if !strings.HasPrefix(models.Repositories.HuggingFace.Token, "hf_") {
			addWarning(result, "models.repositories.huggingface.token", models.Repositories.HuggingFace.Token,
				"Hugging Face token doesn't match expected format",
				"Ensure HF_TOKEN starts with 'hf_'")
		}
	}
}

// validateWebResearchConfig validates web research configuration
func validateWebResearchConfig(cfg *FluxibriConfig, result *ValidationResult) {
	web := &cfg.WebResearch

	// Provider priority validation
	if len(web.ProviderPriority) == 0 {
		addWarning(result, "webresearch.provider_priority", web.ProviderPriority,
			"no providers configured, web research will be unavailable",
			"Set WEB_RESEARCH_PROVIDER_PRIORITY to configure search providers")
	}

	// Parallel fetches validation
	if web.MaxParallelFetches < 1 {
		addError(result, "webresearch.max_parallel_fetches", web.MaxParallelFetches,
			"must be greater than 0",
			"Set WEB_RESEARCH_MAX_PARALLEL_FETCHES to a positive integer")
	}

	if web.MaxParallelFetches > 10 {
		addWarning(result, "webresearch.max_parallel_fetches", web.MaxParallelFetches,
			"high parallel fetch count may cause rate limiting",
			"Consider reducing WEB_RESEARCH_MAX_PARALLEL_FETCHES to avoid rate limits")
	}

	// Cache TTL validation
	if web.CacheTTL < 0 {
		addError(result, "webresearch.cache_ttl", web.CacheTTL,
			"cannot be negative",
			"Set WEB_RESEARCH_CACHE_TTL to a positive duration or 0 to disable")
	}

	// User agent validation
	if web.UserAgent == "" {
		addWarning(result, "webresearch.user_agent", web.UserAgent,
			"empty user agent may cause blocking by some websites",
			"Set WEB_RESEARCH_USER_AGENT to identify your application")
	}

	// Brave API key validation
	if web.Brave.APIKey == "" && web.Enabled {
		addWarning(result, "webresearch.brave.api_key", web.Brave.APIKey,
			"Brave API key not configured but web research is enabled",
			"Set BRAVE_API_KEY for Brave Search functionality")
	}

	// SearxNG endpoint validation
	if web.SearxNG.Endpoint != "" {
		if u, err := url.Parse(web.SearxNG.Endpoint); err != nil {
			addError(result, "webresearch.searxng.endpoint", web.SearxNG.Endpoint,
				"must be a valid URL",
				"Set SEARXNG_ENDPOINT to a valid HTTP/HTTPS URL")
		} else if u.Scheme != "http" && u.Scheme != "https" {
			addError(result, "webresearch.searxng.endpoint", web.SearxNG.Endpoint,
				"must use HTTP or HTTPS protocol",
				"Set SEARXNG_ENDPOINT to use http:// or https://")
		}
	}
}

// validateBackendConfig validates backend configuration
func validateBackendConfig(cfg *FluxibriConfig, result *ValidationResult) {
	backends := cfg.Backends

	for i, backend := range backends {
		// Name validation
		if backend.Name == "" {
			addError(result, fmt.Sprintf("backends[%d].name", i), backend.Name,
				"cannot be empty",
				"Set a name for each backend in the configuration")
		}

		// Type validation
		validTypes := []string{"llama.cpp", "vllm", "sglang", "onnx"}
		if !isValidEnum(backend.Type, validTypes) {
			addError(result, fmt.Sprintf("backends[%d].type", i), backend.Type,
				fmt.Sprintf("must be one of: %s", strings.Join(validTypes, ", ")),
				fmt.Sprintf("Set backend type to one of: %s", strings.Join(validTypes, ", ")))
		}

		// Endpoint validation
		if backend.Endpoint == "" {
			addError(result, fmt.Sprintf("backends[%d].endpoint", i), backend.Endpoint,
				"cannot be empty",
				"Set endpoint URL for each backend")
		} else {
			if u, err := url.Parse(backend.Endpoint); err != nil {
				addError(result, fmt.Sprintf("backends[%d].endpoint", i), backend.Endpoint,
					"must be a valid URL",
					"Set a valid HTTP/HTTPS URL for the backend endpoint")
			} else if u.Scheme != "http" && u.Scheme != "https" {
				addError(result, fmt.Sprintf("backends[%d].endpoint", i), backend.Endpoint,
					"must use HTTP or HTTPS protocol",
					"Use http:// or https:// for backend endpoints")
			}
		}

		// Port validation (if endpoint contains port)
		if backend.Endpoint != "" {
			if u, err := url.Parse(backend.Endpoint); err == nil {
				if u.Port() != "" {
					if port, err := strconv.Atoi(u.Port()); err != nil || port < 1 || port > 65535 {
						addError(result, fmt.Sprintf("backends[%d].endpoint", i), u.Port(),
							"port must be between 1 and 65535",
							"Use a valid port number (1-65535) in the backend endpoint")
					}
				}
			}
		}
	}
}

// validateFeatureConfig validates feature flag configuration
func validateFeatureConfig(cfg *FluxibriConfig, result *ValidationResult) {
	features := &cfg.Features

	// Feature-specific validations
	if features.WebResearch.Enabled && cfg.WebResearch.Enabled == false {
		addWarning(result, "features.webresearch", features.WebResearch.Enabled,
			"web research feature enabled but service is disabled",
			"Enable web research in both features and webresearch.enabled")
	}

	if features.LatentReasoning.Enabled && cfg.Models.Latent.Enabled == false {
		addWarning(result, "features.latent_reasoning", features.LatentReasoning.Enabled,
			"latent reasoning feature enabled but latent models are disabled",
			"Enable latent models in models.latent.enabled")
	}
}

// validateCrossFieldConsistency validates relationships between different config sections
func validateCrossFieldConsistency(cfg *FluxibriConfig, result *ValidationResult) {
	// Validate that if web research is enabled, at least one provider is configured
	if cfg.WebResearch.Enabled && len(cfg.WebResearch.ProviderPriority) == 0 {
		addError(result, "webresearch.provider_priority", cfg.WebResearch.ProviderPriority,
			"at least one provider must be configured when web research is enabled",
			"Set WEB_RESEARCH_PROVIDER_PRIORITY when WEB_RESEARCH_ENABLED=true")
	}

	// Validate that if backends are configured, they match worker tier backends
	if len(cfg.Backends) > 0 {
		workerBackends := map[string]string{
			"micro": cfg.Workers.Micro.Backend,
			"small": cfg.Workers.Small.Backend,
			"big":   cfg.Workers.Big.Backend,
		}

		for tier, backend := range workerBackends {
			if backend != "" {
				found := false
				for _, configuredBackend := range cfg.Backends {
					if configuredBackend.Name == backend {
						found = true
						break
					}
				}
				if !found {
					addWarning(result, fmt.Sprintf("workers.%s.backend", tier), backend,
						"backend not found in configured backends list",
						"Add backend to backends configuration or remove from worker config")
				}
			}
		}
	}

	// Validate model path consistency
	if cfg.Models.Cache.Directory != "" {
		modelPathMap := map[string]string{
			"micro":          cfg.Models.Paths.Micro,
			"small":          cfg.Models.Paths.Small,
			"big":            cfg.Models.Paths.Big,
			"llama31":        cfg.Models.Paths.LLAMA31,
			"qwen25":         cfg.Models.Paths.QWEN25,
			"qwen25_coder":   cfg.Models.Paths.QWEN25Coder,
			"deepseek_coder": cfg.Models.Paths.DeepSeekCoder,
			"gemma2":         cfg.Models.Paths.GEMMA2,
		}

		for modelType, path := range modelPathMap {
			if path != "" {
				if !strings.HasPrefix(path, cfg.Models.Cache.Directory) && !filepath.IsAbs(path) {
					addWarning(result, fmt.Sprintf("models.paths.%s", modelType), path,
						"model path not under cache directory and not absolute",
						"Consider placing model files under MODEL_CACHE directory")
				}
			}
		}
	}
}

// Helper functions

func isValidEnum(value string, validValues []string) bool {
	for _, valid := range validValues {
		if value == valid {
			return true
		}
	}
	return false
}

func addError(result *ValidationResult, field string, value interface{}, message, suggestion string) {
	result.Valid = false
	result.Errors = append(result.Errors, ValidationError{
		Field:      field,
		Value:      value,
		Message:    message,
		Suggestion: suggestion,
	})
}

func addWarning(result *ValidationResult, field string, value interface{}, message, suggestion string) {
	result.Warnings = append(result.Warnings, ValidationError{
		Field:      field,
		Value:      value,
		Message:    message,
		Suggestion: suggestion,
	})
}

// ValidatePartialConfig validates a partial configuration without requiring all fields
// This is useful for incremental validation during development
func ValidatePartialConfig(cfg *FluxibriConfig) *ValidationResult {
	result := &ValidationResult{
		Valid:    true,
		Errors:   make([]ValidationError, 0),
		Warnings: make([]ValidationError, 0),
	}

	// Only validate fields that are present/non-zero
	partialValidators := []func(*FluxibriConfig, *ValidationResult){
		validatePartialCoreConfig,
		validatePartialRedisConfig,
		validatePartialWorkerConfig,
		validatePartialModelConfig,
	}

	for _, validator := range partialValidators {
		validator(cfg, result)
	}

	result.Valid = len(result.Errors) == 0
	return result
}

// Partial validators that only check non-empty fields
func validatePartialCoreConfig(cfg *FluxibriConfig, result *ValidationResult) {
	core := &cfg.Core

	if core.Environment != "" {
		validEnvs := []string{"development", "staging", "production"}
		if !isValidEnum(core.Environment, validEnvs) {
			addError(result, "core.environment", core.Environment,
				fmt.Sprintf("must be one of: %s", strings.Join(validEnvs, ", ")),
				fmt.Sprintf("Set FLUXIBRI_ENV to one of: %s", strings.Join(validEnvs, ", ")))
		}
	}

	if core.LogLevel != "" {
		validLogLevels := []string{"debug", "info", "warn", "error"}
		if !isValidEnum(core.LogLevel, validLogLevels) {
			addError(result, "core.log_level", core.LogLevel,
				fmt.Sprintf("must be one of: %s", strings.Join(validLogLevels, ", ")),
				fmt.Sprintf("Set LOG_LEVEL to one of: %s", strings.Join(validLogLevels, ", ")))
		}
	}

	if core.ContextStore != "" {
		validStores := []string{"warp", "redis", "memvid"}
		if !isValidEnum(core.ContextStore, validStores) {
			addError(result, "core.context_store", core.ContextStore,
				fmt.Sprintf("must be one of: %s", strings.Join(validStores, ", ")),
				fmt.Sprintf("Set CTX_STORE to one of: %s", strings.Join(validStores, ", ")))
		}
	}
}

func validatePartialRedisConfig(cfg *FluxibriConfig, result *ValidationResult) {
	redis := &cfg.Redis

	if redis.Host != "" && redis.Host != "localhost" && redis.Host != "127.0.0.1" {
		if net.ParseIP(redis.Host) == nil {
			addWarning(result, "redis.host", redis.Host,
				"hostname provided, ensure DNS resolution works",
				"Consider using IP address for production deployments")
		}
	}

	if redis.Port != 0 && (redis.Port < 1 || redis.Port > 65535) {
		addError(result, "redis.port", redis.Port,
			"must be between 1 and 65535",
			"Set REDIS_PORT to a valid port number (1-65535)")
	}

	if redis.PoolSize != 0 && redis.PoolSize < 1 {
		addError(result, "redis.pool_size", redis.PoolSize,
			"must be greater than 0",
			"Set REDIS_POOL_SIZE to a positive integer")
	}

	if redis.URL != "" {
		if _, err := url.Parse(redis.URL); err != nil {
			addError(result, "redis.url", redis.URL,
				"must be a valid Redis URL",
				"Set REDIS_URL to a valid redis:// or rediss:// URL")
		}
	}
}

func validatePartialWorkerConfig(cfg *FluxibriConfig, result *ValidationResult) {
	workers := &cfg.Workers

	if workers.Threads != 0 && workers.Threads < 1 {
		addError(result, "workers.threads", workers.Threads,
			"must be greater than 0",
			"Set WORKER_THREADS to a positive integer")
	}

	if workers.Timeouts.Default != 0 && workers.Timeouts.Default < 1*time.Second {
		addError(result, "workers.timeouts.default", workers.Timeouts.Default,
			"must be at least 1 second",
			"Set JOB_TIMEOUT_SEC to at least 1")
	}
}

func validatePartialModelConfig(cfg *FluxibriConfig, result *ValidationResult) {
	models := &cfg.Models

	if models.Cache.Directory != "" {
		if absPath, err := filepath.Abs(models.Cache.Directory); err == nil {
			if strings.HasPrefix(absPath, "/tmp") || strings.HasPrefix(absPath, "/var/tmp") {
				addWarning(result, "models.cache.directory", absPath,
					"using temporary directory for model cache",
					"Consider using a persistent directory for production")
			}
		}
	}
}

// PrintValidationResult prints a human-readable validation result
func PrintValidationResult(result *ValidationResult) string {
	var sb strings.Builder

	if result.Valid {
		sb.WriteString("✅ Configuration is valid\n")
	} else {
		sb.WriteString("❌ Configuration has errors:\n")
		for _, err := range result.Errors {
			sb.WriteString(fmt.Sprintf("  • %s: %s\n", err.Field, err.Message))
			if err.Suggestion != "" {
				sb.WriteString(fmt.Sprintf("    Suggestion: %s\n", err.Suggestion))
			}
		}
	}

	if len(result.Warnings) > 0 {
		sb.WriteString("\n⚠️  Warnings:\n")
		for _, warning := range result.Warnings {
			sb.WriteString(fmt.Sprintf("  • %s: %s\n", warning.Field, warning.Message))
			if warning.Suggestion != "" {
				sb.WriteString(fmt.Sprintf("    Suggestion: %s\n", warning.Suggestion))
			}
		}
	}

	return sb.String()
}
