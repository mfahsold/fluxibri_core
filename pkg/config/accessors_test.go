// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigAccessors(t *testing.T) {
	// Test that we can create accessors without panicking
	// First test direct structured loading to see validation errors
	viper.Reset()
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("FLUXIBRI_ENV", "development")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("DOCS_ROOT", "docs")
	t.Setenv("CTX_STORE", "warp")
	t.Setenv("REDIS_HOST", "localhost")
	t.Setenv("REDIS_PORT", "6379")
	t.Setenv("REDIS_POOL_SIZE", "10")
	t.Setenv("WORKER_THREADS", "2")
	t.Setenv("JOB_QUEUE_MICRO", "jobs.micro")
	t.Setenv("JOB_QUEUE_SMALL", "jobs.small")
	t.Setenv("JOB_QUEUE_BIG", "jobs.big")
	t.Setenv("JOB_QUEUE_VOICE", "jobs.voice")
	t.Setenv("MODEL_CACHE", "/tmp/models")
	t.Setenv("WEB_RESEARCH_MAX_PARALLEL_FETCHES", "3")
	t.Setenv("WEB_RESEARCH_PROVIDER_PRIORITY", "searxng,brave")
	t.Setenv("WEB_RESEARCH_USER_AGENT", "FluxibriTest/1.0")
	Load()

	cfg, err := LoadStructured()
	if err != nil {
		t.Fatalf("LoadStructured() failed: %v", err)
	}
	require.NotNil(t, cfg)

	// Create accessors directly with the loaded config
	accessors := &ConfigAccessors{
		cfg:      cfg,
		lastLoad: time.Now(),
	}

	// Test that we get a valid config
	require.NotNil(t, accessors.GetConfig())

	// Test core accessors
	assert.NotEmpty(t, accessors.Environment())
	assert.NotEmpty(t, accessors.LogLevel())
	assert.NotEmpty(t, accessors.DocsRoot())
	assert.NotEmpty(t, accessors.ContextStore())

	// Test Redis accessors
	assert.NotEmpty(t, accessors.RedisHost())
	assert.Greater(t, accessors.RedisPort(), 0)
	assert.GreaterOrEqual(t, accessors.RedisDatabase(), 0)
	assert.Greater(t, accessors.RedisPoolSize(), 0)

	// Test worker accessors
	assert.Greater(t, accessors.WorkerThreads(), 0)
	assert.NotEmpty(t, accessors.JobQueueMicro())
	assert.NotEmpty(t, accessors.JobQueueSmall())
	assert.NotEmpty(t, accessors.JobQueueBig())
	assert.NotEmpty(t, accessors.JobQueueVoice())

	// Test timeout accessors
	defaultTimeout := accessors.GetTimeout("default")
	assert.Greater(t, defaultTimeout, time.Duration(0))

	microTimeout := accessors.GetTimeout("micro")
	assert.Greater(t, microTimeout, time.Duration(0))

	// Test model accessors
	assert.NotEmpty(t, accessors.ModelCacheDir())

	// Test LLM accessors
	assert.Greater(t, accessors.DefaultMaxTokens(), 0)
	assert.NotEmpty(t, accessors.LLMBackend())

	// Test feature flag accessors
	backendSelector := accessors.IsBackendSelectorEnabled()
	latentReasoning := accessors.IsLatentReasoningEnabled()
	webResearch := accessors.IsWebResearchEnabled()
	voiceWebRTC := accessors.IsVoiceWebRTCEnabled()
	energyManagement := accessors.IsEnergyManagementEnabled()

	// These should all be boolean values (even if false)
	assert.IsType(t, false, backendSelector)
	assert.IsType(t, false, latentReasoning)
	assert.IsType(t, false, webResearch)
	assert.IsType(t, false, voiceWebRTC)
	assert.IsType(t, false, energyManagement)

	// Test backend accessors
	backends := accessors.GetBackends()
	assert.IsType(t, []BackendConfig{}, backends)

	// Test LastLoadTime
	lastLoad := accessors.LastLoadTime()
	assert.False(t, lastLoad.IsZero())
}

func TestConfigDebugger(t *testing.T) {
	debugger := GetConfigDebugger()
	require.NotNil(t, debugger)

	// Initially disabled
	assert.False(t, debugger.IsEnabled())

	// Enable debugging
	debugger.Enable()
	assert.True(t, debugger.IsEnabled())

	// Log some messages
	debugger.Log("info", "Test message", map[string]interface{}{
		"test": "value",
	})

	debugger.Log("error", "Error message", nil)

	// Check logs
	logs := debugger.GetLogs()
	assert.Len(t, logs, 2)

	// Clear logs
	debugger.ClearLogs()
	logs = debugger.GetLogs()
	assert.Len(t, logs, 0)

	// Disable debugging
	debugger.Disable()
	assert.False(t, debugger.IsEnabled())
}

func TestMigrationHelper(t *testing.T) {
	helper := NewMigrationHelper()
	require.NotNil(t, helper)

	// Test suggestion generation for common keys
	testCases := []struct {
		key      string
		expected string
	}{
		{"FLUXIBRI_BACKEND", "accessors.LLMBackend()"},
		{"LLAMA_SERVER_ENDPOINT", "accessors.LLMServerEndpoint()"},
		{"REDIS_HOST", "accessors.RedisHost()"},
		{"WEB_RESEARCH_ENABLED", "accessors.WebResearchEnabled()"},
		{"UNKNOWN_KEY", "accessors.Unknown_key() // NOTE: Structured accessor needed for key 'UNKNOWN_KEY'"},
	}

	for _, tc := range testCases {
		suggestion := helper.suggestStructuredAccess(tc.key)
		assert.Equal(t, tc.expected, suggestion)
	}

	// Test migration guide generation
	guide := helper.GenerateMigrationGuide()
	assert.Contains(t, guide, "Fluxibri Configuration Migration Guide")
	assert.Contains(t, guide, "Migration Patterns")
	assert.Contains(t, guide, "Benefits of Migration")
}

func TestEnhancedError(t *testing.T) {
	// Test error creation
	err := NewEnhancedError("test.field", "invalid_value", "test error message", "fix suggestion")
	require.NotNil(t, err)

	// Test error string representation
	errorStr := err.Error()
	assert.Contains(t, errorStr, "config error in test.field")
	assert.Contains(t, errorStr, "test error message")
	assert.Contains(t, errorStr, "fix suggestion")

	// Test context addition
	err.WithContext("environment", "development")
	assert.Equal(t, "development", err.Context["environment"])

	// Test that timestamp is set
	assert.False(t, err.Timestamp.IsZero())
}
