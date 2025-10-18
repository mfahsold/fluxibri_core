// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"context"
	"time"
)

// NodeOptions captures optional metadata supplied during registration.
type NodeOptions struct {
	Tier      string
	Models    []string
	WarmCache bool
	Backends  []string
	Zone      string // Availability zone for zone-aware routing (e.g., "zone-1", "us-east-1a")
}

// Registry defines the behaviour that both YAML- and Redis-backed registries
// implement. It allows the orchestrator to switch backends without rewriting
// callers.
type Registry interface {
	Register(name, ip, mac string, opts NodeOptions) error
	List() []NodeEntry
	Delete(name string) error
	UpdateHeartbeat(name string) bool
	ActiveSince(d time.Duration) []NodeEntry
	SetHardwareInfo(name string, data []byte) bool
	GetHardwareInfo(name string) ([]byte, bool)
	ListHardwareInfo() map[string][]byte
	Close() error
	HealthCheck(ctx context.Context) error
}
