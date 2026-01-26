// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/portutil"
	"github.com/spf13/viper"
)

func shouldStartEmbedServer() bool {
	if addr := strings.TrimSpace(viper.GetString("EMBED_GRPC_ADDR")); addr != "" {
		return false
	}
	if strings.TrimSpace(cfgpkg.GetEnvDirect("EMBED_GRPC_ADDR")) != "" {
		return false
	}
	store := strings.ToLower(strings.TrimSpace(viper.GetString("CTX_STORE")))
	if store == "" {
		store = strings.ToLower(strings.TrimSpace(cfgpkg.GetEnvDirect("CTX_STORE")))
	}
	return store == "warp"
}

// maybeStartEmbedServer starts the local gRPC embed server and exports
// EMBED_GRPC_ADDR for downstream processes when CTX_STORE=warp.
func maybeStartEmbedServer(debug bool) (*proc, int, error) {
	if !shouldStartEmbedServer() {
		return nil, 0, nil
	}
	port := 8125
	if !portutil.IsFree(port) {
		port = portutil.FindFree()
	}
	if port <= 0 {
		return nil, 0, fmt.Errorf("no free port for embed_server")
	}

	addrArg := fmt.Sprintf(":%d", port)
	embedAddr := fmt.Sprintf("127.0.0.1:%d", port)
	// Ensure the build tags include embed_grpc: export for current process and child build/run
	_ = os.Setenv("EMBED_GRPC_ADDR", embedAddr)
	childEnv := map[string]string{"EMBED_GRPC_ADDR": embedAddr}
	p, err := buildOrRunBinary("./cmd/embed_server", childEnv, debug, "--addr", addrArg, "--insecure")
	if err != nil {
		return nil, 0, fmt.Errorf("embed_server: %w", err)
	}
	if err := waitForPort(fmt.Sprintf("127.0.0.1:%d", port), 15*time.Second); err != nil {
		stopProcess(p)
		return nil, 0, fmt.Errorf("embed_server wait: %w", err)
	}
	viper.Set("EMBED_GRPC_ADDR", embedAddr)
	logging.Logger.Sugar().Infof("[dev-up] embed_server listening on %s", embedAddr)
	return p, port, nil
}
