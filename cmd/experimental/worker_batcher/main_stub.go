//go:build !batcherproto

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
)

// RunE provides a placeholder when the batcherproto build tag is not enabled.
func RunE() error {
	return errors.New("worker_batcher requires the batcherproto build tag")
}

func main() {
	if err := RunE(); err != nil {
		panic(err)
	}
}
