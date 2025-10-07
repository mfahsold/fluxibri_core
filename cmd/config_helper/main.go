// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage confighelper

//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <command>\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Commands:\n")
		fmt.Fprintf(os.Stderr, "  make_jobs              - Get MAKE_JOBS value (0 = auto-detect)\n")
		fmt.Fprintf(os.Stderr, "  cmake_parallel_level   - Get CMAKE_BUILD_PARALLEL_LEVEL value\n")
		os.Exit(1)
	}

	// Load config once
	config.LoadAll()

	command := os.Args[1]
	switch command {
	case "make_jobs":
		jobs := config.MakeJobs()
		fmt.Print(jobs)
	case "cmake_parallel_level":
		level := config.CMakeBuildParallelLevel()
		fmt.Print(level)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		os.Exit(1)
	}
}
