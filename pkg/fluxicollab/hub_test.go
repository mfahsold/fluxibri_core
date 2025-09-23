// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package fluxicollab

import "testing"

func TestHubBroadcast(t *testing.T) {
	h := NewHub()
	c1, cancel1 := h.Subscribe("a")
	c2, _ := h.Subscribe("b")
	if n := h.Subscribers(); n != 2 {
		t.Fatalf("expected 2 subs, got %d", n)
	}
	h.Broadcast("hi")
	if msg := <-c1; msg != "hi" {
		t.Fatalf("unexpected message %q", msg)
	}
	if msg := <-c2; msg != "hi" {
		t.Fatalf("unexpected message %q", msg)
	}
	cancel1()
	if n := h.Subscribers(); n != 1 {
		t.Fatalf("expected 1 sub, got %d", n)
	}
	h.Broadcast("bye")
	if msg := <-c2; msg != "bye" {
		t.Fatalf("unexpected message %q", msg)
	}
}
