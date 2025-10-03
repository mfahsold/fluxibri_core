// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_vulkan

package memvid

import (
	"bytes"
	"fmt"
	"image/png"
	"os/exec"
	"strings"
	"sync"
)

// SegmentsVulkan decodes segments via ffmpeg using Vulkan HW acceleration. The
// implementation mirrors the CUDA path but relies on the ffmpeg CLI with
// `-hwaccel vulkan`. When a segment has already been materialised in memory it
// is returned immediately; otherwise the Vulkan decoder is invoked and the
// result cached.
func (s *Store) SegmentsVulkan(ids []int) ([]string, error) {
	if s == nil || len(ids) == 0 {
		return nil, nil
	}
	out := make([]string, len(ids))
	type job struct {
		pos int
		idx int
	}
	missing := make([]job, 0, len(ids))
	s.mu.RLock()
	for i, idx := range ids {
		if idx < 0 || idx >= len(s.segments) {
			continue
		}
		seg := s.segments[idx]
		if seg != "" || s.keepText {
			out[i] = seg
			continue
		}
		missing = append(missing, job{pos: i, idx: idx})
	}
	s.mu.RUnlock()
	if len(missing) == 0 {
		return out, nil
	}

	workers := segmentWorkerCount(len(missing))
	jobs := make(chan job)
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range jobs {
				seg, err := s.decodeAndCacheSegmentVulkan(task.idx)
				if err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
				}
				out[task.pos] = seg
			}
		}()
	}

	for _, task := range missing {
		jobs <- task
	}
	close(jobs)
	wg.Wait()

	return out, firstErr
}

func (s *Store) decodeAndCacheSegmentVulkan(idx int) (string, error) {
	if s == nil {
		return "", fmt.Errorf("memvid: nil store")
	}
	s.mu.RLock()
	if idx < 0 || idx >= len(s.segments) {
		s.mu.RUnlock()
		return "", fmt.Errorf("memvid: segment %d out of range", idx)
	}
	seg := s.segments[idx]
	if seg != "" || s.keepText {
		s.mu.RUnlock()
		return seg, nil
	}
	videoPath := s.videoPath
	accel := s.ffmpegAccel
	s.mu.RUnlock()

	decoded, err := decodeFrameVulkan(s.ffmpegPath, videoPath, accel, idx)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	if idx >= 0 && idx < len(s.segments) {
		if s.segments[idx] == "" || s.keepText {
			s.segments[idx] = decoded
		}
	}
	s.mu.Unlock()
	return decoded, nil
}

func decodeFrameVulkan(ffmpegPath, videoPath, accel string, idx int) (string, error) {
	args := []string{"-loglevel", "error"}
	if accel == "" {
		accel = "vulkan"
	}
	// Allow callers to bypass HW accel by setting MEMVID_HWACCEL=none
	if strings.ToLower(accel) != "none" {
		args = append(args, "-hwaccel", accel)
	}
	args = append(args,
		"-i", videoPath,
		"-vf", fmt.Sprintf("select=eq(n\\,%d)", idx),
		"-vframes", "1",
		"-f", "image2pipe",
		"-vcodec", "png",
		"-")
	out, err := exec.Command(ffmpegPath, args...).Output()
	if err != nil {
		return "", err
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		return "", err
	}
	return decodeImage(img), nil
}

func configFFmpegPath() string {
	ff := config.FFMPEGPath()
	if ff != "" {
		return ff
	}
	return "ffmpeg"
}
