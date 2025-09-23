// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ringbuffer

import "testing"

func TestRingBuffer(t *testing.T) {
	r := New[int](3)
	r.Add(1)
	r.Add(2)
	if got := r.Items(); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("unexpected items %v", got)
	}
	r.Add(3)
	r.Add(4)
	got := r.Items()
	expected := []int{2, 3, 4}
	for i, v := range expected {
		if got[i] != v {
			t.Fatalf("expected %v got %v", expected, got)
		}
	}
}
