// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// PipelineConfig configures how audio is normalised before transcription.
type PipelineConfig struct {
	Transcriber      Transcriber
	Corrector        Corrector
	FFmpegPath       string
	TargetSampleRate int
	TargetChannels   int
	TempDir          string
}

// Pipeline normalises audio and forwards it to a transcriber backend.
type Pipeline struct {
	transcriber      Transcriber
	corrector        Corrector
	ffmpegPath       string
	targetSampleRate int
	targetChannels   int
	tempDir          string
}

// NewPipeline constructs a Pipeline from the given configuration.
func NewPipeline(cfg PipelineConfig) (*Pipeline, error) {
	if cfg.Transcriber == nil {
		return nil, fmt.Errorf("voice: transcriber not configured")
	}
	if cfg.FFmpegPath == "" {
		if resolved, err := exec.LookPath("ffmpeg"); err == nil {
			cfg.FFmpegPath = resolved
		}
	}
	p := &Pipeline{
		transcriber:      cfg.Transcriber,
		corrector:        cfg.Corrector,
		ffmpegPath:       cfg.FFmpegPath,
		targetSampleRate: cfg.TargetSampleRate,
		targetChannels:   cfg.TargetChannels,
		tempDir:          cfg.TempDir,
	}
	if p.corrector == nil {
		p.corrector = NoopCorrector{}
	}
	if p.targetSampleRate == 0 {
		p.targetSampleRate = 16000
	}
	if p.targetChannels == 0 {
		p.targetChannels = 1
	}
	if p.tempDir == "" {
		if dir := os.Getenv("FLUXIBRI_TMP"); dir != "" {
			p.tempDir = dir
		} else {
			p.tempDir = os.TempDir()
		}
	}
	return p, nil
}

// Process normalises the job audio and forwards it to the transcriber.
func (p *Pipeline) Process(ctx context.Context, job Job) (Result, error) {
	if job.JobID == "" {
		return Result{}, fmt.Errorf("voice: job_id missing")
	}
	if job.AudioPath == "" {
		return Result{}, fmt.Errorf("voice: audio_path missing")
	}
	normalised, cleanup, err := p.normalise(ctx, job)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return Result{}, err
	}
	res, err := p.transcriber.Transcribe(ctx, Request{
		AudioPath: normalised,
		Language:  job.Language,
		Prompt:    job.Prompt,
	})
	if err != nil {
		return res, err
	}
	if res.Transcript == "" && len(res.Segments) > 0 {
		var sb strings.Builder
		for _, seg := range res.Segments {
			sb.WriteString(seg.Text)
			if !strings.HasSuffix(seg.Text, "\n") {
				sb.WriteByte('\n')
			}
		}
		res.Transcript = strings.TrimSpace(sb.String())
	}
	if p.corrector != nil {
		corrected, err := p.corrector.Correct(ctx, job, res)
		if err != nil {
			return corrected, err
		}
		res = corrected
	}
	return res, nil
}

// Close releases any resources held by the transcriber or corrector when they implement Close.
func (p *Pipeline) Close() error {
	var err error
	if closer, ok := p.corrector.(interface{ Close() error }); ok {
		if cerr := closer.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}
	if closer, ok := p.transcriber.(interface{ Close() error }); ok {
		if cerr := closer.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}
	return err
}

func (p *Pipeline) normalise(ctx context.Context, job Job) (string, func(), error) {
	ext := strings.ToLower(filepath.Ext(job.AudioPath))
	if ext == ".wav" && (job.SampleRate == 0 || job.SampleRate == p.targetSampleRate) && (job.Channels == 0 || job.Channels == p.targetChannels) {
		return job.AudioPath, nil, nil
	}
	if p.ffmpegPath == "" {
		return "", nil, fmt.Errorf("voice: ffmpeg required to convert %s", job.AudioPath)
	}
	tmp, err := os.CreateTemp(p.tempDir, "flux-voice-*.wav")
	if err != nil {
		return "", nil, err
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", nil, err
	}

	args := []string{"-y", "-i", job.AudioPath, "-ar", strconv.Itoa(p.targetSampleRate), "-ac", strconv.Itoa(p.targetChannels), tmpPath}
	cmd := exec.CommandContext(ctx, p.ffmpegPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if remErr := os.Remove(tmpPath); remErr != nil {
			err = fmt.Errorf("%w (cleanup failed: %v)", err, remErr)
		}
		if stderr.Len() > 0 {
			return "", nil, fmt.Errorf("voice: ffmpeg: %s", strings.TrimSpace(stderr.String()))
		}
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(tmpPath) }
	return tmpPath, cleanup, nil
}
