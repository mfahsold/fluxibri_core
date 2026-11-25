// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

// Store represents a memvid store for vector search.
type Store struct {
	dir      string
	vpath    string
	loaded   bool
	embedder func(string) ([]float64, error)
}

// NewStore creates a new memvid store.
func NewStore(dir, vpath string) *Store {
	return &Store{
		dir:    dir,
		vpath:  vpath,
		loaded: false,
	}
}

// NewDeltaStore creates a new delta store with max size.
func NewDeltaStore(dir string, maxSizeMB int) (*Store, error) {
	return NewStore(dir, ""), nil
}

// SetEmbedderFactory sets the embedder factory function.
func (s *Store) SetEmbedderFactory(factory func() (func(string) ([]float64, error), error)) {
	// Stub implementation
}

// Load loads the store from disk.
func (s *Store) Load() error {
	s.loaded = true
	return nil
}

// Build builds the store index.
func (s *Store) Build() error {
	s.loaded = true
	return nil
}

// Loaded returns whether the store is loaded.
func (s *Store) Loaded() bool {
	return s.loaded
}

// Search performs a search query and returns results.
func (s *Store) Search(query string, topK int) []string {
	// Stub implementation - return empty results
	return []string{}
}

// Insert inserts a vector into the store.
func (s *Store) Insert(vec []float32) (int, error) {
	// Stub implementation - return dummy ID
	return 0, nil
}

// Stats represents store statistics.
type Stats struct {
	Compactions int64
}

// Stats returns store statistics.
func (s *Store) Stats() Stats {
	return Stats{
		Compactions: 0,
	}
}
