// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"time"
)

// StartModelSync exposes startModelSync for tests.
func StartModelSync(specs []modelSpec, registry string, interval time.Duration) context.CancelFunc {
	return startModelSync(specs, registry, interval)
}
