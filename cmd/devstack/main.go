package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/spf13/cobra"
)

var (
	buildImages    bool
	dryRun         bool
	rebuildBinding bool
	webui          bool
	autoDownload   bool
	checkOnly      bool
)

func sourceEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "export ") {
			parts := strings.SplitN(strings.TrimPrefix(line, "export "), "=", 2)
			if len(parts) == 2 {
				k := parts[0]
				v := strings.Trim(parts[1], "\"")
				os.Setenv(k, v)
			}
		}
	}
	return scanner.Err()
}

// runCheck mirrors scripts/check_prereqs.sh so the helper can verify
// the environment before any service starts.
func runCheck(ctx context.Context) error {
	if err := config.CheckPrerequisites(ctx); err != nil {
		return err
	}

	arch := runtime.GOARCH
	dir := filepath.Join("third_party", "llama.cpp", "build", arch)
	envFile := filepath.Join("local_env", "llama_env.sh")
	info, err := os.Stat(envFile)
	if err != nil {
		return fmt.Errorf("%s missing", envFile)
	}
	bases := []string{"libllama", "libggml-cpu", "libggml", "libggml-base"}
	for _, b := range bases {
		for _, ext := range []string{".a", ".so"} {
			file := filepath.Join(dir, b+ext)
			fi, err := os.Stat(file)
			if err == nil {
				if info.ModTime().Before(fi.ModTime()) {
					return fmt.Errorf("%s older than %s", envFile, file)
				}
				break
			}
		}
	}

	for _, t := range []string{"docker", "docker.io"} {
		if p, err := exec.LookPath(t); err == nil {
			_ = p
			goto gccCheck
		}
	}
	return fmt.Errorf("docker not found")

gccCheck:
	if _, err := exec.LookPath("gcc"); err != nil {
		return fmt.Errorf("gcc not found: %w", err)
	}
	if _, err := exec.LookPath(config.PkgConfigBin()); err != nil {
		return fmt.Errorf("%s not found", config.PkgConfigBin())
	}
	if err := exec.Command(config.PkgConfigBin(), "--exists", "llama").Run(); err != nil {
		return fmt.Errorf("llama.pc missing: %w", err)
	}
	for _, v := range []string{"CGO_CFLAGS", "CGO_LDFLAGS"} {
		if os.Getenv(v) == "" {
			return fmt.Errorf("%s unset; source %s", v, envFile)
		}
	}
	return nil
}

// run compiles fluxibri on demand and launches `devstack`. The environment
// variables `FLUXIBRI_DIR` and `FLUXIBRI_LOADENV_DIR` override the default
// locations of the CLI and `cmd/loadenv` helper.
func run(cmd *cobra.Command, args []string) error {
	if checkOnly {
		if err := runCheck(cmd.Context()); err != nil {
			return err
		}
		return nil
	}
	base, _ := filepath.Abs(".")
	fluxi := filepath.Join(base, "cmd", "fluxibri")
	if dir := os.Getenv("FLUXIBRI_DIR"); dir != "" {
		fluxi = dir
	}
	if _, err := os.Stat(fluxi); err != nil {
		if _, binErr := exec.LookPath("fluxibri"); binErr != nil {
			return fmt.Errorf("fluxibri CLI not found. Build it with 'go build -o fluxibri ./cmd/fluxibri' and add it to your PATH or run ./fluxibri")
		}
		return fmt.Errorf("%s not found", fluxi)
	}

	if os.Getenv("CGO_CFLAGS") == "" || os.Getenv("CGO_LDFLAGS") == "" {
		goBin, _ := exec.LookPath(config.GoBinary())
		loadenvDir := filepath.Join(base, "cmd", "loadenv")
		if d := os.Getenv("FLUXIBRI_LOADENV_DIR"); d != "" {
			loadenvDir = d
		}
		lcmd := exec.Command(goBin, "run", "-C", loadenvDir, ".")
		lcmd.Stdout = os.Stdout
		lcmd.Stderr = os.Stderr
		if err := lcmd.Run(); err != nil {
			return err
		}
		envFile := filepath.Join(loadenvDir, "local_env", "llama_env.sh")
		if err := sourceEnv(envFile); err != nil {
			return err
		}
	}
	cmdArgs := []string{"run", "-C", fluxi, ".", "devstack"}
	if buildImages {
		cmdArgs = append(cmdArgs, "--build-images")
	}
	if dryRun {
		cmdArgs = append(cmdArgs, "--dry-run")
	}
	if autoDownload {
		cmdArgs = append(cmdArgs, "--auto-download")
	}
	if rebuildBinding {
		cmdArgs = append(cmdArgs, "--rebuild-binding")
	}
	if webui {
		cmdArgs = append(cmdArgs, "--webui")
	}
	cmdArgs = append(cmdArgs, args...)
	goBin, _ := exec.LookPath(config.GoBinary())

	extraEnv := []string{}
	if v := os.Getenv("GOTOOLCHAIN"); v != "" {
		extraEnv = append(extraEnv, "GOTOOLCHAIN="+v)
	}

	c := exec.Command(goBin, cmdArgs...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	c.Env = append(os.Environ(), extraEnv...)
	return c.Run()
}

func main() {
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintln(os.Stderr, "init logger:", err)
		os.Exit(1)
	}
	defer logging.Logger.Sync()

	root := &cobra.Command{Use: "devstack [fluxi args]", Short: "Start development stack", RunE: run}
	root.Flags().BoolVar(&buildImages, "build-images", false, "build images before startup")
	root.Flags().BoolVar(&buildImages, "build", false, "build images before startup")
	root.Flags().BoolVar(&dryRun, "dry-run", false, "verify without starting")
	root.Flags().BoolVar(&autoDownload, "auto-download", false, "download missing models without prompting")
	root.Flags().BoolVar(&rebuildBinding, "rebuild-binding", false, "force rebuild of libllama.a")
	root.Flags().BoolVar(&webui, "webui", false, "start web UI service")
	root.Flags().BoolVar(&checkOnly, "check", false, "run prerequisite checks and exit")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
