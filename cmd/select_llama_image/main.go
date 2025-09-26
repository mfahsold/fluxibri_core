// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/cliutils"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

func main() {
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintln(os.Stderr, "init logger:", err)
		os.Exit(1)
	}
	defer logging.Shutdown()

	img, msg := cliutils.SelectLlamaImage()
	fmt.Fprintln(os.Stderr, msg)
	fmt.Print(img)
}
