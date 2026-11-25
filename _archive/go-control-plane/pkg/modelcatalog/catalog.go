// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelcatalog

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Entry captures the normalized metadata we expose via the /v1/models endpoint.
type Entry struct {
	ID           string
	Tier         string
	Type         string
	Backend      string
	BackendModel string
	OwnedBy      string
	Capabilities []string
	EnergyCost   string
	Created      time.Time
	Metadata     Metadata
}

// Metadata contains provider-specific details that surface to API consumers.
type Metadata struct {
	Namespace          string
	Labels             map[string]string
	PowerMode          string
	IdleTimeoutSeconds int
	ReadyReplicas      int64
	TotalReplicas      int64
	MinReplicas        int64
	MaxReplicas        int64
	BackendEndpoint    string
	Device             string
	Phase              string
	Source             string
}

// Provider describes a data source that can list model entries.
type Provider interface {
	Name() string
	List(ctx context.Context) ([]Entry, error)
}

// Catalog aggregates model entries from multiple providers and caches the result.
type Catalog struct {
	providers []Provider
	ttl       time.Duration

	mu       sync.RWMutex
	cached   []Entry
	cachedAt time.Time
	lastErr  error
}

// New returns a catalog that merges entries from the supplied providers. The first
// provider in the slice has precedence when duplicate IDs are encountered.
func New(providers []Provider, ttl time.Duration) *Catalog {
	if ttl <= 0 {
		ttl = 15 * time.Second
	}
	return &Catalog{providers: append([]Provider(nil), providers...), ttl: ttl}
}

// List returns the cached entries if they are still fresh; otherwise it refreshes the cache.
func (c *Catalog) List(ctx context.Context) ([]Entry, error) {
	c.mu.RLock()
	if len(c.cached) > 0 && time.Since(c.cachedAt) < c.ttl {
		entries := cloneEntries(c.cached)
		err := c.lastErr
		c.mu.RUnlock()
		return entries, err
	}
	c.mu.RUnlock()

	entries, err := c.refresh(ctx)
	c.mu.Lock()
	c.cached = entries
	c.cachedAt = time.Now()
	c.lastErr = err
	c.mu.Unlock()
	return cloneEntries(entries), err
}

func (c *Catalog) refresh(ctx context.Context) ([]Entry, error) {
	merged := make(map[string]Entry)
	ids := make([]string, 0)
	var errs []error

	for _, provider := range c.providers {
		entries, err := provider.List(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", provider.Name(), err))
			continue
		}
		for _, entry := range entries {
			if entry.ID == "" {
				continue
			}
			if _, exists := merged[entry.ID]; exists {
				continue
			}
			merged[entry.ID] = entry
			ids = append(ids, entry.ID)
		}
	}

	sort.Strings(ids)
	result := make([]Entry, 0, len(ids))
	for _, id := range ids {
		result = append(result, merged[id])
	}

	if len(result) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return result, errors.Join(errs...)
}

func cloneEntries(entries []Entry) []Entry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]Entry, len(entries))
	copy(out, entries)
	return out
}

// AsOpenAIModel converts an entry into the OpenAI-compatible JSON map we expose from /v1/models.
func (e Entry) AsOpenAIModel(now time.Time) map[string]any {
	created := e.Created.Unix()
	if created <= 0 {
		created = now.Unix()
	}
	model := map[string]any{
		"id":       e.ID,
		"object":   "model",
		"owned_by": firstNonEmpty(e.OwnedBy, "fluxibri"),
		"created":  created,
		"tier":     firstNonEmpty(e.Tier, "micro"),
		"type":     firstNonEmpty(e.Type, "chat"),
	}
	if e.Backend != "" {
		model["backend"] = e.Backend
	}
	if e.BackendModel != "" {
		model["backend_model"] = e.BackendModel
	}
	if len(e.Capabilities) > 0 {
		model["capabilities"] = append([]string(nil), e.Capabilities...)
	}
	if e.EnergyCost != "" {
		model["energy_cost"] = e.EnergyCost
	}

	metadata := make(map[string]any)
	if e.Metadata.PowerMode != "" {
		metadata["power_mode"] = e.Metadata.PowerMode
	}
	if e.Metadata.IdleTimeoutSeconds >= 0 {
		metadata["idle_timeout_seconds"] = e.Metadata.IdleTimeoutSeconds
	}
	if e.Metadata.ReadyReplicas >= 0 {
		metadata["ready_replicas"] = e.Metadata.ReadyReplicas
	}
	if e.Metadata.TotalReplicas >= 0 {
		metadata["total_replicas"] = e.Metadata.TotalReplicas
	}
	if e.Metadata.MinReplicas >= 0 {
		metadata["min_replicas"] = e.Metadata.MinReplicas
	}
	if e.Metadata.MaxReplicas >= 0 {
		metadata["max_replicas"] = e.Metadata.MaxReplicas
	}
	if e.Metadata.Namespace != "" {
		metadata["namespace"] = e.Metadata.Namespace
	}
	if len(e.Metadata.Labels) > 0 {
		metadata["labels"] = e.Metadata.Labels
	}
	if e.Metadata.BackendEndpoint != "" {
		metadata["backend_endpoint"] = e.Metadata.BackendEndpoint
	}
	if e.Metadata.Device != "" {
		metadata["device"] = e.Metadata.Device
	}
	if e.Metadata.Phase != "" {
		metadata["phase"] = e.Metadata.Phase
	}
	if e.Metadata.Source != "" {
		metadata["source"] = e.Metadata.Source
	}
	if len(metadata) > 0 {
		model["metadata"] = metadata
	}
	return model
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
