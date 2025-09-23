// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package simpleworker

import (
	"context"
	"testing"
)

// Ensure the stubbed simpleworker returns a clear error without CGO.
func TestRun_NoCGO(t *testing.T) {
	err := Run(context.Background(), Options{Name: "test"}, nil)
	if err == nil {
		t.Fatalf("expected error from Run without CGO")
	}
}
