---
title: "Configuration System"
updated: 2026-01-09
---

# Configuration System

*A well-configured hummingbird finds the best currents.*

Fluxibri's configuration system provides a robust, type-safe way to
manage application settings with comprehensive validation and excellent
developer experience.

# # Overview

The enhanced configuration system builds upon Viper with structured
types, validation, and backward compatibility. It provides:

-   **Type Safety**: Structured configuration with compile-time
    validation
-   **Comprehensive Validation**: Detailed error messages with
    actionable suggestions
-   **Backward Compatibility**: Existing string-based access patterns
    still work
-   **Environment Integration**: Proper precedence handling for multiple
    sources
-   **Developer Experience**: Auto-generated documentation and excellent
    error reporting

# # Architecture

# ## Configuration Sources (Priority Order)

1.  **Defaults** (lowest priority) - Hardcoded sensible defaults
2.  **`.env` files** - Local environment variables
3.  **`config.toml`** - Repository-specific configuration
4.  **Environment variables** (highest priority) - Runtime overrides

# ## Structured Configuration Types

The system uses strongly-typed structs with validation tags:

``` go
type FluxibriConfig struct {
    Core        CoreConfig        `mapstructure:"core"`
    Redis       RedisConfig       `mapstructure:"redis"`
    Workers     WorkerConfig      `mapstructure:"workers"`
    Models      ModelConfig       `mapstructure:"models"`
    WebResearch WebResearchConfig `mapstructure:"webresearch"`
    Backends    []BackendConfig   `mapstructure:"backends"`
    Features    FeatureConfig     `mapstructure:"features"`
}
```

# # Usage Examples

# ## Basic Configuration Loading

``` go
package main

import (
    "log"
    "github.com/mfahsold/fluxibri_core/pkg/config"
)

func main() {
    // Load structured configuration with validation
    cfg, err := config.LoadStructured()
    if err != nil {
        log.Fatalf("Configuration error: %v", err)
    }

    // Use type-safe configuration access
    log.Printf("Redis host: %s", cfg.Redis.Host)
    log.Printf("Worker threads: %d", cfg.Workers.Threads)
    log.Printf("Web research enabled: %v", cfg.WebResearch.Enabled)
}
```

# ## Configuration Validation

``` go
// Validate current configuration
result := config.ValidateConfiguration(cfg)
if !result.Valid {
    for _, err := range result.Errors {
        log.Printf("Error in %s: %s", err.Field, err.Message)
        if err.Suggestion != "" {
            log.Printf("Suggestion: %s", err.Suggestion)
        }
    }
}
```

# ## Backward Compatibility

``` go
// Old string-based access still works
redisHost := config.RedisHost() // Returns string
redisPort := config.RedisPort() // Returns int

// New structured access
cfg := config.GetConfig()
redisHost := cfg.Redis.Host     // Type-safe access
```

# # Configuration Sections

# ## Core Configuration

``` go
type CoreConfig struct {
    Environment  string `mapstructure:"environment" validate:"required,oneof=development staging production"`
    LogLevel     string `mapstructure:"log_level" validate:"required,oneof=debug info warn error"`
    Debug        bool   `mapstructure:"debug"`
    DocRoot      string `mapstructure:"doc_root" validate:"required"`
    ContextStore string `mapstructure:"context_store" validate:"required,oneof=warp redis memvid"`
}
```

**Environment Variables:** - `FLUXIBRI_ENV` - Environment
(development/staging/production) - `LOG_LEVEL` - Logging level
(debug/info/warn/error) - `FLUXIBRI_DEBUG` - Debug mode flag -
`DOCS_ROOT` - Documentation root path - `CTX_STORE` - Context store
backend (warp/redis/memvid)

# ## Redis Configuration

``` go
type RedisConfig struct {
    Host          string        `mapstructure:"host" validate:"required"`
    Port          int           `mapstructure:"port" validate:"min=1,max=65535"`
    Password      string        `mapstructure:"password"`
    Database      int           `mapstructure:"database"`
    PoolSize      int           `mapstructure:"pool_size" validate:"min=1"`
    PoolTimeout   time.Duration `mapstructure:"pool_timeout"`
    URL           string        `mapstructure:"url"`
    ContainerName string        `mapstructure:"container_name"`
}
```

**Environment Variables:** - `REDIS_HOST` - Redis server hostname -
`REDIS_PORT` - Redis server port - `REDIS_PASSWORD` - Redis
authentication password - `REDIS_DB` - Redis database number -
`REDIS_POOL_SIZE` - Connection pool size - `REDIS_POOL_TIMEOUT_MS` -
Pool timeout in milliseconds - `REDIS_URL` - Full Redis connection URL -
`REDIS_CONTAINER_NAME` - Docker container name

# ## Worker Configuration

``` go
type WorkerConfig struct {
    Threads   int              `mapstructure:"threads" validate:"min=1"`
    Micro     WorkerTierConfig `mapstructure:"micro"`
    Small     WorkerTierConfig `mapstructure:"small"`
    Big       WorkerTierConfig `mapstructure:"big"`
    Voice     WorkerTierConfig `mapstructure:"voice"`
    JobQueues JobQueueConfig   `mapstructure:"job_queues"`
    Timeouts  TimeoutConfig    `mapstructure:"timeouts"`
}
```

**Environment Variables:** - `WORKER_THREADS` - Number of worker
threads - `JOB_QUEUE_MICRO` - Micro worker job queue name -
`JOB_QUEUE_SMALL` - Small worker job queue name - `JOB_QUEUE_BIG` - Big
worker job queue name - `JOB_QUEUE_VOICE` - Voice worker job queue
name - `JOB_TIMEOUT_SEC` - Default job timeout in seconds -
`JOB_TIMEOUT_MICRO` - Micro worker timeout - `JOB_TIMEOUT_SMALL` - Small
worker timeout - `JOB_TIMEOUT_BIG` - Big worker timeout

# ## Model Configuration

``` go
type ModelConfig struct {
    Cache        ModelCacheConfig      `mapstructure:"cache" validate:"required"`
    Paths        ModelPathConfig       `mapstructure:"paths"`
    Repositories ModelRepositoryConfig `mapstructure:"repositories"`
    LLM          LLMConfig             `mapstructure:"llm"`
    ONNX         ONNXConfig            `mapstructure:"onnx"`
    Latent       LatentConfig          `mapstructure:"latent"`
}
```

**Environment Variables:** - `MODEL_CACHE` - Model cache directory -
`MODEL_CACHE_SERVER` - Model cache server URL - `MICRO_MODEL_PATH` -
Micro model file path - `SMALL_MODEL_PATH` - Small model file path -
`BIG_MODEL_PATH` - Big model file path - `LLAMA_SERVER_ENDPOINT` - LLM
server endpoint - `VLLM_ENDPOINT` - VLLM server endpoint

# ## Web Research Configuration

``` go
type WebResearchConfig struct {
    Enabled            bool              `mapstructure:"enabled"`
    ProviderPriority   []string          `mapstructure:"provider_priority"`
    CacheTTL           time.Duration     `mapstructure:"cache_ttl"`
    MaxParallelFetches int               `mapstructure:"max_parallel_fetches" validate:"min=1"`
    MaxSnippets        int               `mapstructure:"max_snippets" validate:"min=1"`
    UserAgent          string            `mapstructure:"user_agent"`
    Brave              BraveConfig       `mapstructure:"brave"`
    SearxNG            SearxNGConfig     `mapstructure:"searxng"`
    Local              LocalSearchConfig `mapstructure:"local"`
}
```

**Environment Variables:** - `WEB_RESEARCH_ENABLED` - Enable web
research feature - `WEB_RESEARCH_PROVIDER_PRIORITY` - Search provider
priority (comma-separated) - `WEB_RESEARCH_CACHE_TTL` - Cache TTL for
search results - `WEB_RESEARCH_MAX_PARALLEL_FETCHES` - Maximum parallel
search requests - `WEB_RESEARCH_MAX_SNIPPETS` - Maximum snippets per
search - `WEB_RESEARCH_USER_AGENT` - User agent for search requests -
`BRAVE_API_KEY` - Brave Search API key - `SEARXNG_ENDPOINT` - SearxNG
server endpoint

# # Validation and Error Handling

# ## Validation Features

-   **Field-level validation** with struct tags
-   **Cross-field consistency checks**
-   **Detailed error messages** with actionable suggestions
-   **Warning system** for non-critical issues

# ## Example Validation Output

``` bash
❌ Configuration has errors:
  • workers.timeouts.default: must be at least 1 second
    Suggestion: Set JOB_TIMEOUT_SEC to at least 1
  • webresearch.max_parallel_fetches: must be greater than 0
    Suggestion: Set WEB_RESEARCH_MAX_PARALLEL_FETCHES to a positive integer

⚠️  Warnings:
  • redis.container_name: empty container name may cause issues with container management
    Suggestion: Set REDIS_CONTAINER_NAME to a descriptive name
  • webresearch.provider_priority: no providers configured, web research will be unavailable
    Suggestion: Set WEB_RESEARCH_PROVIDER_PRIORITY to configure search providers
```

# # Migration Guide

# ## From String-based to Structured Access

**Old approach:**

``` go
redisHost := config.RedisHost()
timeout := config.JobTimeout()
```

**New approach:**

``` go
cfg := config.GetConfig()
redisHost := cfg.Redis.Host
timeout := cfg.Workers.Timeouts.Default
```

# ## Gradual Migration Strategy

1.  **Phase 1**: Use new structured access for new code
2.  **Phase 2**: Gradually migrate existing code sections
3.  **Phase 3**: Remove deprecated string-based functions

# # Best Practices

# ## Configuration Organization

1.  **Use structured configuration** for new features
2.  **Validate early** during application startup
3.  **Provide helpful error messages** with suggestions
4.  **Document configuration options** thoroughly
5.  **Use environment variables** for sensitive or environment-specific
    settings

# ## Development Workflow

1.  **Run configuration validation** during development
2.  **Use partial validation** for incremental testing
3.  **Test with various configuration scenarios**
4.  **Document configuration requirements** clearly

# ## Production Deployment

1.  **Validate configuration** before starting services
2.  **Use configuration encryption** for sensitive values
3.  **Monitor configuration changes** in production
4.  **Provide configuration rollback** capabilities

# # Testing

# ## Unit Testing Configuration

``` go
func TestConfigurationValidation(t *testing.T) {
    config := FluxibriConfig{
        Core: CoreConfig{
            Environment:  "development",
            LogLevel:     "info",
            DocRoot:      "/docs",
            ContextStore: "warp",
        },
        // ... other configuration
    }

    result := config.ValidateConfiguration(&config)
    if !result.Valid {
        t.Errorf("Expected valid configuration, got errors: %v", result.Errors)
    }
}
```

# ## Integration Testing

``` go
func TestConfigurationIntegration(t *testing.T) {
    // Test full configuration loading pipeline
    cfg, err := config.LoadStructured()
    require.NoError(t, err)
    assert.Equal(t, "development", cfg.Core.Environment)
}
```

# # Troubleshooting

# ## Common Issues

1.  **Validation Errors**: Check that all required fields are provided
    and have valid values
2.  **Type Mismatches**: Ensure environment variables match expected
    types
3.  **Missing Configuration**: Verify configuration file paths and
    environment setup

# ## Debug Mode

Enable debug logging to see detailed configuration loading information:

``` bash
export LOG_LEVEL=debug
export FLUXIBRI_DEBUG=true
```

# # Future Enhancements

# ## Planned Features

1.  **Configuration Hot Reloading** - Watch configuration files for
    changes
2.  **Configuration Encryption** - Encrypt sensitive values
3.  **Configuration Versioning** - Support configuration migrations
4.  **CLI Tools** - Command-line utilities for configuration management
5.  **IDE Integration** - Auto-completion and validation in development
    environments

# ## Contributing

When adding new configuration options:

1.  Add fields to the appropriate configuration struct
2.  Include validation tags and documentation comments
3.  Add environment variable mappings
4.  Update tests and examples
5.  Document the new options in this guide

# # References

-   [Viper Configuration Enhancement
    Plan](Viper_Configuration_Enhancement_Plan.md)
-   [Environment Variables Guide](../../3_reference/Environment_Variables_Complete.md)
-   [Configuration Examples](../../pkg/config/example_usage.go)
-   [Configuration Tests](../../pkg/config/types_test.go)
