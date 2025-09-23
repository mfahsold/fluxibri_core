// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import "fmt"

// NewBitNetService returns a Service backed by BitNet when built with the
// 'bitnet' build tag. Without the tag, it returns an error so callers can
// decide to fall back.
func NewBitNetService(path string) (Service, error) {
	return nil, fmt.Errorf("bitnet backend not built; compile with -tags=bitnet")
}
