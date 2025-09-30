// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

// Stub gRPC types for latent reasoning (until protoc generated stubs are available)
type LatentRequest struct {
	SessionID string    `json:"session_id"`
	TaskID    string    `json:"task_id"`
	Text      string    `json:"text"`
	Embeds    []float32 `json:"embeds,omitempty"`
	MaxSteps  int32     `json:"max_steps,omitempty"`
	Mode      string    `json:"mode,omitempty"`
}

type LatentReply struct {
	FinalAnswer  string    `json:"final_answer"`
	Confidence   float32   `json:"confidence"`
	Trace        []float32 `json:"trace,omitempty"`
	EvidenceNote string    `json:"evidence_note"`
}
