// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

// Embedder is the interface for embedding text.
type Embedder interface {
	Embed(text string) ([]float64, error)
}
