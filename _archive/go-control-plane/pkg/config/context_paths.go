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

// CTXPersistPath returns the JSON snapshot path for the context builder index.
// Defaults to context_builder/index.json when CTX_PERSIST_PATH is unset.
func CTXPersistPath() string {
	if v := strings.TrimSpace(viper.GetString("CTX_PERSIST_PATH")); v != "" {
		return v
	}
	return getString("CTX_PERSIST_PATH", filepath.Join("context_builder", "index.json"))
}

// WarpMetadataPath resolves the Warp-Core metadata file used by the retriever
// and context builder. It honours WARP_PATH when explicitly provided; otherwise
// it derives the path from CTX_PERSIST_PATH by replacing the extension with
// .warp.gob. When CTX_PERSIST_PATH lacks an extension, the metadata is placed
// under context_builder/documents/warp.gob for backwards compatibility.
func WarpMetadataPath() string {
	if v := strings.TrimSpace(viper.GetString("WARP_STORE_PATH")); v != "" {
		return v
	}
	if v := strings.TrimSpace(getString("WARP_STORE_PATH", "")); v != "" {
		return v
	}
	if v := strings.TrimSpace(viper.GetString("WARP_PATH")); v != "" {
		return v
	}
	if v := strings.TrimSpace(getString("WARP_PATH", "")); v != "" {
		return v
	}
	persist := CTXPersistPath()
	base := strings.TrimSuffix(persist, filepath.Ext(persist))
	if base == "" {
		base = filepath.Join(CTXDocDir(), "warp")
	}
	return base + ".warp.gob"
}

// EnsureWarpEnv exports commonly used Warp-Core paths so downstream binaries
// and scripts have a consistent view without recomputing them.
func EnsureWarpEnv() {
	meta := strings.TrimSpace(viper.GetString("WARP_STORE_PATH"))
	if meta == "" {
		meta = WarpMetadataPath()
		if meta != "" {
			_ = os.Setenv("WARP_STORE_PATH", meta)
		}
	}
	if meta == "" {
		return
	}
	base := strings.TrimSuffix(meta, filepath.Ext(meta))
	if base == "" {
		base = meta
	}
	candidates := map[string]string{
		"WARP_PATH":         meta,
		"WARP_STORE_PATH":   meta,
		"WARP_MEMVID_PATH":  base + ".warp.mp4",
		"WARP_SEGMENT_DIR":  base + "_warp_segments",
		"WARP_Y_INDEX_PATH": base + ".warp.y.bin",
	}
	for key, value := range candidates {
		if strings.TrimSpace(viper.GetString(key)) == "" {
			_ = os.Setenv(key, value)
		}
	}
	if strings.TrimSpace(GetEnvDirect("LATENT_WARP_STORE_PATH")) == "" {
		_ = os.Setenv("LATENT_WARP_STORE_PATH", meta)
	}
	if strings.TrimSpace(viper.GetString("LATENT_WARP_STORE_PATH")) == "" {
		viper.Set("LATENT_WARP_STORE_PATH", meta)
	}
}
