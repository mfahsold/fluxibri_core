// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import "testing"

func TestAddPepTalk(t *testing.T) {
	got := AddPepTalk("hello", []string{"cheer"})
	if got != "cheer\nhello" {
		t.Fatalf("unexpected result: %q", got)
	}
	if AddPepTalk("world", nil) != "world" {
		t.Fatalf("empty slice should keep prompt")
	}
}

func TestWrapInFantasy(t *testing.T) {
	got := WrapInFantasy("In a land, %s", "quest")
	if got != "In a land, quest" {
		t.Fatalf("format not applied: %q", got)
	}
	got = WrapInFantasy("A dream", "run")
	if got != "A dream\nrun" {
		t.Fatalf("simple prefix wrong: %q", got)
	}
}

func TestPromptDecorators(t *testing.T) {
	d := PromptDecorators{PepTalk: "go", FantasyWorld: "dream"}
	got := d.Apply("quest")
	if got != "dream\ngo\nquest" {
		t.Fatalf("unexpected decorated prompt: %q", got)
	}
}
