// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !warp_core

package retriever

// newWarpBackend returns nil when the warp_core build tag is not set.
func newWarpBackend() Backend { return nil }
