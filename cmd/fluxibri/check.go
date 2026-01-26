// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
	"github.com/spf13/viper"
	"golang.org/x/term"
)

func versionCmp(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		ai, bi := 0, 0
		if i < len(as) {
			fmt.Sscanf(as[i], "%d", &ai)
		}
		if i < len(bs) {
			fmt.Sscanf(bs[i], "%d", &bi)
		}
		if ai > bi {
			return 1
		}
		if ai < bi {
			return -1
		}
	}
	return 0
}

func requiredGoVersion() string {
	if v := strings.TrimSpace(viper.GetString("REQUIRED_GO")); v != "" {
		return v
	}
	data, err := os.ReadFile("go.mod")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "go ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "go "))
		}
	}
	return ""
}

func runCheck(strict, verbose bool) error {
	if err := config.LoadAll(); err != nil {
		return err
	}
	config.NormalizeModelEnv()
	needLlama := strings.EqualFold(config.FluxibriBackend(), "llama.cpp")
	missing := false
	msgs := []string{}
	errf := func(msg string) {
		fmt.Fprintln(os.Stderr, "❌", msg)
		if strict {
			msgs = append(msgs, msg)
		}
		missing = true
	}

	reqGo := requiredGoVersion()
	goBin, err := exec.LookPath("go")
	if err != nil {
		errf("'go' not found. Install Go or run scripts/install_go_local.sh")
	} else {
		out, err := exec.Command(goBin, "version").Output()
		if err != nil {
			errf("go version failed")
		} else {
			fields := strings.Fields(string(out))
			if len(fields) >= 3 {
				v := strings.TrimPrefix(fields[2], "go")
				if versionCmp(v, reqGo) < 0 {
					msg := fmt.Sprintf("Go %s+", reqGo)
					if strict {
						errf(msg + " required, found " + v)
					} else {
						fmt.Fprintln(os.Stderr, "⚠️ ", msg, "recommended, found", v)
					}
				}
			}
		}
	}

	need := func(name string) {
		if _, err := exec.LookPath(name); err != nil {
			errf("'" + name + "' not found")
		}
	}
	tools := []string{"ffmpeg", "git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker"}
	for _, t := range tools {
		need(t)
	}

	modelMissing := map[string]string{}
	modelKeys := []string{"SMALL_MODEL_PATH"}
	if strings.TrimSpace(viper.GetString("BIG_MODEL_PATH")) != "" {
		modelKeys = append(modelKeys, "BIG_MODEL_PATH")
	}
	for _, key := range modelKeys {
		path, missingFile, perr := modelPathForCheck(key)
		if perr != nil {
			errf(perr.Error())
		}
		if missingFile && perr == nil {
			modelMissing[key] = path
		}
	}
	if len(modelMissing) > 0 {
		if err := downloadMissingModels(modelMissing); err != nil {
			fmt.Fprintf(os.Stderr, "⚠️  automatic model download failed: %v\n", err)
		}
		recheck := map[string]string{}
		for key, path := range modelMissing {
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				continue
			}
			recheck[key] = path
		}
		modelMissing = recheck
	}
	for key, path := range modelMissing {
		errf(fmt.Sprintf("%s path '%s' missing", key, path))
	}

	if err := exec.Command(config.PkgConfigBin(), "--exists", "libcurl").Run(); err != nil {
		errf("libcurl development files missing (install libcurl4-openssl-dev)")
	}
	if needLlama {
		if _, err := os.Stat("third_party/llama.cpp"); os.IsNotExist(err) {
			errf("llama.cpp submodule missing (run 'git submodule update --init third_party/llama.cpp')")
		}
		arch := runtime.GOARCH
		lib := filepath.Join("third_party", "llama.cpp", "build", arch, "libllama.a")
		if _, err := os.Stat(lib); err != nil {
			errf("libllama.a not found")
		}

		if err := config.CheckLlamaEnv(context.Background()); err != nil {
			errf(err.Error())
		}
	} else if verbose {
		fmt.Fprintln(os.Stderr, "↺ Skipping llama.cpp checks (FLUXIBRI_BACKEND is not 'llama.cpp')")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, "https://github.com", nil)
	if _, err := http.DefaultClient.Do(req); err != nil {
		errf(fmt.Sprintf("network unreachable (github.com): %v", err))
	}

	if missing {
		fmt.Fprintln(os.Stderr, "⚠️  prerequisites missing")
		// Avoid interactive prompts when FLUXIBRI_NONINTERACTIVE=1 is set (e.g., quick tests/CI).
		if term.IsTerminal(int(os.Stdin.Fd())) && viper.GetString("FLUXIBRI_NONINTERACTIVE") == "" {
			if askYes("Run 'fluxibri install --yes' now? [y/N] ") {
				args := []string{os.Args[0], "install", "--yes"}
				if verbose {
					args = append(args, "--verbose")
				}
				c := exec.Command(args[0], args[1:]...)
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				_ = c.Run()
			}
		}
		if strict {
			if len(msgs) == 0 {
				return errors.New("missing prerequisites")
			}
			return fmt.Errorf("missing prerequisites: %s", strings.Join(msgs, "; "))
		}
	}
	if !missing && verbose {
		fmt.Println("Environment OK")
	}
	return nil
}

func modelPathForCheck(key string) (string, bool, error) {
	raw := strings.TrimSpace(viper.GetString(key))
	if raw == "" {
		return "", false, fmt.Errorf("%s not set", key)
	}
	path := os.ExpandEnv(raw)
	info, err := os.Stat(path)
	if err == nil {
		if info.IsDir() {
			return path, true, fmt.Errorf("%s path '%s' is a directory", key, path)
		}
		return path, false, nil
	}
	if os.IsNotExist(err) {
		return path, true, nil
	}
	return path, true, fmt.Errorf("%s path '%s' check failed: %v", key, path, err)
}

func downloadMissingModels(missing map[string]string) error {
	if len(missing) == 0 {
		return nil
	}
	models, err := modelupdate.Load()
	if err != nil {
		return err
	}
	want := map[string]struct{}{}
	for _, p := range missing {
		if p == "" {
			continue
		}
		want[filepath.Clean(p)] = struct{}{}
	}
	subset := make([]modelupdate.Model, 0, len(models))
	for _, m := range models {
		clean := strings.TrimSpace(m.Path)
		if clean == "" {
			continue
		}
		expanded := filepath.Clean(os.ExpandEnv(clean))
		if len(want) == 0 {
			subset = append(subset, m)
			continue
		}
		if _, ok := want[expanded]; ok {
			subset = append(subset, m)
		}
	}
	if len(subset) == 0 {
		if len(models) == 0 {
			return fmt.Errorf("no model repositories configured (set *_MODEL_REPO or *_MODEL_SRC)")
		}
		subset = models
	}
	fmt.Fprintln(os.Stderr, "ℹ️  downloading missing model weights …")
	status := modelupdate.EnsureAll(subset, viper.GetString("MODEL_REGISTRY"), viper.GetBool("VERIFY_MODEL_HEADER"))
	errs := []string{}
	for path, st := range status {
		if st.Error != "" {
			errs = append(errs, fmt.Sprintf("%s: %s", path, st.Error))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}
