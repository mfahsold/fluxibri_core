// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestGetStringWithFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Viper")
	viper.Reset()
	defer viper.Reset()
	logger.SectionEnd("Setup Viper")

	logger.SectionStart("Test Fallback for Missing Key")
	// Test fallback when key not set
	testutil.AssertEqual(t, "default", GetStringWithFallback("MISSING_KEY", "default"), "fallback for missing key")
	logger.SectionEnd("Test Fallback for Missing Key")

	logger.SectionStart("Test Viper Value Precedence")
	// Test viper value takes precedence
	viper.Set("SOME_KEY", "viper-value")
	testutil.AssertEqual(t, "viper-value", GetStringWithFallback("SOME_KEY", "default"), "viper value precedence")
	logger.SectionEnd("Test Viper Value Precedence")

	logger.SectionStart("Test Empty String Fallback")
	// Test empty string returns fallback
	viper.Set("EMPTY_KEY", "")
	testutil.AssertEqual(t, "default", GetStringWithFallback("EMPTY_KEY", "default"), "empty string fallback")
	logger.Success("String with fallback functionality works correctly")
	logger.SectionEnd("Test Empty String Fallback")
}

func TestMustGetString(t *testing.T) {
	viper.Reset()
	defer viper.Reset()

	// Test panic on missing key
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic for missing key, got none")
		}
	}()
	MustGetString("REQUIRED_BUT_MISSING")
}

func TestMustGetStringSuccess(t *testing.T) {
	viper.Reset()
	defer viper.Reset()

	viper.Set("REQUIRED_KEY", "present")
	if got := MustGetString("REQUIRED_KEY"); got != "present" {
		t.Errorf("expected 'present', got %q", got)
	}
}

func TestGetIntWithFallback(t *testing.T) {
	viper.Reset()
	defer viper.Reset()

	// Test fallback when key not set
	if got := GetIntWithFallback("MISSING_INT", 42); got != 42 {
		t.Errorf("expected 42, got %d", got)
	}

	// Test viper int value
	viper.Set("INT_KEY", 100)
	if got := GetIntWithFallback("INT_KEY", 42); got != 100 {
		t.Errorf("expected 100, got %d", got)
	}

	// Test string int parsing
	viper.Set("STRING_INT", "999")
	if got := GetIntWithFallback("STRING_INT", 42); got != 999 {
		t.Errorf("expected 999, got %d", got)
	}

	// Test invalid string returns fallback
	viper.Set("INVALID_INT", "not-a-number")
	if got := GetIntWithFallback("INVALID_INT", 42); got != 42 {
		t.Errorf("expected fallback 42 for invalid int, got %d", got)
	}
}

func TestGetFloatWithFallback(t *testing.T) {
	viper.Reset()
	defer viper.Reset()

	// Fallback when key not set
	if got := GetFloatWithFallback("MISSING_FLOAT", 1.25); got != 1.25 {
		t.Errorf("expected fallback 1.25, got %.2f", got)
	}

	// Numeric value
	viper.Set("FLOAT_KEY", 3.5)
	if got := GetFloatWithFallback("FLOAT_KEY", 1.0); got != 3.5 {
		t.Errorf("expected 3.5, got %.2f", got)
	}

	// String value
	viper.Set("FLOAT_STRING", "2.75")
	if got := GetFloatWithFallback("FLOAT_STRING", 1.0); got != 2.75 {
		t.Errorf("expected 2.75, got %.2f", got)
	}

	// Invalid value returns fallback
	viper.Set("FLOAT_INVALID", "not-a-float")
	if got := GetFloatWithFallback("FLOAT_INVALID", 0.5); got != 0.5 {
		t.Errorf("expected fallback 0.5 for invalid float, got %.2f", got)
	}
}

func TestGetBoolWithFallback(t *testing.T) {
	viper.Reset()
	defer viper.Reset()

	// Test fallback when key not set
	if got := GetBoolWithFallback("MISSING_BOOL", true); !got {
		t.Error("expected true fallback, got false")
	}

	// Test viper bool value
	viper.Set("BOOL_KEY", false)
	if got := GetBoolWithFallback("BOOL_KEY", true); got {
		t.Error("expected false from viper, got true")
	}

	// Test string bool parsing
	viper.Set("STRING_BOOL", "true")
	if got := GetBoolWithFallback("STRING_BOOL", false); !got {
		t.Error("expected true from string 'true', got false")
	}
}

func TestGetDurationWithFallback(t *testing.T) {
	viper.Reset()
	defer viper.Reset()

	fallback := 5 * time.Second

	// Test fallback when key not set
	if got := GetDurationWithFallback("MISSING_DURATION", fallback); got != fallback {
		t.Errorf("expected %v, got %v", fallback, got)
	}

	// Test viper duration value
	viper.Set("DURATION_KEY", 10*time.Second)
	if got := GetDurationWithFallback("DURATION_KEY", fallback); got != 10*time.Second {
		t.Errorf("expected 10s, got %v", got)
	}

	// Test string duration parsing
	viper.Set("STRING_DURATION", "30s")
	if got := GetDurationWithFallback("STRING_DURATION", fallback); got != 30*time.Second {
		t.Errorf("expected 30s, got %v", got)
	}

	// Test invalid string returns fallback
	viper.Set("INVALID_DURATION", "not-a-duration")
	if got := GetDurationWithFallback("INVALID_DURATION", fallback); got != fallback {
		t.Errorf("expected fallback %v for invalid duration, got %v", fallback, got)
	}
}

func TestNormalizeBool(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"1", "1"},
		{"true", "1"},
		{"TRUE", "1"},
		{"yes", "1"},
		{"YES", "1"},
		{"y", "1"},
		{"on", "1"},
		{"ON", "1"},
		{"0", "0"},
		{"false", "0"},
		{"FALSE", "0"},
		{"no", "0"},
		{"NO", "0"},
		{"n", "0"},
		{"off", "0"},
		{"OFF", "0"},
		{"unknown", "unknown"},
		{"2", "2"},
		{"", ""},
	}

	for _, tt := range tests {
		if got := NormalizeBool(tt.input); got != tt.expected {
			t.Errorf("NormalizeBool(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

func TestParseCSVList(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"", nil},
		{"  ", nil},
		{"a", []string{"a"}},
		{"a,b,c", []string{"a", "b", "c"}},
		{"A,B,C", []string{"a", "b", "c"}},       // lowercase
		{" a , b , c ", []string{"a", "b", "c"}}, // trimmed
		{"a,a,b", []string{"a", "b"}},            // deduplicated
		{"a,,b", []string{"a", "b"}},             // empty removed
		{"redis,warp", []string{"redis", "warp"}},
	}

	for _, tt := range tests {
		got := ParseCSVList(tt.input)
		if len(got) != len(tt.expected) {
			t.Errorf("ParseCSVList(%q) length = %d, want %d", tt.input, len(got), len(tt.expected))
			continue
		}
		for i := range got {
			if got[i] != tt.expected[i] {
				t.Errorf("ParseCSVList(%q)[%d] = %q, want %q", tt.input, i, got[i], tt.expected[i])
			}
		}
	}
}

func TestStripInlineComment(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"value", "value"},
		{"value # comment", "value"},
		{"value  #  comment  ", "value"},
		{"# full comment", ""},
		{"", ""},
		{"  value  ", "value"},
		{"redis://localhost:6379 # default", "redis://localhost:6379"},
	}

	for _, tt := range tests {
		if got := StripInlineComment(tt.input); got != tt.expected {
			t.Errorf("StripInlineComment(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}
