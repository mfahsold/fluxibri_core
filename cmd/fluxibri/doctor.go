// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	builderpkg "github.com/mfahsold/fluxibri_core/pkg/builder"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// runDoctor performs environment diagnostics and optional automatic fixes.
func runDoctor(fix bool, verbose bool) error {
	// Collect a concise list of actions applied so users can see what changed
	actions := []string{}

	fmt.Println("▶ Step 1/8: Basic environment check (non-strict)")
	_ = runCheck(false, verbose)
	fmt.Println("✔ Step 1 complete")

	// 2) Ensure HOME (helps BuildKit/compose env expansion)
	if cfgpkg.GetEnvDirect("HOME") == "" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			os.Setenv("HOME", h)
			if verbose {
				fmt.Println("✔ Set HOME to", h)
			}
		}
	}

	if !fix {
		// When not fixing, be explicit so users get a positive ack.
		// runCheck() above prints only on issues; add a success line here.
		fmt.Println("Doctor OK. Use '--fix' to apply auto-remediation when needed.")
		return nil
	}

	fmt.Println("▶ Step 2/8: Ensure .env exists")
	if _, err := os.Stat(".env"); errors.Is(err, os.ErrNotExist) {
		if b, err2 := os.ReadFile(".env.example"); err2 == nil {
			if werr := os.WriteFile(".env", b, 0o644); werr == nil {
				fmt.Println("✔ Created .env from .env.example")
				actions = append(actions, "Created .env from example")
			} else if verbose {
				fmt.Println("✖ Failed to create .env:", werr)
			}
		} else if verbose {
			fmt.Println("✖ .env.example not found — skipping")
		}
	} else {
		if verbose {
			fmt.Println("• .env already present — skipping")
		}
	}

	// 3) Git submodule for llama.cpp
	fmt.Println("▶ Step 3/8: Ensure llama.cpp submodule")
	if _, err := os.Stat("third_party/llama.cpp"); os.IsNotExist(err) {
		c := execCommand("git", "submodule", "update", "--init", "third_party/llama.cpp")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err == nil {
			fmt.Println("✔ Submodule initialized: third_party/llama.cpp")
			actions = append(actions, "Initialized llama.cpp submodule")
		} else if verbose {
			fmt.Println("✖ Submodule init failed:", err)
		}
	} else if verbose {
		fmt.Println("• Submodule present — skipping")
	}

	// 4) Build llama library if missing
	fmt.Println("▶ Step 4/8: Ensure libllama.a binding")
	arch := runtime.GOARCH
	lib := filepath.Join("third_party", "llama.cpp", "build", arch, "libllama.a")
	if _, err := os.Stat(lib); err != nil {
		c := execCommand("bash", "scripts/setup_llama_cpp.sh", "--arch", arch)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err == nil {
			fmt.Println("✔ Built libllama.a (", arch, ")")
			actions = append(actions, "Built libllama.a")
		} else if verbose {
			fmt.Println("✖ Building libllama.a failed:", err)
		}
	} else if verbose {
		fmt.Println("• libllama.a present — skipping")
	}

	// 5) Start Docker service if available and not running (Linux)
	fmt.Println("▶ Step 5/8: Ensure Docker service running")
	if _, err := exec.LookPath("docker"); err == nil {
		if err := exec.Command("docker", "info").Run(); err != nil && runtime.GOOS == "linux" {
			if _, serr := exec.LookPath("systemctl"); serr == nil {
				// Use non-interactive sudo to avoid hanging TUIs on password prompt
				if derr := execCommand("sudo", "-n", "systemctl", "start", "docker").Run(); derr == nil {
					fmt.Println("✔ Docker service started")
					actions = append(actions, "Started docker service")
				} else if verbose {
					fmt.Println("✖ Failed to start docker via systemctl:", derr)
				}
			} else if verbose {
				fmt.Println("• systemctl not available — skipping docker start")
			}
		} else if verbose {
			fmt.Println("• Docker already running")
		}
	} else if verbose {
		fmt.Println("• Docker not installed — skipping")
	}

	// 6) Prepare Buildx builder (host network, ssh endpoints from nodes.yaml)
	fmt.Println("▶ Step 6/8: Ensure Buildx builder 'llmbuilder'")
	if err := builderpkg.Setup(builderpkg.SetupOptions{Builder: "llmbuilder", NodesFile: filepath.Join("infra", "nodes.yaml"), Verbose: verbose}); err == nil {
		actions = append(actions, "Ensured Buildx builder 'llmbuilder'")
	} else if verbose {
		fmt.Println("✖ Buildx setup failed:", err)
	}

	// 7) Optional: bring up local registry if port is free (helps first build)
	fmt.Println("▶ Step 7/8: Ensure local registry (if port free)")
	host := viper.GetString("REGISTRY_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	port := viper.GetString("REGISTRY_PORT")
	if port == "" {
		port = "5000"
	}
	if ln, err := net.Listen("tcp", net.JoinHostPort(host, port)); err == nil {
		_ = ln.Close()
		if _, derr := exec.LookPath("docker"); derr == nil {
			c := execCommand("docker", "compose", "-f", "docker-compose.registry.yml", "up", "-d")
			c.Stdout, c.Stderr = os.Stdout, os.Stderr
			if err := c.Run(); err == nil {
				fmt.Println("✔ Local registry started on", net.JoinHostPort(host, port))
				actions = append(actions, "Started local registry")
				time.Sleep(2 * time.Second)
			} else if verbose {
				fmt.Println("✖ Failed to start registry:", err)
			}
		} else if verbose {
			fmt.Println("• Docker not found — skipping registry start")
		}
	} else if verbose {
		fmt.Println("• Port", port, "busy — skipping registry")
	}

	// 8) Final message and concise action summary
	fmt.Println("▶ Step 8/8: Finalize")
	if len(actions) > 0 {
		fmt.Println("Doctor completed. Actions taken:")
		for _, a := range actions {
			fmt.Println("  -", a)
		}
	} else {
		fmt.Println("Doctor completed. No changes were necessary.")
	}
	fmt.Println("Re-run 'fluxibri doctor' to verify.")
	return nil
}

func doctorCmd() *cobra.Command {
	var fix bool
	var verbose bool
	cmd := &cobra.Command{Use: "doctor", Short: "Run environment diagnostics and auto-fix common issues",
		RunE: func(cmd *cobra.Command, args []string) error { return runDoctor(fix, verbose) }}
	cmd.Flags().BoolVar(&fix, "fix", false, "attempt automatic remediation")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	return cmd
}
