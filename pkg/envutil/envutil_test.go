// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package envutil

import "testing"

func TestGet(t *testing.T) {
	t.Setenv("FOO", "bar")
	if v := Get("FOO", ""); v != "bar" {
		t.Fatalf("got %q want bar", v)
	}
	if v := Get("MISSING", "def"); v != "def" {
		t.Fatalf("got %q want def", v)
	}
}

func TestInt(t *testing.T) {
	t.Setenv("NUM", "42")
	if v := Int("NUM", 1); v != 42 {
		t.Fatalf("got %d want 42", v)
	}
	if v := Int("MISSING_INT", 7); v != 7 {
		t.Fatalf("got %d want 7", v)
	}
	t.Setenv("BAD_INT", "oops")
	if v := Int("BAD_INT", 5); v != 5 {
		t.Fatalf("got %d want 5", v)
	}
}
