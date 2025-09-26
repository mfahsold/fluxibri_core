// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
)

func runEnvInfo(cmd *cobra.Command, args []string) {
	fmt.Printf("go version: ")
	if out, err := exec.Command(config.GoBinary(), "version").Output(); err == nil {
		fmt.Print(string(out))
	} else {
		fmt.Println("go not found")
	}

	release := runtime.GOOS
	if data, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				release = strings.Trim(line[len("PRETTY_NAME="):], "\"")
				break
			}
		}
	}
	fmt.Printf("os release: %s\n", release)

	cpu := "unknown"
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "model name") {
					if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
						cpu = strings.TrimSpace(parts[1])
						break
					}
				}
			}
		}
	}
	if cpu == "unknown" {
		if out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil {
			cpu = strings.TrimSpace(string(out))
		}
	}
	fmt.Printf("cpu: %s\n", cpu)

	fmt.Print("docker: ")
	if out, err := exec.Command("docker", "--version").Output(); err == nil {
		fmt.Print(string(out))
	} else {
		fmt.Println("docker not found")
	}

	vars := []string{"SMALL_MODEL_PATH", "BIG_MODEL_PATH", "MICRO_MODEL_PATH", "MODEL_CACHE"}
	for _, v := range vars {
		fmt.Printf("%s=%s\n", v, os.Getenv(v))
	}
}
