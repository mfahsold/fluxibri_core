// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import "fmt"

// GraphMemoryStore exposes the graph-oriented operations Sponge expects for its
// conversation memory.  It complements the more generic `Adapter` interface
// defined in adapter.go.  Once incremental writes land both adapters will
// likely merge.
type GraphMemoryStore interface {
	// StoreNode saves a new text segment for the session and returns an ID.
	StoreNode(sessionID, content string) (string, error)
	// GetNeighbors retrieves similar segments by ID or content.
	GetNeighbors(nodeID string, topK int) ([]string, error)
	// PurgeSession removes all segments associated with the session.
	PurgeSession(sessionID string) error
}

// SpongeAdapter bridges Sponge's higher level API with the Memvid store. It is
// currently a stub and simply satisfies the interface so other components can
// be wired. Once Memvid gains append support the logic here will perform real
// writes and searches.
// SpongeAdapter wraps a raw `Store` instance. All calls are no-ops for now.
type SpongeAdapter struct {
	store *Store
}

// NewSpongeAdapter wraps the given store so Sponge components can be
// wired without depending on Memvid internals.
func NewSpongeAdapter(s *Store) *SpongeAdapter { return &SpongeAdapter{store: s} }

func (a *SpongeAdapter) StoreNode(sessionID, content string) (string, error) {
	if a.store == nil {
		return "", nil
	}
	idx, err := a.store.Add(sessionID + ":" + content)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d", idx), nil
}

func (a *SpongeAdapter) GetNeighbors(nodeID string, topK int) ([]string, error) {
	if a.store == nil {
		return nil, nil
	}
	return a.store.Search(nodeID, topK), nil
}

func (a *SpongeAdapter) PurgeSession(sessionID string) error {
	if a.store == nil {
		return nil
	}
	return a.store.Remove(sessionID)
}
