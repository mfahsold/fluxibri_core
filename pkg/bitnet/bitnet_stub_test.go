// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !bitnet

package bitnet

import "testing"

// With the native BitNet backend disabled (no -tags=bitnet), the stub should
// report ErrUnavailable from all entry points.
func TestStubUnavailable(t *testing.T) {
	ctx, err := Init("/does/not/matter")
	if err == nil || err != ErrUnavailable || ctx != nil {
		t.Fatalf("expected ErrUnavailable and nil ctx, got ctx=%v err=%v", ctx, err)
	}

	var c Context
	if err := c.Generate("prompt", func(string) bool { return true }); err != ErrUnavailable {
		t.Fatalf("expected ErrUnavailable from Generate, got %v", err)
	}

	// Close should be a no-op
	c.Close()
}
