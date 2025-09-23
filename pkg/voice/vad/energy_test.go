// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package vad

import (
	"testing"
)

func makePCM(samples int, value int16, channels int) []byte {
	pcm := make([]byte, samples*channels*2)
	for i := 0; i < samples; i++ {
		for ch := 0; ch < channels; ch++ {
			idx := (i*channels + ch) * 2
			pcm[idx] = byte(value)
			pcm[idx+1] = byte(value >> 8)
		}
	}
	return pcm
}

func TestEnergyVADDetectsSpeechAndSilence(t *testing.T) {
	cfg := Config{SampleRate: 16000, Channels: 1, WindowMs: 20, Threshold: 0.01, MaxSilenceMs: 40}
	vad := NewEnergy(cfg)
	windowSamples := cfg.SampleRate * cfg.WindowMs / 1000

	loud := makePCM(windowSamples, 20000, cfg.Channels)
	if start, end := vad.Push(loud); !start || end {
		t.Fatalf("expected speech start, got start=%v end=%v", start, end)
	}

	silence := makePCM(windowSamples, 0, cfg.Channels)
	if start, end := vad.Push(silence); start || end {
		t.Fatalf("expected silence accumulation, got start=%v end=%v", start, end)
	}
	if _, end := vad.Push(silence); !end {
		t.Fatalf("expected speech end after max silence windows")
	}
}

func TestEnergyVADReset(t *testing.T) {
	cfg := Config{SampleRate: 8000, Channels: 2, WindowMs: 10, Threshold: 0.02, MaxSilenceMs: 30}
	vad := NewEnergy(cfg)
	windowSamples := cfg.SampleRate * cfg.WindowMs / 1000

	loud := makePCM(windowSamples, 16000, cfg.Channels)
	if start, _ := vad.Push(loud); !start {
		t.Fatalf("expected speech start before reset")
	}
	vad.Reset()
	silence := makePCM(windowSamples, 0, cfg.Channels)
	if start, end := vad.Push(silence); start || end {
		t.Fatalf("expected idle state after reset, got start=%v end=%v", start, end)
	}
}
