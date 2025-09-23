// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package otel

import (
	"context"
	"testing"
	"time"
)

// Ensure StartFromEnv returns a shutdown function under default env.
func TestStartFromEnv(t *testing.T) {
	shutdown, err := StartFromEnv()
	if err != nil {
		t.Fatalf("StartFromEnv: %v", err)
	}
	if shutdown == nil {
		t.Fatalf("shutdown is nil")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
