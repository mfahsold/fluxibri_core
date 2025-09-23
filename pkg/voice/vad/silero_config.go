// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package vad

// SileroConfig configures the Silero VAD backend.
type SileroConfig struct {
	ModelPath    string
	SampleRate   int
	Threshold    float32
	MinSpeechMs  int
	MinSilenceMs int
	SpeechPadMs  int
}
