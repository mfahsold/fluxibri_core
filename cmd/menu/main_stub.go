// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

func RunE() error {
	return fmt.Errorf("menu requires cgo; build with CGO_ENABLED=1")
}

func main() {
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintf(os.Stderr, "init logger: %v\n", err)
		os.Exit(1)
	}
	defer logging.Shutdown()

	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
