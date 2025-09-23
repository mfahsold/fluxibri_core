// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package circuit

import (
	"testing"
	"time"
)

func TestBreaker(t *testing.T) {
	b := New(2, 50*time.Millisecond)
	if !b.Allow("n1") {
		t.Fatal("first check should pass")
	}
	b.RecordFailure("n1")
	if !b.Allow("n1") {
		t.Fatal("after one failure still allowed")
	}
	b.RecordFailure("n1")
	if b.Allow("n1") {
		t.Fatal("should open breaker")
	}
	time.Sleep(60 * time.Millisecond)
	if !b.Allow("n1") {
		t.Fatal("breaker should close after timeout")
	}
}
