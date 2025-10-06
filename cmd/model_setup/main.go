// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/joho/godotenv"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

func ask(prompt, def string) string {
	fmt.Printf("%s [%s]: ", prompt, def)
	r := bufio.NewReader(os.Stdin)
	ans, _ := r.ReadString('\n')
	ans = strings.TrimSpace(ans)
	if ans == "" {
		return def
	}
	return ans
}

func yes(prompt string) bool {
	ans := strings.ToLower(ask(prompt, "y"))
	return strings.HasPrefix(ans, "y")
}

func run(cmd string, args ...string) error {
	c := exec.Command(cmd, args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}

func RunE() error {
	if err := cfgpkg.LoadAll(); err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	env, _ := godotenv.Read(".env")
	if env == nil {
		env = map[string]string{}
	}

	fmt.Println("Current model configuration:")
	fmt.Println("SMALL_MODEL_REPO:", env["SMALL_MODEL_REPO"])
	fmt.Println("MICRO_MODEL_REPO:", env["MICRO_MODEL_REPO"])
	fmt.Println("BIG_MODEL_REPO:", env["BIG_MODEL_REPO"])
	fmt.Println("ONNX_MODEL_REPO:", env["ONNX_MODEL_REPO"])
	fmt.Println()

	if !yes("Keep these settings?") {
		env["SMALL_MODEL_REPO"] = ask("SMALL_MODEL_REPO", env["SMALL_MODEL_REPO"])
		env["MICRO_MODEL_REPO"] = ask("MICRO_MODEL_REPO", env["MICRO_MODEL_REPO"])
		env["BIG_MODEL_REPO"] = ask("BIG_MODEL_REPO", env["BIG_MODEL_REPO"])
		env["ONNX_MODEL_REPO"] = ask("ONNX_MODEL_REPO", env["ONNX_MODEL_REPO"])
	}

	if err := godotenv.Write(env, ".env"); err != nil {
		return fmt.Errorf("cannot write .env: %w", err)
	}

	if yes("Download missing models now?") {
		args := []string{"run", "./cmd/download_models_env"}
		if strings.TrimSpace(viper.GetString("VERIFY_MODEL_HEADER")) == "1" || viper.GetBool("VERIFY_MODEL_HEADER") {
			args = append(args, "--verify-header")
		}
		if err := run("go", args...); err != nil {
			fmt.Fprintln(os.Stderr, "download failed:", err)
		}
	}

	arch := runtime.GOARCH
	lib := fmt.Sprintf("third_party/llama.cpp/build/%s/libllama.a", arch)
	if _, err := os.Stat(lib); err != nil {
		if yes("Build libllama.a now?") {
			if _, err := os.Stat("third_party/llama.cpp"); os.IsNotExist(err) {
				fmt.Fprintln(os.Stderr, "llama.cpp submodule missing. Run 'git submodule update --init third_party/llama.cpp'")
				return nil
			}
			if err := run("scripts/setup_llama_cpp.sh", "--arch", arch); err != nil {
				fmt.Fprintln(os.Stderr, "build failed:", err)
			}
		}
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
