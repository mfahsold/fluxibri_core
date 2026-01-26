// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides type-safe configuration accessors with caching.
//
// This package offers thread-safe, cached access to structured configuration
// values, providing convenient methods to access configuration settings without
// repeatedly parsing environment variables or configuration files. The accessors
// provide a clean API for configuration access throughout the application.
//
// # Key Features
//
//   - Thread-safe configuration access with read/write locking
//   - Cached configuration values for performance
//   - Type-safe accessors for all configuration sections
//   - Global singleton instance for easy migration
//   - Automatic configuration reloading capabilities
//
// # Configuration Sections
//
// The accessors provide organized access to all configuration areas:
//   - Core: Environment, logging, debug settings
//   - Redis: Connection, pooling, and authentication
//   - Workers: Job queues, timeouts, and tier configurations
//   - Models: Paths, repositories, and LLM settings
//   - Web Research: Search providers and caching
//   - Latent: Reasoning model configuration
//   - Features: Feature flags and experimental options
//   - Health Check: Monitoring and validation settings
//
// # Usage
//
//	// Get global configuration accessors
//	accessors := config.GetConfigAccessors()
//
//	// Access configuration values
//	redisHost := accessors.RedisHost()
//	timeout := accessors.GetTimeout("big")
//	enabled := accessors.IsWebResearchEnabled()
//
//	// Get complete configuration structure
//	cfg := accessors.GetConfig()
//
// # Thread Safety
//
// All accessor methods are thread-safe using read/write mutexes.
// Multiple goroutines can safely read configuration values simultaneously,
// while write operations (configuration reloading) are serialized.
//
// # Performance
//
// Configuration values are cached after initial load, eliminating
// repeated environment variable lookups and string parsing operations.
package config

import (
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// ConfigAccessors provides type-safe access to configuration with caching
type ConfigAccessors struct {
	cfg      *FluxibriConfig
	mu       sync.RWMutex
	lastLoad time.Time
}

// Global instance for easy migration
var globalAccessors *ConfigAccessors
var globalAccessorsOnce sync.Once

// GetConfigAccessors returns the global configuration accessors instance with thread-safe singleton initialization.
//
// This function implements the singleton pattern to ensure only one configuration accessors
// instance exists throughout the application lifecycle. The instance is lazily initialized
// on first access and reused thereafter.
//
// Returns:
//   - *ConfigAccessors: Global configuration accessors instance
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	redisHost := accessors.RedisHost()
func GetConfigAccessors() *ConfigAccessors {
	globalAccessorsOnce.Do(func() {
		cfg, err := LoadStructured()
		if err != nil {
			logging.Logger.Sugar().Fatal("Failed to load structured configuration:", err)
		}
		globalAccessors = &ConfigAccessors{
			cfg:      cfg,
			lastLoad: time.Now(),
		}
	})
	return globalAccessors
}

// GetConfig returns the current structured configuration with thread-safe access.
//
// Returns:
//   - *FluxibriConfig: Complete configuration structure containing all settings
//
// Example:
//
//	accessors := GetConfigAccessors()
//	cfg := accessors.GetConfig()
//	fmt.Printf("Redis host: %s\n", cfg.Redis.Host)
func (ca *ConfigAccessors) GetConfig() *FluxibriConfig {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg
}

// Environment returns the current application environment (development, production, etc.).
//
// Returns:
//   - string: Current environment name
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	if accessors.Environment() == "production" {
//	    // Production-specific logic
//	}
func (ca *ConfigAccessors) Environment() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Core.Environment
}

// LogLevel returns the current logging verbosity level.
//
// Returns:
//   - string: Log level (e.g., "info", "debug", "warn", "error")
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	level := accessors.LogLevel()
//	logger.SetLevel(level)
func (ca *ConfigAccessors) LogLevel() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Core.LogLevel
}

// IsDebug returns whether debug mode is enabled.
//
// Returns:
//   - bool: True if debug mode is enabled, false otherwise
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	if accessors.IsDebug() {
//	    // Enable verbose logging and additional checks
//	}
func (ca *ConfigAccessors) IsDebug() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Core.Debug
}

// DocsRoot returns the root directory path for documentation files.
//
// Returns:
//   - string: Path to the documentation root directory
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	docsPath := accessors.DocsRoot()
//	readmePath := filepath.Join(docsPath, "README.md")
func (ca *ConfigAccessors) DocsRoot() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Core.DocRoot
}

// ContextStore returns the directory path for storing context data.
//
// Returns:
//   - string: Path to the context storage directory
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	storePath := accessors.ContextStore()
//	// Use for persisting session or context data
func (ca *ConfigAccessors) ContextStore() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Core.ContextStore
}

// RedisHost returns the Redis server hostname for connection.
//
// Returns:
//   - string: Redis server hostname (default: "localhost")
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	host := accessors.RedisHost()
//	fmt.Printf("Connecting to Redis at: %s\n", host)
func (ca *ConfigAccessors) RedisHost() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Redis.Host
}

// RedisPort returns the Redis server connection port.
//
// Returns:
//   - int: Redis server port number (default: 6379)
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	redisClient := redis.NewClient(&redis.Options{
//	    Addr: fmt.Sprintf("%s:%d", accessors.RedisHost(), accessors.RedisPort()),
//	    Password: accessors.RedisPassword(),
//	})
func (ca *ConfigAccessors) RedisPort() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Redis.Port
}

// RedisPassword returns the Redis server authentication password.
//
// Returns:
//   - string: Redis server password (may be empty if no authentication required)
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	password := accessors.RedisPassword()
//	if password != "" {
//	    // Enable Redis authentication
//	}
func (ca *ConfigAccessors) RedisPassword() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Redis.Password
}

// RedisDatabase returns the Redis database index to connect to.
//
// Returns:
//   - int: Redis database number (default: 0)
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	db := accessors.RedisDatabase()
//	// Connect to specific Redis database
func (ca *ConfigAccessors) RedisDatabase() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Redis.Database
}

// RedisPoolSize returns the maximum number of connections in the Redis connection pool.
//
// Returns:
//   - int: Maximum Redis connection pool size
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	pool := redis.NewPool(func() (redis.Conn, error) {
//	    return redis.Dial("tcp", fmt.Sprintf("%s:%d", accessors.RedisHost(), accessors.RedisPort()),
//	        redis.DialDatabase(accessors.RedisDatabase()),
//	        redis.DialPassword(accessors.RedisPassword()),
//	    )
//	}, accessors.RedisPoolSize())
//	defer pool.Close()
func (ca *ConfigAccessors) RedisPoolSize() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Redis.PoolSize
}

// RedisURL returns the complete Redis connection URL string.
//
// Returns:
//   - string: Redis connection URL (e.g., "redis://localhost:6379/0")
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	opt, err := redis.ParseURL(accessors.RedisURL())
//	if err != nil {
//	    log.Fatal(err)
//	}
//	rdb := redis.NewClient(opt)
func (ca *ConfigAccessors) RedisURL() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Redis.URL
}

// Worker configuration accessors
// WorkerThreads returns the number of background worker threads.
//
// Returns:
//   - int: Number of worker threads for job processing
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	workerPool := NewWorkerPool(accessors.WorkerThreads())
//	// Processing jobs across multiple threads
func (ca *ConfigAccessors) WorkerThreads() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Workers.Threads
}

// JobQueueMicro returns the Redis queue name for micro-tier processing jobs.
//
// Returns:
//   - string: Queue name for light processing tasks (e.g., "fluxibri:queue:micro")
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	microQueue := accessors.JobQueueMicro()
//	// Process lightweight tasks like text analysis
func (ca *ConfigAccessors) JobQueueMicro() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Workers.JobQueues.Micro
}

// JobQueueSmall returns the Redis queue name for small-tier processing jobs.
//
// Returns:
//   - string: Queue name for small processing tasks (e.g., "fluxibri:queue:small")
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	smallQueue := accessors.JobQueueSmall()
//	// Process medium complexity tasks like basic LLM inference
func (ca *ConfigAccessors) JobQueueSmall() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Workers.JobQueues.Small
}

// JobQueueBig returns the Redis queue name for big-tier processing jobs.
//
// Returns:
//   - string: Queue name for heavy processing tasks (e.g., "fluxibri:queue:big")
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	bigQueue := accessors.JobQueueBig()
//	// Process heavy tasks like complex reasoning or large model inference
func (ca *ConfigAccessors) JobQueueBig() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Workers.JobQueues.Big
}

// JobQueueVoice returns the Redis queue name for voice processing jobs.
//
// Returns:
//   - string: Queue name for voice/audio processing tasks (e.g., "fluxibri:queue:voice")
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	voiceQueue := accessors.JobQueueVoice()
//	// Process audio transcription and voice synthesis tasks
func (ca *ConfigAccessors) JobQueueVoice() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Workers.JobQueues.Voice
}

// GetTimeout returns the timeout duration for the specified worker tier.
//
// Parameters:
//   - tier: Worker tier name ("micro", "small", "big", "voice")
//
// Returns:
//   - time.Duration: Timeout duration for the specified tier
//
// Example:
//
//	accessors := config.GetConfigAccessors()
//	timeout := accessors.GetTimeout("big")
//	fmt.Printf("Big worker timeout: %v\n", timeout)
func (ca *ConfigAccessors) GetTimeout(tier string) time.Duration {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Workers.GetTimeout(tier)
}

// Model configuration accessors
func (ca *ConfigAccessors) ModelCacheDir() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Cache.Directory
}

func (ca *ConfigAccessors) SmallModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.Small
}

func (ca *ConfigAccessors) BigModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.Big
}

func (ca *ConfigAccessors) LLAMA31ModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.LLAMA31
}

func (ca *ConfigAccessors) QWEN25ModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.QWEN25
}

func (ca *ConfigAccessors) QWEN25CoderModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.QWEN25Coder
}

func (ca *ConfigAccessors) DeepSeekCoderModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.DeepSeekCoder
}

func (ca *ConfigAccessors) GEMMA2ModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.GEMMA2
}

func (ca *ConfigAccessors) ONNXModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.ONNX
}

func (ca *ConfigAccessors) LatentModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.Latent
}

func (ca *ConfigAccessors) DecodeModelPath() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Paths.Decode
}

// LLM configuration accessors
func (ca *ConfigAccessors) DefaultMaxTokens() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.LLM.DefaultMaxTokens
}

func (ca *ConfigAccessors) LLMServerEndpoint() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.LLM.ServerEndpoint
}

func (ca *ConfigAccessors) VLLMEndpoint() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.LLM.VLLMEndpoint
}

func (ca *ConfigAccessors) LLMBackend() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.LLM.Backend
}

func (ca *ConfigAccessors) StopSequences() []string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.LLM.StopSequences
}

// Web Research configuration accessors
func (ca *ConfigAccessors) WebResearchEnabled() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.WebResearch.Enabled
}

func (ca *ConfigAccessors) WebResearchProviderPriority() []string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.WebResearch.ProviderPriority
}

func (ca *ConfigAccessors) WebResearchCacheTTL() time.Duration {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.WebResearch.CacheTTL
}

func (ca *ConfigAccessors) WebResearchMaxParallelFetches() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.WebResearch.MaxParallelFetches
}

func (ca *ConfigAccessors) WebResearchUserAgent() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.WebResearch.UserAgent
}

func (ca *ConfigAccessors) BraveAPIKey() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.WebResearch.Brave.APIKey
}

func (ca *ConfigAccessors) SearxNGEndpoint() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.WebResearch.SearxNG.Endpoint
}

// Latent configuration accessors
func (ca *ConfigAccessors) LatentReasonerEnabled() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Latent.Enabled
}

func (ca *ConfigAccessors) LatentReasonerEndpoint() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Latent.Endpoint
}

func (ca *ConfigAccessors) LatentReasonerAddr() string {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Latent.Address
}

func (ca *ConfigAccessors) LatentConfidenceAccept() float64 {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Latent.ConfidenceAccept
}

func (ca *ConfigAccessors) LatentReasoningThreshold() float64 {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Latent.ReasoningThreshold
}

func (ca *ConfigAccessors) LatentReasoningMinDocs() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Models.Latent.MinDocs
}

// Feature flag accessors
func (ca *ConfigAccessors) IsBackendSelectorEnabled() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Features.BackendSelector.Enabled
}

func (ca *ConfigAccessors) IsLatentReasoningEnabled() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Features.LatentReasoning.Enabled
}

func (ca *ConfigAccessors) IsWebResearchEnabled() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Features.WebResearch.Enabled
}

func (ca *ConfigAccessors) IsVoiceWebRTCEnabled() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Features.VoiceWebRTC.Enabled
}

func (ca *ConfigAccessors) IsEnergyManagementEnabled() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Features.EnergyManagement.Enabled
}

// Backend configuration accessors
func (ca *ConfigAccessors) GetBackends() []BackendConfig {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.Backends
}

func (ca *ConfigAccessors) GetBackendByName(name string) *BackendConfig {
	ca.mu.RLock()
	defer ca.mu.RUnlock()

	for _, backend := range ca.cfg.Backends {
		if backend.Name == name {
			return &backend
		}
	}
	return nil
}

// Health check configuration accessors
func (ca *ConfigAccessors) HealthCheckMaxRetries() int {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.HealthCheck.MaxRetries
}

func (ca *ConfigAccessors) HealthCheckRetryDelay() time.Duration {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.HealthCheck.RetryDelay
}

func (ca *ConfigAccessors) HealthCheckTimeout() time.Duration {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.HealthCheck.Timeout
}

func (ca *ConfigAccessors) HealthCheckSkipTLSVerify() bool {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.cfg.HealthCheck.SkipTLSVerify
}

// LastLoadTime returns when the configuration was last loaded
func (ca *ConfigAccessors) LastLoadTime() time.Time {
	ca.mu.RLock()
	defer ca.mu.RUnlock()
	return ca.lastLoad
}
