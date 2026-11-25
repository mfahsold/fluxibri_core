// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/viper"
)

const (
	transcriberBackendEnv = "VOICE_STT_BACKEND"
	backendWhisper        = "whisper"
	backendGranite        = "granite"
)

// NewPipelineFromEnv builds a Pipeline using environment variables.
//
// Environment variables:
//
//	WHISPER_BIN          – path to whisper binary (required)
//	WHISPER_MODEL_PATH   – path to whisper model (required)
//	WHISPER_THREADS      – number of threads (optional)
//	FFMPEG_BIN           – overrides ffmpeg executable (optional)
//	VOICE_SAMPLE_RATE    – target sample rate (default 16000)
//	VOICE_CHANNELS       – target channels (default 1)
//	VOICE_STT_BACKEND    – select transcriber backend (default "whisper")
//	VOICE_CORRECTOR      – select transcript corrector (default "none")
func NewPipelineFromEnv() (*Pipeline, error) {
	transcriber, err := newTranscriberFromEnv()
	if err != nil {
		return nil, err
	}
	corrector, err := newCorrectorFromEnv()
	if err != nil {
		return nil, err
	}
	var sampleRate int
	if v := viper.GetString("VOICE_SAMPLE_RATE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			sampleRate = n
		} else {
			return nil, fmt.Errorf("voice: invalid VOICE_SAMPLE_RATE %q", v)
		}
	}
	var channels int
	if v := viper.GetString("VOICE_CHANNELS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			channels = n
		} else {
			return nil, fmt.Errorf("voice: invalid VOICE_CHANNELS %q", v)
		}
	}
	cfg := PipelineConfig{
		Transcriber:      transcriber,
		Corrector:        corrector,
		FFmpegPath:       viper.GetString("FFMPEG_BIN"),
		TargetSampleRate: sampleRate,
		TargetChannels:   channels,
	}
	return NewPipeline(cfg)
}

// newTranscriberFromEnv selects the transcriber backend based on VOICE_STT_BACKEND.
func newTranscriberFromEnv() (Transcriber, error) {
	backend := strings.ToLower(strings.TrimSpace(viper.GetString(transcriberBackendEnv)))
	if backend == "" {
		backend = backendWhisper
	}
	switch backend {
	case backendWhisper:
		return NewWhisperMiniFromEnv()
	case backendGranite:
		return nil, fmt.Errorf("voice: granite speech backend not yet implemented")
	default:
		return nil, fmt.Errorf("voice: unsupported %s %q", transcriberBackendEnv, backend)
	}
}
