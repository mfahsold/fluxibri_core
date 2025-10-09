// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func main() {
	// Run the example usage demonstration
	config.ExampleUsage()

	// Demonstrate partial validation
	config.ExamplePartialValidation()

	// Demonstrate production usage
	if err := config.ValidateCurrentConfig(); err != nil {
		panic(err)
	}
}
