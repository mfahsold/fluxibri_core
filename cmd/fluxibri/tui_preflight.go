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
	"time"

	"golang.org/x/term"
)

var getExecutable = os.Executable

// runTUIPreflight mirrors scripts/checks/tui_preflight.sh so developers can stay
// inside the Go CLI when preparing to launch the TUI. It checks for required artifacts
// without performing builds. Output is tee'd to stdout and a timestamped log file under logs/.
func runTUIPreflight(skipBuild, skipCheck, skipStackBuild bool) error {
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
		return fmt.Errorf("fluxibri CLI not found. Run './scripts/quickstart.sh' to build it")
	}
	_, _ = fmt.Fprintln(multi, "✔ CLI binary present")

	// Check llama libs
	arch := os.Getenv("GOARCH")
	if arch == "" {
		arch = "amd64" // default
	}
	libdir := filepath.Join("third_party", "llama.cpp", "build", arch)
	libs := []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"}
	for _, lib := range libs {
		libPath := filepath.Join(libdir, lib)
		if _, err := os.Stat(libPath); os.IsNotExist(err) {
			return fmt.Errorf("llama library %s not found in %s. Run './scripts/quickstart.sh' to build it", lib, libdir)
		}
	}
	_, _ = fmt.Fprintln(multi, "✔ Llama libraries present")

	// Check llama_env.sh
	if _, err := os.Stat("local_env/llama_env.sh"); os.IsNotExist(err) {
		return fmt.Errorf("local_env/llama_env.sh not found. Run './scripts/quickstart.sh' to generate it")
	}
	_, _ = fmt.Fprintln(multi, "✔ Llama environment file present")

	// Check .env
	if _, err := os.Stat(".env"); os.IsNotExist(err) {
		return fmt.Errorf(".env file not found. Run './scripts/quickstart.sh' to create it")
	}
	_, _ = fmt.Fprintln(multi, "✔ Environment file present")

	elapsed := time.Since(start).Round(100 * time.Millisecond)
	_, _ = fmt.Fprintf(multi, "Preflight complete in %s. All prerequisites present. TUI can start the stack.\n", elapsed)
	return nil
}

// runQuickUpAction prepares role/controller defaults, optionally runs the Quick
// Up wizard to capture parameters, and then executes either the interactive TUI
// or the headless quick-up path based on interactivity. It returns the latest
// role/controller/platform values so callers can persist them across loops.
func runQuickUpAction(nonInteractive bool, verbose bool, role, controller, platforms string) (string, string, string, error) {
	if role == "" {
		role = os.Getenv("FLUXIBRI_ROLE")
	}
	if controller == "" {
		controller = os.Getenv("FLUXIBRI_CONTROLLER")
	}
	if platforms == "" {
		platforms = os.Getenv("FLUXIBRI_PLATFORMS")
	}

	if nonInteractive || os.Getenv("FLUXIBRI_NONINTERACTIVE") == "1" || !term.IsTerminal(int(os.Stdout.Fd())) {
		return role, controller, platforms, runQuickUp(verbose, role, controller, platforms)
	}

	if r, c, p, em, err := runQuickUpWizard(role, controller, platforms); err == nil {
		role, controller, platforms = r, c, p
		applyEnergyMode(em)
	}
	if err := runQuickUpTUI(role, controller, platforms); err != nil {
		return role, controller, platforms, err
	}
	return role, controller, platforms, nil
}
