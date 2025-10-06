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

	checkModel := func(name string) {
		p := strings.TrimSpace(viper.GetString(name))
		if p == "" {
			errf(name + " not set")
			return
		}
		if _, err := os.Stat(p); err != nil {
			errf(fmt.Sprintf("%s path '%s' missing", name, p))
		}
	}
	checkModel("SMALL_MODEL_PATH")
	if viper.GetString("BIG_MODEL_PATH") != "" {
		checkModel("BIG_MODEL_PATH")
	}

	if _, err := os.Stat("third_party/llama.cpp"); os.IsNotExist(err) {
		errf("llama.cpp submodule missing (run 'git submodule update --init third_party/llama.cpp')")
	}
	arch := runtime.GOARCH
	lib := filepath.Join("third_party", "llama.cpp", "build", arch, "libllama.a")
	if _, err := os.Stat(lib); err != nil {
		errf("libllama.a not found")
	}

	if err := exec.Command(config.PkgConfigBin(), "--exists", "libcurl").Run(); err != nil {
		errf("libcurl development files missing (install libcurl4-openssl-dev)")
	}

	if err := config.CheckLlamaEnv(context.Background()); err != nil {
		errf(err.Error())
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
