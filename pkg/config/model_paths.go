// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

var modelCandidateVars = []string{
	"MODEL_CACHE",
	"PHI3_PATH",
	"MISTRAL_PATH",
	"MICRO_PATH",
	"LLAMA31_PATH",
	"QWEN25_PATH",
	"QWEN25_CODER_PATH",
	"DEEPSEEK_CODER_PATH",
	"GEMMA2_PATH",
	"SMALL_MODEL_PATH",
	"MICRO_MODEL_PATH",
	"BIG_MODEL_PATH",
	"LLAMA31_MODEL_PATH",
	"QWEN25_MODEL_PATH",
	"CODER_MODEL_PATH",
	"CODER_ALT_MODEL_PATH",
	"GEMMA2_MODEL_PATH",
	"ONNX_MODEL_PATH",
}

// NormalizeModelEnv applies consistent cleanup rules for model-related
// environment variables. It trims surrounding quotes and rewrites
// `/fluxibri-models/...` paths to `$HOME/fluxibri-models/...` when HOME is set.
// The function updates the process environment and returns the normalized
// values together with the keys that changed.
// Updated for CF-001 compliance: use viper instead of os.Getenv.
func NormalizeModelEnv() (map[string]string, []string) {
	result := make(map[string]string, len(modelCandidateVars))
	changed := make([]string, 0, len(modelCandidateVars))
	for _, key := range modelCandidateVars {
		val := strings.TrimSpace(viper.GetString(key))
		if val == "" {
			continue
		}
		normalized := normalizeModelValue(val)
		result[key] = normalized
		if normalized != val {
			_ = os.Setenv(key, normalized)
			changed = append(changed, key)
		}
	}
	return result, changed
}

func normalizeModelValue(raw string) string {
	if len(raw) >= 2 {
		if (raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'') {
			raw = raw[1 : len(raw)-1]
		}
	}
	if strings.HasPrefix(raw, "/fluxibri-models") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			raw = filepath.Join(home, raw[1:])
		}
	}
	return raw
}
