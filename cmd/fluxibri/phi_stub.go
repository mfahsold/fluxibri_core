// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/portutil"
)

func shouldStartPhiStub() bool {
	// If a gRPC embedding address is configured, do not start the HTTP stub
	if strings.TrimSpace(viper.GetString("EMBED_GRPC_ADDR")) != "" {
		return false
	}
	disable := strings.ToLower(strings.TrimSpace(viper.GetString("PHI_MINI_STUB_DISABLE")))
	if disable == "1" || disable == "true" {
		return false
	}
	store := strings.ToLower(strings.TrimSpace(viper.GetString("CTX_STORE")))
	if store == "" {
		store = strings.ToLower(strings.TrimSpace(viper.GetString("CTX_STORE")))
	}
	if store != "warp" {
		return false
	}
	if strings.TrimSpace(viper.GetString("PHI_MINI_ENDPOINT")) != "" {
		return false
	}
	return true
}

func ensureWarpEmbedEndpoint() {
	embed := strings.TrimSpace(viper.GetString("PHI_MINI_ENDPOINT"))
	if embed == "" {
		return
	}
	if strings.TrimSpace(viper.GetString("WARP_EMBED_ENDPOINT")) == "" {
		_ = os.Setenv("WARP_EMBED_ENDPOINT", embed)
	}
}

func preferredPhiStubPort() int {
	raw := strings.TrimSpace(viper.GetString("PHI_MINI_STUB_PORT"))
	if raw == "" {
		return 8123
	}
	if p, err := strconv.Atoi(raw); err == nil && p > 0 && p < 65536 {
		return p
	}
	logging.Logger.Sugar().Warnf("invalid PHI_MINI_STUB_PORT=%q; falling back to default", raw)
	return 8123
}

// maybeStartPhiMiniStub starts the local phi-mini stub when CTX_STORE=warp and
// no external PHI_MINI_ENDPOINT is configured. It returns the stub process and
// the listening port. When the stub is not needed, both return values are zero/nil.
func maybeStartPhiMiniStub(debug bool) (*proc, int, error) {
	ensureWarpEmbedEndpoint()
	if !shouldStartPhiStub() {
		return nil, 0, nil
	}

	port := preferredPhiStubPort()
	if !portutil.IsFree(port) {
		port = portutil.FindFree()
	}
	if port <= 0 {
		return nil, 0, fmt.Errorf("no free port available for phi-mini stub")
	}

	addrArg := fmt.Sprintf(":%d", port)
	proc, err := buildOrRunBinary("./cmd/phi_mini_embed_server", nil, debug, "--addr", addrArg)
	if err != nil {
		return nil, 0, fmt.Errorf("phi-mini stub: %w", err)
	}

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := waitForPort(fmt.Sprintf("127.0.0.1:%d", port), 15*time.Second); err != nil {
		stopProcess(proc)
		return nil, 0, fmt.Errorf("phi-mini stub wait: %w", err)
	}

	_ = os.Setenv("PHI_MINI_ENDPOINT", endpoint)
	viper.Set("PHI_MINI_ENDPOINT", endpoint)
	ensureWarpEmbedEndpoint()

	logging.Logger.Sugar().Infof("[dev-up] phi-mini stub listening on %s", endpoint)
	return proc, port, nil
}
