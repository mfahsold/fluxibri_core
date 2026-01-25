// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package vad

// Detector exposes a common interface for VAD backends (Energy, Silero, …).
type Detector interface {
	Push(pcm []byte) (start, end bool)
	Reset()
	Close() error
}

// EnergyVAD is a simple voice activity detector based on short-term RMS energy.
// It is not language dependent and serves as a lightweight fallback when Silero is unavailable.
type EnergyVAD struct {
	sampleRate     int
	channels       int
	winSamples     int // analysis window in samples (per channel)
	threshold      float64
	maxSilenceWins int // consecutive windows of silence to finalize
	inSpeech       bool
	silenceCount   int
}

// Config defines parameters for EnergyVAD.
type Config struct {
	SampleRate   int
	Channels     int
	WindowMs     int     // e.g., 20 ms
	Threshold    float64 // 0..1 relative amplitude (approx)
	MaxSilenceMs int     // e.g., 300 ms
}

// NewEnergy returns a configured EnergyVAD.
func NewEnergy(cfg Config) *EnergyVAD {
	if cfg.SampleRate == 0 {
		cfg.SampleRate = 16000
	}
	if cfg.Channels == 0 {
		cfg.Channels = 1
	}
	if cfg.WindowMs <= 0 {
		cfg.WindowMs = 20
	}
	if cfg.Threshold <= 0 {
		cfg.Threshold = 0.02
	}
	if cfg.MaxSilenceMs <= 0 {
		cfg.MaxSilenceMs = 300
	}
	winSamples := cfg.SampleRate * cfg.WindowMs / 1000
	maxSilWins := cfg.MaxSilenceMs / cfg.WindowMs
	if maxSilWins < 1 {
		maxSilWins = 1
	}
	return &EnergyVAD{
		sampleRate:     cfg.SampleRate,
		channels:       cfg.Channels,
		winSamples:     winSamples,
		threshold:      cfg.Threshold,
		maxSilenceWins: maxSilWins,
	}
}

// Push consumes PCM16LE bytes and emits segment boundaries.
// It returns (speechStart, speechEnd). Caller can use these markers to
// manage an utterance buffer.
func (v *EnergyVAD) Push(pcm []byte) (start, end bool) {
	if len(pcm) < v.winSamples*2 {
		// Treat tiny buffers as continuation; do not flip state
		return false, false
	}
	// Compute simple RMS over the window (first channel)
	sum := 0.0
	count := 0
	// Use only first channel to keep it simple; pcm is interleaved int16 LE
	step := v.channels * 2
	for i := 0; i+1 < len(pcm); i += step {
		// int16 little endian
		s := int16(int(pcm[i]) | int(pcm[i+1])<<8)
		f := float64(s) / 32768.0
		sum += f * f
		count++
	}
	rms := 0.0
	if count > 0 {
		rms = sqrt(sum / float64(count))
	}
	if !v.inSpeech {
		if rms >= v.threshold {
			v.inSpeech = true
			v.silenceCount = 0
			return true, false
		}
		return false, false
	}
	// inSpeech
	if rms < v.threshold {
		v.silenceCount++
		if v.silenceCount >= v.maxSilenceWins {
			v.inSpeech = false
			v.silenceCount = 0
			return false, true
		}
	} else {
		v.silenceCount = 0
	}
	return false, false
}

// Reset clears detector state.
func (v *EnergyVAD) Reset() {
	v.inSpeech = false
	v.silenceCount = 0
}

// Close is a no-op for EnergyVAD (implements Detector).
func (v *EnergyVAD) Close() error { return nil }

// sqrt via Newton iterations to avoid importing math for a single op in hot path.
func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 6; i++ {
		z = z - (z*z-x)/(2*z)
	}
	return z
}
