// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package main

import (
	"flag"
	"os"
	"testing"

	"github.com/spf13/viper"
)

func TestWorkerNameEnvOverride_NoCGO(t *testing.T) {
	orig := viper.GetString("WORKER_NAME")
	t.Cleanup(func() { viper.Set("WORKER_NAME", orig) })
	viper.Set("WORKER_NAME", "tinybird")
	if got := workerName(); got != "tinybird" {
		t.Fatalf("workerName override failed: got %q", got)
	}
}

func TestRunERequiresTLS_NoCGO(t *testing.T) {
	// Ensure no leftover flags from other tests
	flag.CommandLine = flag.NewFlagSet(t.Name(), flag.ExitOnError)
	os.Args = []string{"worker_small"}
	if err := RunE(); err == nil {
		t.Fatal("expected TLS configuration error when neither --insecure nor certs provided")
	}
}
