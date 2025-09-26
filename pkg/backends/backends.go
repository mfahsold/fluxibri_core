// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package backends

import "strings"

var priorityByMode = map[string][]string{
	"eco":         {"bitnet", "llama", "onnx", "llama-server", "vllm", "tensorrt"},
	"balanced":    {"llama", "bitnet", "llama-server", "vllm", "onnx", "tensorrt"},
	"performance": {"llama", "llama-server", "vllm", "tensorrt", "bitnet", "onnx"},
	"turbo":       {"llama", "llama-server", "vllm", "tensorrt", "bitnet", "onnx"},
}

var defaultPriority = []string{"llama", "bitnet", "llama-server", "vllm", "onnx", "tensorrt"}

// Canonical returns a normalized backend identifier.
func Canonical(name string) string {
	normalized := strings.ToLower(strings.TrimSpace(name))
	switch normalized {
	case "", "default":
		return ""
	case "llama", "llama.cpp", "local":
		return "llama"
	case "bitnet":
		return "bitnet"
	case "onnx":
		return "onnx"
	case "llama-server", "llamaserver":
		return "llama-server"
	case "vllm":
		return "vllm"
	case "tensorrt", "tensorrt-llm":
		return "tensorrt"
	default:
		return normalized
	}
}

// Normalize deduplicates and canonicalizes backend names.
func Normalize(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if canon := Canonical(v); canon != "" {
			if _, ok := seen[canon]; ok {
				continue
			}
			seen[canon] = struct{}{}
			out = append(out, canon)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Priority returns the preferred backend order for a mode.
func Priority(mode string) []string {
	if list, ok := priorityByMode[strings.ToLower(strings.TrimSpace(mode))]; ok {
		return append([]string(nil), list...)
	}
	return append([]string(nil), defaultPriority...)
}
