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
// inside the Go CLI when preparing to launch the TUI. It builds the CLI binary
// (unless skipped), installs prerequisites via `fluxibri install --yes`, reruns
// the strict environment check, and pre-builds Docker images without launching
// the stack. Output is tee'd to stdout and a timestamped log file under logs/.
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

	exePath, err := getExecutable()
	if err != nil || exePath == "" {
		exePath = os.Args[0]
	}

	if !skipBuild {
		fmt.Fprintln(multi, "Step 1/4: Building fluxibri CLI")
		cmd := execCommand("go", "build", "-tags", "llama", "-o", "fluxibri", "./cmd/fluxibri")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
		cmd.Stdout = multi
		cmd.Stderr = multi
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("tui preflight: go build failed (see %s): %w", logPath, err)
		}
		fmt.Fprintln(multi, "✔ CLI build ready")
	} else {
		fmt.Fprintln(multi, "⚠️  Skipping CLI build (--preflight-skip-build)")
	}

	fmt.Fprintln(multi, "Step 2/4: Installing prerequisites")
	installCmd := execCommand(exePath, "install", "--yes")
	installCmd.Stdout = multi
	installCmd.Stderr = multi
	installCmd.Env = os.Environ()
	if err := installCmd.Run(); err != nil {
		return fmt.Errorf("tui preflight: install failed (see %s): %w", logPath, err)
	}
	fmt.Fprintln(multi, "✔ Prerequisites installed")

	if !skipCheck {
		fmt.Fprintln(multi, "Step 3/4: Verifying environment")
		checkCmd := execCommand(exePath, "check", "--strict", "-v")
		checkCmd.Stdout = multi
		checkCmd.Stderr = multi
		checkCmd.Env = os.Environ()
		if err := checkCmd.Run(); err != nil {
			return fmt.Errorf("tui preflight: check failed (see %s): %w", logPath, err)
		}
		fmt.Fprintln(multi, "✔ Environment verified")
	} else {
		fmt.Fprintln(multi, "⚠️  Skipping environment verification (--preflight-skip-check)")
	}

	if !skipStackBuild {
		fmt.Fprintln(multi, "Step 4/4: Building stack images")
		buildCmd := execCommand(exePath, "install", "stack", "--mode", "docker", "--build", "--compose=false", "--push=false", "-v")
		buildCmd.Stdout = multi
		buildCmd.Stderr = multi
		buildCmd.Env = os.Environ()
		if err := buildCmd.Run(); err != nil {
			return fmt.Errorf("tui preflight: stack build failed (see %s): %w", logPath, err)
		}
		fmt.Fprintln(multi, "✔ Stack images built")
	} else {
		fmt.Fprintln(multi, "⚠️  Skipping stack image build (--preflight-skip-stack-build)")
	}

	elapsed := time.Since(start).Round(100 * time.Millisecond)
	fmt.Fprintf(multi, "Preflight complete in %s. Launch the menu with 'fluxibri up'.\n", elapsed)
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
