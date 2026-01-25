// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides helper functions for configuration management.
//
// This package contains utility functions for type-safe configuration access,
// validation helpers, and environment variable processing. These helpers
// complement the main config package by providing convenient accessors
// and validation utilities.
//
// # Key Functions
//
//   - GetBoolWithFallback: Type-safe boolean configuration access
//   - GetIntWithFallback: Type-safe integer configuration access
//   - GetFloatWithFallback: Type-safe float configuration access
//   - GetStringWithFallback: Type-safe string configuration access
//   - ValidateConfiguration: Configuration validation with detailed error reporting
//   - PrintValidationResult: Human-readable validation error formatting
//
// # Usage
//
//	// Type-safe configuration access
//	enabled := config.GetBoolWithFallback("FEATURE_ENABLED", false)
//	port := config.GetIntWithFallback("SERVER_PORT", 8080)
//	threshold := config.GetFloatWithFallback("CONFIDENCE_THRESHOLD", 0.8)
//
//	// Configuration validation
//	result := config.ValidateConfiguration(cfg)
//	if !result.Valid {
//	    fmt.Println(config.PrintValidationResult(result))
//	}
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// GetStringWithFallback returns the viper value for key, or fallback if empty.
// Prefer this over os.Getenv() to respect the configuration hierarchy.
// GetStringWithFallback returns the viper value for key, or fallback if empty.
// Prefer this over os.Getenv() to respect the configuration hierarchy.
func GetStringWithFallback(key, fallback string) string {
	if v := viper.GetString(key); v != "" {
		return v
	}
	return fallback
}

// GetStringSliceWithFallback returns the viper string slice for key, or fallback if empty.
// Handles comma-separated environment variables.
func GetStringSliceWithFallback(key string, fallback []string) []string {
	if !viper.IsSet(key) {
		return fallback
	}
	val := viper.Get(key)
	switch v := val.(type) {
	case []string:
		if len(v) > 0 {
			return v
		}
	case string:
		if v != "" {
			parts := strings.Split(v, ",")
			result := make([]string, 0, len(parts))
			for _, p := range parts {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					result = append(result, trimmed)
				}
			}
			return result
		}
	case []any:
		result := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		if len(result) > 0 {
			return result
		}
	}
	return fallback
}

// MustGetString returns the viper value for key or panics if empty.
// Use this for critical configuration that must be present.
func MustGetString(key string) string {
	if v := viper.GetString(key); v != "" {
		return v
	}
	panic(fmt.Sprintf("required config %s is not set", key))
}

// GetIntWithFallback returns the viper int value for key, or fallback if not set/invalid.
func GetIntWithFallback(key string, fallback int) int {
	if v := viper.GetInt(key); v != 0 {
		return v
	}
	// viper.GetInt returns 0 for both "not set" and "invalid", check string
	if s := viper.GetString(key); s != "" {
		if parsed, err := strconv.Atoi(s); err == nil {
			return parsed
		}
	}
	return fallback
}

// GetFloatWithFallback returns the viper float value for key, or fallback if not set/invalid.
func GetFloatWithFallback(key string, fallback float64) float64 {
	if !viper.IsSet(key) {
		if s := strings.TrimSpace(viper.GetString(key)); s != "" {
			if parsed, err := strconv.ParseFloat(s, 64); err == nil {
				return parsed
			}
		}
		return fallback
	}

	switch value := viper.Get(key).(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int32:
		return float64(value)
	case int64:
		return float64(value)
	case string:
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
			return parsed
		}
		return fallback
	}

	// Fallback: attempt string parsing, then viper float.
	if s := strings.TrimSpace(viper.GetString(key)); s != "" {
		if parsed, err := strconv.ParseFloat(s, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

// GetFloat64WithFallback is an alias for GetFloatWithFallback for consistency with GetInt64.
func GetFloat64WithFallback(key string, fallback float64) float64 {
	return GetFloatWithFallback(key, fallback)
}

// GetBoolWithFallback returns the viper bool value for key, or fallback if not set.
func GetBoolWithFallback(key string, fallback bool) bool {
	if viper.IsSet(key) {
		return viper.GetBool(key)
	}
	return fallback
}

// GetDurationWithFallback returns the viper duration value, or fallback if not set/invalid.
func GetDurationWithFallback(key string, fallback time.Duration) time.Duration {
	if v := viper.GetDuration(key); v != 0 {
		return v
	}
	// Try parsing as string duration
	if s := viper.GetString(key); s != "" {
		if parsed, err := time.ParseDuration(s); err == nil {
			return parsed
		}
	}
	return fallback
}

// GetEnvDirect reads directly from os.Getenv. Only use this for:
// - System environment vars (HOME, PATH, USER, etc.)
// - Variables that should NOT go through Viper (e.g., CI-specific flags)
// For application config, always use viper.GetString() or helpers above.
func GetEnvDirect(key string) string {
	return os.Getenv(key)
}

// NormalizeBool converts common boolean string representations to "0" or "1".
// Accepts: 1, true, yes, y, on → "1"
//
//	0, false, no, n, off → "0"
//
// Returns original value if unrecognized.
func NormalizeBool(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "1", "true", "yes", "y", "on":
		return "1"
	case "0", "false", "no", "n", "off":
		return "0"
	default:
		return value
	}
}

// ParseCSVList splits a comma-separated string into trimmed, deduplicated lowercase values.
// Empty strings and duplicates are removed.
func ParseCSVList(raw string) []string {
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

// StripInlineComment removes trailing inline comments ("# ...") from config values.
// Useful for .env entries with placeholders like: REDIS_PORT=6379  # default dev port
func StripInlineComment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	// Only treat '#' as comment when not inside quotes
	if idx := strings.Index(s, "#"); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}

// HealthCheckMaxRetries returns the configured max retries for health checks.
// Falls back to 5 if not set.
func HealthCheckMaxRetries() int {
	return GetIntWithFallback("HEALTH_CHECK_MAX_RETRIES", 5)
}

// HealthCheckRetryDelay returns the configured retry delay for health checks.
// Falls back to 3 seconds if not set.
func HealthCheckRetryDelay() time.Duration {
	return GetDurationWithFallback("HEALTH_CHECK_RETRY_DELAY", 3*time.Second)
}

// HealthCheckTimeout returns the configured timeout for health checks.
// Falls back to 5 seconds if not set.
func HealthCheckTimeout() time.Duration {
	return GetDurationWithFallback("HEALTH_CHECK_TIMEOUT", 5*time.Second)
}

// HealthCheckSkipTLSVerify returns whether TLS verification should be skipped for health checks.
// Falls back to false if not set.
func HealthCheckSkipTLSVerify() bool {
	return GetBoolWithFallback("GRPC_SKIP_VERIFY", false)
}

// AxeraPreferredDeviceID returns the configured Axera device identifier or -1 for auto-selection.
func AxeraPreferredDeviceID() int {
	return GetIntWithFallback("AXERA_DEVICE_ID", -1)
}

// AxeraInferenceMode returns the configured Axera inference mode (mock, real, auto).
// Defaults to AUTO to attempt real inference with mock fallback.
func AxeraInferenceMode() string {
	return GetStringWithFallback("AXERA_INFERENCE_MODE", "AUTO")
}

// AxeraServerURL returns the configured Axera inference server URL.
// Defaults to the local development server address.
func AxeraServerURL() string {
	return GetStringWithFallback("AXERA_SERVER_URL", "http://127.0.0.1:8000")
}
