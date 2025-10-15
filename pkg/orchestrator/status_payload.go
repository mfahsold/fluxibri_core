// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import "sync"

type statusPayload struct {
	JobID     string         `json:"job_id"`
	Event     string         `json:"event"`
	Timestamp string         `json:"timestamp"`
	Payload   map[string]any `json:"payload,omitempty"`
}

var statusPayloadPool = sync.Pool{
	New: func() any {
		return &statusPayload{}
	},
}
