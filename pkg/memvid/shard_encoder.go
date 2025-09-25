// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
    "bytes"
    "context"
    "fmt"
    "os"
    "os/exec"
    "time"
    "strings"
)
 
import "github.com/mfahsold/llm_local/pkg/config"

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
        "-loglevel", "error",
        "-f", "rawvideo", "-pix_fmt", "nv12",
        "-s:v", fmt.Sprintf("%dx%d", width, height),
        "-r", fmt.Sprintf("%d", fps),
        "-i", "pipe:0",
        "-c:v", encoder,
        "-g", "1", "-bf", "0",
        "-pix_fmt", "yuv420p",
        "-y", out,
    }

    if envBoolLocal("FFMPEG_SHARD_FASTSTART", false) {
        args = append([]string{"-loglevel", "error"}, args[2:]...) // keep error level; insert movflags later
        // insert before output path
        args = append(args[:len(args)-2], append([]string{"-movflags", "+faststart"}, args[len(args)-2:]...)...)
    }
    if extra := strings.Fields(strings.TrimSpace(os.Getenv("FFMPEG_SHARD_ARGS"))); len(extra) > 0 {
        // insert before output path
        args = append(args[:len(args)-2], append(extra, args[len(args)-2:]...)...)
    }

    ffmpeg := config.FFMPEGPath()
    cmd := exec.CommandContext(ctx, ffmpeg, args...)
    w, err := cmd.StdinPipe()
    if err != nil {
        return err
    }
    // capture stderr for richer error messages
    var serr bytes.Buffer
    cmd.Stderr = &serr
    if err := cmd.Start(); err != nil {
        return err
    }
    // stream frames to ffmpeg to avoid buffering all data in memory
    var writeErr error
    for i := range nv12Frames {
        if _, writeErr = w.Write(nv12Frames[i]); writeErr != nil {
            break
        }
    }
    _ = w.Close()
    if writeErr != nil {
        _ = cmd.Process.Kill()
        _ = cmd.Wait()
        return fmt.Errorf("memvid: pipe write failed after %d frames: %w", len(nv12Frames), writeErr)
    }
    done := make(chan error, 1)
    go func() { done <- cmd.Wait() }()
    select {
    case err := <-done:
        if err != nil {
            return fmt.Errorf("memvid: ffmpeg failed: %w: %s", err, serr.String())
        }
        return nil
    case <-ctx.Done():
        _ = cmd.Process.Kill()
        <-done
        return ctx.Err()
    case <-time.After(10 * time.Minute):
        _ = cmd.Process.Kill()
        <-done
        return fmt.Errorf("memvid: ffmpeg timed out")
    }
}

func envBoolLocal(key string, def bool) bool {
    v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
    if v == "" {
        return def
    }
    switch v {
    case "0", "false", "no", "off":
        return false
    case "1", "true", "yes", "on":
        return true
    default:
        return def
    }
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
