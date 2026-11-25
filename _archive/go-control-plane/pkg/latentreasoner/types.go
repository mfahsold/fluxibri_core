// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package latentreasoner

// Request represents the input to the latent reasoner
type Request struct {
	SessionID string    `json:"session_id"`
	TaskID    string    `json:"task_id"`
	Text      string    `json:"text"`
	Embeds    []float32 `json:"embeds,omitempty"`
	MaxSteps  int32     `json:"max_steps,omitempty"`
	Mode      string    `json:"mode,omitempty"`
}

// Reply represents the output from the latent reasoner
type Reply struct {
	FinalAnswer  string    `json:"final_answer"`
	Confidence   float32   `json:"confidence"`
	Trace        []float32 `json:"trace,omitempty"`
	EvidenceNote string    `json:"evidence_note"`
}
