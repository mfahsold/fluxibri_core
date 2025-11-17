// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelcatalog

import (
	"context"
	"time"
)

// StaticProvider returns a predefined list of entries (used as a fallback/default catalogue).
type StaticProvider struct {
	name    string
	entries []Entry
}

// NewStaticProvider constructs a provider named "static" with the supplied entries.
func NewStaticProvider(entries []Entry) *StaticProvider {
	return &StaticProvider{name: "static", entries: append([]Entry(nil), entries...)}
}

// Name implements Provider.
func (p *StaticProvider) Name() string { return p.name }

// List implements Provider.
func (p *StaticProvider) List(_ context.Context) ([]Entry, error) {
	clones := make([]Entry, len(p.entries))
	now := time.Now()
	for i, entry := range p.entries {
		clones[i] = entry
		if clones[i].Created.IsZero() {
			clones[i].Created = now
		}
	}
	return clones, nil
}
