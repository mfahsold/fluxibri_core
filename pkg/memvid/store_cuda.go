// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_cuda

package memvid

import (
	"fmt"
	"sync"
)

// SegmentsCUDA decodes the requested segments using the CUDA hardware path.
// It mirrors Segments but offloads the actual frame decode to the GPU-backed
// pipeline so callers can hydrate large batches without holding the store lock.
func (s *Store) SegmentsCUDA(ids []int) ([]string, error) {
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
				seg, err := s.decodeAndCacheSegmentCUDA(task.idx)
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

func (s *Store) decodeAndCacheSegmentCUDA(idx int) (string, error) {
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
	s.mu.RUnlock()

	data, width, height, err := decodeFrameCUDA(videoPath, idx)
	if err != nil {
		return "", err
	}
	decoded := rgb24ToSegment(data, width, height)
	if decoded == "" {
		return "", fmt.Errorf("memvid: empty residual after cuda decode (id %d)", idx)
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
