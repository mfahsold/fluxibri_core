// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ringbuffer

// RingBuffer stores a fixed number of items in FIFO order.
type RingBuffer[T any] struct {
	buf   []T
	start int
	size  int
}

// New returns a RingBuffer with the given capacity.
func New[T any](capacity int) *RingBuffer[T] {
	if capacity <= 0 {
		panic("capacity must be positive")
	}
	return &RingBuffer[T]{buf: make([]T, capacity)}
}

// Add inserts v and drops the oldest element when full.
func (r *RingBuffer[T]) Add(v T) {
	if r.size < len(r.buf) {
		r.buf[(r.start+r.size)%len(r.buf)] = v
		r.size++
		return
	}
	r.buf[r.start] = v
	r.start = (r.start + 1) % len(r.buf)
}

// Items returns the buffered values in order from oldest to newest.
func (r *RingBuffer[T]) Items() []T {
	out := make([]T, r.size)
	for i := 0; i < r.size; i++ {
		out[i] = r.buf[(r.start+i)%len(r.buf)]
	}
	return out
}
