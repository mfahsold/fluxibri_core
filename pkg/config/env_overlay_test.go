// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"testing"
)

func TestValidateVars_OK(t *testing.T) {
	vars := map[string]string{
		"CTX_STORE":              "redissearch",
		"FLUXIBRI_ROLE":          "single",
		"ORCHESTRATOR_GRPC_PORT": "9000",
		"RETRIEVER_PORT":         "9001",
		"API_PORT":               "8100",
	}
	if err := ValidateVars(vars); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestOverlayLocalBeatsBase(t *testing.T) {
    t.Setenv("NO_DOTENV", "")
    // Prepare temp files
    base := "REDIS_PORT=6379\nAPI_PORT=8100\n"
	local := "API_PORT=9009\nEXPOSE_RETRIEVER=1\n"
	os.WriteFile(".env", []byte(base), 0o644)
	os.WriteFile(".env.local", []byte(local), 0o644)
	defer os.Remove(".env")
	defer os.Remove(".env.local")
	t.Setenv("API_PORT", "")
	t.Setenv("EXPOSE_RETRIEVER", "")
	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv: %v", err)
	}
	if got := os.Getenv("API_PORT"); got != "9009" {
		t.Fatalf("API_PORT=%s want 9009", got)
	}
	if got := os.Getenv("EXPOSE_RETRIEVER"); got != "1" {
		t.Fatalf("EXPOSE_RETRIEVER=%s want 1", got)
	}
}
