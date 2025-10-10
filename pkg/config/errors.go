// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// EnhancedConfigError provides detailed context for configuration errors
type EnhancedConfigError struct {
	Field      string                 `json:"field"`
	Value      interface{}            `json:"value"`
	Message    string                 `json:"message"`
	Suggestion string                 `json:"suggestion"`
	Context    map[string]interface{} `json:"context"`
	File       string                 `json:"file"`
	Line       int                    `json:"line"`
	Timestamp  time.Time              `json:"timestamp"`
}

// Error implements the error interface
func (e *EnhancedConfigError) Error() string {
	var parts []string
	parts = append(parts, fmt.Sprintf("config error in %s", e.Field))
	parts = append(parts, e.Message)
	if e.Suggestion != "" {
		parts = append(parts, fmt.Sprintf("Suggestion: %s", e.Suggestion))
	}
	if e.File != "" {
		parts = append(parts, fmt.Sprintf("File: %s:%d", e.File, e.Line))
	}
	return strings.Join(parts, " - ")
}

// NewEnhancedError creates a new enhanced configuration error with caller information
func NewEnhancedError(field string, value interface{}, message, suggestion string) *EnhancedConfigError {
	_, file, line, ok := runtime.Caller(1)
	if !ok {
		file = "unknown"
		line = 0
	}

	// Clean up file path
	if relPath, err := filepath.Rel(".", file); err == nil {
		file = relPath
	}

	return &EnhancedConfigError{
		Field:      field,
		Value:      value,
		Message:    message,
		Suggestion: suggestion,
		Context:    make(map[string]interface{}),
		File:       file,
		Line:       line,
		Timestamp:  time.Now(),
	}
}

// WithContext adds context information to the error
func (e *EnhancedConfigError) WithContext(key string, value interface{}) *EnhancedConfigError {
	e.Context[key] = value
	return e
}

// ConfigDebugger provides debugging capabilities for configuration issues
type ConfigDebugger struct {
	enabled bool
	logs    []DebugLogEntry
}

// DebugLogEntry represents a configuration debugging log entry
type DebugLogEntry struct {
	Timestamp time.Time              `json:"timestamp"`
	Level     string                 `json:"level"`
	Message   string                 `json:"message"`
	Context   map[string]interface{} `json:"context"`
}

// NewConfigDebugger creates a new configuration debugger
func NewConfigDebugger() *ConfigDebugger {
	return &ConfigDebugger{
		enabled: false,
		logs:    make([]DebugLogEntry, 0),
	}
}

// Enable enables configuration debugging
func (cd *ConfigDebugger) Enable() {
	cd.enabled = true
}

// Disable disables configuration debugging
func (cd *ConfigDebugger) Disable() {
	cd.enabled = false
}

// IsEnabled returns whether debugging is enabled
func (cd *ConfigDebugger) IsEnabled() bool {
	return cd.enabled
}

// Log logs a debug message
func (cd *ConfigDebugger) Log(level, message string, context map[string]interface{}) {
	if !cd.enabled {
		return
	}

	if context == nil {
		context = make(map[string]interface{})
	}

	entry := DebugLogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Message:   message,
		Context:   context,
	}

	cd.logs = append(cd.logs, entry)

	// Keep only last 1000 entries to prevent memory leaks
	if len(cd.logs) > 1000 {
		cd.logs = cd.logs[len(cd.logs)-1000:]
	}
}

// GetLogs returns the debug logs
func (cd *ConfigDebugger) GetLogs() []DebugLogEntry {
	return cd.logs
}

// ClearLogs clears the debug logs
func (cd *ConfigDebugger) ClearLogs() {
	cd.logs = cd.logs[:0]
}

// Global debugger instance
var globalDebugger = NewConfigDebugger()

// GetConfigDebugger returns the global configuration debugger
func GetConfigDebugger() *ConfigDebugger {
	return globalDebugger
}

// Debug logging functions
func DebugConfigLoad(source string, duration time.Duration) {
	GetConfigDebugger().Log("info", "Configuration loaded", map[string]interface{}{
		"source":   source,
		"duration": duration.String(),
	})
}

func DebugConfigValidation(field string, valid bool, message string) {
	level := "info"
	if !valid {
		level = "error"
	}
	GetConfigDebugger().Log(level, "Configuration validation", map[string]interface{}{
		"field":   field,
		"valid":   valid,
		"message": message,
	})
}

func DebugConfigAccess(key string, value interface{}) {
	GetConfigDebugger().Log("debug", "Configuration access", map[string]interface{}{
		"key":   key,
		"value": fmt.Sprintf("%v", value),
	})
}
