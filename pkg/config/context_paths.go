// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
)

// CTXPersistPath returns the JSON snapshot path for the context builder index.
// Defaults to context_builder/index.json when CTX_PERSIST_PATH is unset.
func CTXPersistPath() string {
	if v := strings.TrimSpace(os.Getenv("CTX_PERSIST_PATH")); v != "" {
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
	if v := strings.TrimSpace(os.Getenv("WARP_PATH")); v != "" {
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
