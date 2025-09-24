// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
)

// EncodeMemvidShard writes NV12 frames into an all-intra video shard using the given FFmpeg encoder.
// Supported encoder values include hardware-backed codecs like h264_nvenc, hevc_qsv, and av1_amf.
func EncodeMemvidShard(ctx context.Context, nv12Frames [][]byte, width, height, fps int, encoder, out string) error {
	if len(nv12Frames) == 0 {
		return fmt.Errorf("memvid: no frames provided")
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("memvid: invalid frame dimensions %dx%d", width, height)
	}
	frameSize := width*height + (width*height)/2
	for i, f := range nv12Frames {
		if len(f) != frameSize {
			return fmt.Errorf("memvid: frame %d has %d bytes; want %d", i, len(f), frameSize)
		}
	}
	if fps <= 0 {
		fps = 30
	}
	if encoder == "" {
		encoder = "libx264"
	}

	args := []string{
		"-f", "rawvideo", "-pix_fmt", "nv12",
		"-s:v", fmt.Sprintf("%dx%d", width, height),
		"-r", fmt.Sprintf("%d", fps),
		"-i", "pipe:0",
		"-c:v", encoder,
		"-g", "1", "-bf", "0",
		"-pix_fmt", "yuv420p",
		"-y", out,
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stdin bytes.Buffer
	for _, frame := range nv12Frames {
		stdin.Write(frame)
	}
	cmd.Stdin = &stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("memvid: ffmpeg failed: %w: %s", err, stderr.String())
	}
	return nil
}

// YToNV12 turns a single-channel luminance buffer into an NV12 frame with neutral chroma.
func YToNV12(y []byte, width, height int) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("memvid: invalid frame dimensions %dx%d", width, height)
	}
	expected := width * height
	if len(y) != expected {
		return nil, fmt.Errorf("memvid: Y plane has %d bytes; want %d", len(y), expected)
	}
	total := expected + expected/2
	out := make([]byte, total)
	copy(out, y)
	uv := out[expected:]
	for i := range uv {
		uv[i] = 128
	}
	return out, nil
}
