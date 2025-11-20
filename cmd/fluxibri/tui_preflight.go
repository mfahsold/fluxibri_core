// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

//lint:file-ignore U1000 Preflight experimental actions not yet referenced

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/viper"
	"golang.org/x/term"
)

// copyEnvExample copies .env.example to .env with defaults for first-run setup.
// Implements KISS principle by reducing manual steps during initial setup.
func copyEnvExample() error {
	src, err := os.Open(".env.example")
	if err != nil {
		return fmt.Errorf("failed to open .env.example: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(".env")
	if err != nil {
		return fmt.Errorf("failed to create .env: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("failed to copy .env.example to .env: %w", err)
	}

	return nil
}

// runTUIPreflight mirrors scripts/checks/tui_preflight.sh so developers can stay
// inside the Go CLI when preparing to launch the TUI. It verifies required artefacts
// without performing builds. Output is tee'd to stdout and a timestamped log file under logs/.
func runTUIPreflight() error {
	start := time.Now()
	if err := os.MkdirAll("logs", 0o755); err != nil {
		return err
	}
	logPath := filepath.Join("logs", fmt.Sprintf("tui_preflight_%s.log", time.Now().Format("20060102-150405")))
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()

	multi := io.MultiWriter(os.Stdout, logFile)
	fmt.Fprintf(multi, "▶ Fluxibri TUI preflight — log: %s\n", logPath)

	// Check if builds are present
	if _, err := os.Stat("fluxibri"); os.IsNotExist(err) {
		return fmt.Errorf("fluxibri CLI not found. Run './scripts/quickstart.sh --build-only' to rebuild the binary")
	}
	_, _ = fmt.Fprintln(multi, "✔ CLI binary present")

	// Check llama libs
	// Use runtime.GOARCH (matches binary architecture) instead of os.Getenv("GOARCH") (empty env var)
	// This ensures we check the correct path (build/arm64 on ARM, build/amd64 on x86) regardless of environment
	arch := runtime.GOARCH
	libdir := filepath.Join("third_party", "llama.cpp", "build", arch)
	libs := []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"}
	for _, lib := range libs {
		libPath := filepath.Join(libdir, lib)
		if _, err := os.Stat(libPath); os.IsNotExist(err) {
			return fmt.Errorf("llama library %s not found in %s. Run './scripts/quickstart.sh --build-only' to rebuild llama.cpp", lib, libdir)
		}
	}
	_, _ = fmt.Fprintln(multi, "✔ Llama libraries present")

	// Check llama_env.sh
	if _, err := os.Stat("config/env/llama_env.sh"); os.IsNotExist(err) {
		return fmt.Errorf("config/env/llama_env.sh not found. Run './scripts/quickstart.sh --build-only' to regenerate CGO flags")
	}
	_, _ = fmt.Fprintln(multi, "✔ Llama environment file present")

	// Check .env - auto-create from .env.example if missing (KISS principle)
	if _, err := os.Stat(".env"); os.IsNotExist(err) {
		_, _ = fmt.Fprintln(multi, "⚠ .env file not found, creating from .env.example...")
		if err := copyEnvExample(); err != nil {
			return fmt.Errorf(".env file not found and auto-creation failed: %w. Run './scripts/quickstart.sh --prepare-only' manually", err)
		}
		_, _ = fmt.Fprintln(multi, "✔ Created .env from .env.example")
	} else {
		_, _ = fmt.Fprintln(multi, "✔ Environment file present")
	}

	elapsed := time.Since(start).Round(100 * time.Millisecond)
	_, _ = fmt.Fprintf(multi, "Preflight complete in %s. Launch './fluxibri up' to start the stack.\n", elapsed)
	return nil
}

// runQuickUpAction prepares role/controller defaults, optionally runs the Quick
// Up wizard to capture parameters, and then executes either the interactive TUI
// or the headless quick-up path based on interactivity. It returns the latest
// role/controller/platform values so callers can persist them across loops.
func runQuickUpAction(nonInteractive bool, verbose bool, role, controller, platforms string) (string, string, string, error) {
	if role == "" {
		role = viper.GetString("FLUXIBRI_ROLE")
	}
	if controller == "" {
		controller = viper.GetString("FLUXIBRI_CONTROLLER")
	}
	if platforms == "" {
		platforms = viper.GetString("FLUXIBRI_PLATFORMS")
	}
	platforms = normalizeStackPlatforms(platforms)

	if nonInteractive || viper.GetString("FLUXIBRI_NONINTERACTIVE") == "1" || !term.IsTerminal(int(os.Stdout.Fd())) {
		// For non-interactive mode (--quick, --non-interactive), always enable verbose output
		// so users can see progress in the console
		return role, controller, platforms, runQuickUp(true, nonInteractive, role, controller, platforms)
	}

	if r, c, p, em, err := runQuickUpWizard(role, controller, platforms); err == nil {
		role, controller, platforms = r, c, p
		applyEnergyMode(em)
	}
	platforms = normalizeStackPlatforms(platforms)
	if err := runQuickUpTUI(role, controller, platforms); err != nil {
		return role, controller, platforms, err
	}
	return role, controller, platforms, nil
}
