// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	sched "github.com/mfahsold/fluxibri_core/products/energy-scheduler/core/scheduler"
)

// UseCasePolicy is an alias used by the orchestrator to describe selection
// preferences. It maps directly to scheduler.JobRequirements.
type UseCasePolicy = sched.JobRequirements



func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
