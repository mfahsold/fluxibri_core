// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package buildtags

import (
	"strings"

	"github.com/spf13/viper"
)

// Collect returns the build tags that should be applied to Fluxibri binaries
// based on the current environment. The logic mirrors the dynamic selection
// used at runtime so on-the-fly builds and quickstart stay in sync.
func Collect() []string {
	tags := make([]string, 0, 4)
	add := func(tag string) {
		for _, existing := range tags {
			if existing == tag {
				return
			}
		}
		tags = append(tags, tag)
	}

	switch strings.ToLower(strings.TrimSpace(viper.GetString("FLUXIBRI_BACKEND"))) {
	case "onnx":
		add("onnx")
	case "bitnet":
		add("bitnet")
	case "", "llama.cpp", "llama", "llama-server":
		add("llama")
	}

	if shouldEnableWarpCore() {
		add("warp_core")
	}

	if v := strings.ToLower(strings.TrimSpace(viper.GetString("VOICE_WEBRTC_ENABLED"))); v == "1" || v == "true" || viper.GetString("VOICE_SIGNAL_ADDR") != "" {
		add("webrtc")
	}

	// Prefer building the gRPC embedding client when an address is configured
	if strings.TrimSpace(viper.GetString("EMBED_GRPC_ADDR")) != "" {
		add("embed_grpc")
	}

	return tags
}

func shouldEnableWarpCore() bool {
	if disable := strings.ToLower(strings.TrimSpace(viper.GetString("WARP_CORE_DISABLE"))); disable == "1" || disable == "true" {
		return false
	}
	force := strings.ToLower(strings.TrimSpace(viper.GetString("WARP_CORE_FORCE")))
	if force == "1" || force == "true" || force == "enable" {
		return true
	}
	store := strings.ToLower(strings.TrimSpace(viper.GetString("CTX_STORE")))
	return store == "warp"
}
