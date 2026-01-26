// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerutil

import (
	"context"
	"errors"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/discovery/mdns"
	"github.com/spf13/viper"
)

func TestDetermineOrchestratorEndpoint(t *testing.T) {
	t.Parallel()
	origDiscover := mdnsDiscover
	t.Cleanup(func() {
		mdnsDiscover = origDiscover
	})

	t.Run("host from config", func(t *testing.T) {
		mdnsDiscover = func(context.Context, string, mdns.DiscoverOptions) ([]mdns.ServiceInstance, error) {
			t.Fatalf("mdns should not be called when host provided")
			return nil, nil
		}
		defer func() { mdnsDiscover = origDiscover }()
		viper.Reset()
		t.Cleanup(viper.Reset)
		viper.Set("ORCHESTRATOR_HOST", "orchestrator.internal")
		viper.Set("ORCHESTRATOR_GRPC_PORT", "9100")
		viper.Set("MDNS_ENABLED", true)
		got, err := DetermineOrchestratorEndpoint(context.Background())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "orchestrator.internal:9100" {
			t.Fatalf("unexpected addr %s", got)
		}
	})

	t.Run("localhost fallback when mdns disabled", func(t *testing.T) {
		mdnsDiscover = func(context.Context, string, mdns.DiscoverOptions) ([]mdns.ServiceInstance, error) {
			t.Fatalf("mdns should not run when disabled")
			return nil, nil
		}
		defer func() { mdnsDiscover = origDiscover }()
		viper.Reset()
		t.Cleanup(viper.Reset)
		viper.Set("ORCHESTRATOR_HOST", "")
		viper.Set("ORCHESTRATOR_GRPC_PORT", "9000")
		viper.Set("MDNS_ENABLED", false)
		got, err := DetermineOrchestratorEndpoint(context.Background())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "localhost:9000" {
			t.Fatalf("unexpected addr %s", got)
		}
	})

	t.Run("mdns success", func(t *testing.T) {
		mdnsDiscover = func(context.Context, string, mdns.DiscoverOptions) ([]mdns.ServiceInstance, error) {
			return []mdns.ServiceInstance{
				{
					HostName: "orchestrator.local",
					Port:     9200,
				},
			}, nil
		}
		defer func() { mdnsDiscover = origDiscover }()
		viper.Reset()
		t.Cleanup(viper.Reset)
		viper.Set("ORCHESTRATOR_HOST", "auto")
		viper.Set("ORCHESTRATOR_GRPC_PORT", "9000")
		viper.Set("MDNS_ENABLED", true)
		got, err := DetermineOrchestratorEndpoint(context.Background())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "orchestrator.local:9200" {
			t.Fatalf("unexpected addr %s", got)
		}
	})

	t.Run("mdns failure surfaces error", func(t *testing.T) {
		mdnsDiscover = func(context.Context, string, mdns.DiscoverOptions) ([]mdns.ServiceInstance, error) {
			return nil, mdns.ErrNoEntries
		}
		defer func() { mdnsDiscover = origDiscover }()
		viper.Reset()
		t.Cleanup(viper.Reset)
		viper.Set("ORCHESTRATOR_HOST", "mdns")
		viper.Set("ORCHESTRATOR_GRPC_PORT", "9000")
		viper.Set("MDNS_ENABLED", true)
		_, err := DetermineOrchestratorEndpoint(context.Background())
		if !errors.Is(err, mdns.ErrNoEntries) {
			t.Fatalf("expected ErrNoEntries, got %v", err)
		}
	})
}
