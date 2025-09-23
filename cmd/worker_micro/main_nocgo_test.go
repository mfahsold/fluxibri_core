// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package main

import (
	"flag"
	"os"
	"testing"
)

func TestWorkerNameEnvOverride_NoCGO(t *testing.T) {
	t.Setenv("WORKER_NAME", "micr0")
	if got := workerName(); got != "micr0" {
		t.Fatalf("workerName override failed: got %q", got)
	}
}

func TestRunERequiresTLS_NoCGO(t *testing.T) {
	flag.CommandLine = flag.NewFlagSet(t.Name(), flag.ExitOnError)
	os.Args = []string{"worker_micro"}
	if err := RunE(); err == nil {
		t.Fatal("expected TLS configuration error when neither --insecure nor certs provided")
	}
}
