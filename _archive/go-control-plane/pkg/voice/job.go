// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"os"
)

// Job describes an audio transcription request pulled from the voice queue.
// Either AudioPath or AudioPCM must be provided.
type Job struct {
	JobID      string `json:"job_id"`
	AudioPath  string `json:"audio_path"`
	AudioPCM   []byte `json:"audio_pcm,omitempty"`
	Language   string `json:"language,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
	TimeoutSec int    `json:"timeout_sec,omitempty"`
	WakeUnixMS int64  `json:"wake_unix_ms,omitempty"`
}

// Segment contains a single transcription segment with optional timestamps.
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// Result bundles the aggregated transcript and optional segments.
type Result struct {
	Transcript string    `json:"transcript"`
	Segments   []Segment `json:"segments,omitempty"`
}

// Request passes normalised audio to a transcriber implementation.
type Request struct {
	AudioPath string
	AudioFile *os.File
	Language  string
	Prompt    string
}

// Transcriber turns normalised audio into text.
type Transcriber interface {
	Transcribe(ctx context.Context, req Request) (Result, error)
}
