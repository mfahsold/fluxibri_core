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
		fmt.Fprintf(os.Stderr, "Usage: %s <command> [key]\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Commands:\n")
		fmt.Fprintf(os.Stderr, "  make_jobs              - Get MAKE_JOBS value (0 = auto-detect)\n")
		fmt.Fprintf(os.Stderr, "  cmake_parallel_level   - Get CMAKE_BUILD_PARALLEL_LEVEL value\n")
		fmt.Fprintf(os.Stderr, "  get <key>              - Get any Viper config value by key\n")
		fmt.Fprintf(os.Stderr, "  registry               - Get REGISTRY value (Docker registry URL)\n")
		fmt.Fprintf(os.Stderr, "  redis_host             - Get REDIS_HOST value\n")
		fmt.Fprintf(os.Stderr, "  redis_port             - Get REDIS_PORT value\n")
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
	case "get":
		// Generic getter: config_helper get SOME_KEY
		if len(os.Args) < 3 {
			fmt.Fprintf(os.Stderr, "Error: 'get' requires a key argument\n")
			fmt.Fprintf(os.Stderr, "Usage: %s get <KEY>\n", os.Args[0])
			os.Exit(1)
		}
		key := os.Args[2]
		value := config.GetStringWithFallback(key, "")
		fmt.Print(value)
	case "registry":
		// Shortcut for REGISTRY (Docker registry URL)
		registry := config.GetStringWithFallback("REGISTRY", "localhost:5000")
		fmt.Print(registry)
	case "redis_host":
		// Shortcut for REDIS_HOST
		host := config.GetStringWithFallback("REDIS_HOST", "localhost")
		fmt.Print(host)
	case "redis_port":
		// Shortcut for REDIS_PORT
		port := config.GetStringWithFallback("REDIS_PORT", "6379")
		fmt.Print(port)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		os.Exit(1)
	}
}
