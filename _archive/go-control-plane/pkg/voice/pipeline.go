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

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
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

type audioSource struct {
	path    string
	file    *os.File
	cleanup func()
}

func (s audioSource) close() {
	if s.cleanup != nil {
		s.cleanup()
	}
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
		if dir := cfgpkg.GetStringWithFallback("FLUXIBRI_TMP", cfgpkg.GetEnvDirect("FLUXIBRI_TMP")); dir != "" {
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
	source, err := p.normalise(ctx, job)
	if err != nil {
		return Result{}, err
	}
	defer source.close()
	res, err := p.transcriber.Transcribe(ctx, Request{
		AudioPath: source.path,
		AudioFile: source.file,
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

func (p *Pipeline) normalise(ctx context.Context, job Job) (audioSource, error) {
	ext := strings.ToLower(filepath.Ext(job.AudioPath))
	if ext == ".wav" && (job.SampleRate == 0 || job.SampleRate == p.targetSampleRate) && (job.Channels == 0 || job.Channels == p.targetChannels) {
		// Try to open the file so downstream can stream it; ignore open errors and pass only the path.
		var f *os.File
		if fh, err := os.Open(job.AudioPath); err == nil {
			f = fh
		}
		return audioSource{
			path: job.AudioPath,
			file: f,
			cleanup: func() {
				if f != nil {
					_ = f.Close()
				}
			},
		}, nil
	}
	if p.ffmpegPath == "" {
		return audioSource{}, fmt.Errorf("voice: ffmpeg required to convert %s", job.AudioPath)
	}
	tmp, err := os.CreateTemp(p.tempDir, "fluxibri-voice-*.wav")
	if err != nil {
		return audioSource{}, err
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return audioSource{}, err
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
			return audioSource{}, fmt.Errorf("voice: ffmpeg: %s", strings.TrimSpace(stderr.String()))
		}
		return audioSource{}, err
	}
	// Open the normalised file for streaming and set a cleanup that closes and removes it.
	f, openErr := os.Open(tmpPath)
	if openErr != nil {
		// If we cannot open it, still return the path so the backend can reopen it.
		return audioSource{
			path:    tmpPath,
			file:    nil,
			cleanup: func() { _ = os.Remove(tmpPath) },
		}, nil
	}
	cleanup := func() {
		if f != nil {
			_ = f.Close()
		}
		_ = os.Remove(tmpPath)
	}
	return audioSource{path: tmpPath, file: f, cleanup: cleanup}, nil
}
