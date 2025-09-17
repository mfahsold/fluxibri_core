package voice

import (
	"fmt"
	"os"
	"strconv"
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
func NewPipelineFromEnv() (*Pipeline, error) {
	transcriber, err := NewWhisperMiniFromEnv()
	if err != nil {
		return nil, err
	}
	var sampleRate int
	if v := os.Getenv("VOICE_SAMPLE_RATE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			sampleRate = n
		} else {
			return nil, fmt.Errorf("voice: invalid VOICE_SAMPLE_RATE %q", v)
		}
	}
	var channels int
	if v := os.Getenv("VOICE_CHANNELS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			channels = n
		} else {
			return nil, fmt.Errorf("voice: invalid VOICE_CHANNELS %q", v)
		}
	}
	cfg := PipelineConfig{
		Transcriber:      transcriber,
		FFmpegPath:       os.Getenv("FFMPEG_BIN"),
		TargetSampleRate: sampleRate,
		TargetChannels:   channels,
	}
	return NewPipeline(cfg)
}
