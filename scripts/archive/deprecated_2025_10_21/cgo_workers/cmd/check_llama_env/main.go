//go:build ignore
//go:build ignore
//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func RunE(ctx context.Context) error {
	return config.CheckLlamaEnv(ctx)
}

func main() {
	if err := RunE(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
