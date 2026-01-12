// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerutil

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/discovery/mdns"
	"github.com/spf13/viper"
)

var mdnsDiscover = mdns.Discover

// DetermineOrchestratorEndpoint resolves the orchestrator address using
// configuration, falling back to mDNS auto-discovery when enabled.
func DetermineOrchestratorEndpoint(ctx context.Context) (string, error) {
	host := strings.TrimSpace(viper.GetString("ORCHESTRATOR_HOST"))
	port := strings.TrimSpace(viper.GetString("ORCHESTRATOR_GRPC_PORT"))
	if port == "" {
		port = "9000"
	}

	if _, err := strconv.Atoi(port); err != nil {
		return "", fmt.Errorf("invalid ORCHESTRATOR_GRPC_PORT %q: %w", port, err)
	}

	if host != "" && !isAutoDiscoveryHint(host) {
		return net.JoinHostPort(host, port), nil
	}

	if !config.MDNSEnabled() {
		if host == "" || isAutoDiscoveryHint(host) {
			host = "localhost"
		}
		return net.JoinHostPort(host, port), nil
	}

	timeout := config.MDNSDiscoverTimeout()
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	opts := mdns.DiscoverOptions{
		Domain:  config.MDNSDomain(),
		Timeout: timeout,
		Limit:   1,
	}

	entries, err := mdnsDiscover(ctx, config.MDNSServiceName(), opts)
	if err != nil {
		return "", fmt.Errorf("mdns discover orchestrator: %w", err)
	}
	entry := entries[0]
	bestHost, err := entry.BestHost()
	if err != nil {
		return "", fmt.Errorf("mdns orchestrator host: %w", err)
	}
	portInt, _ := strconv.Atoi(port) // Already validated above
	bestPort, err := entry.BestPort(portInt)
	if err != nil {
		return "", fmt.Errorf("mdns orchestrator port: %w", err)
	}
	return net.JoinHostPort(bestHost, strconv.Itoa(bestPort)), nil
}

func isAutoDiscoveryHint(value string) bool {
	value = strings.TrimSpace(strings.ToLower(value))
	return value == "" || value == "auto" || value == "mdns"
}
