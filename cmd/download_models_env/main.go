// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/modelpull"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
)

var noDotenv bool
var verifyHeader bool
var doDownload bool

var alias = map[string]string{
	"SMALL_MODEL_PATH":     "PHI3_PATH",
	"MICRO_MODEL_PATH":     "MICRO_PATH",
	"BIG_MODEL_PATH":       "MISTRAL_PATH",
	"LLAMA31_MODEL_PATH":   "LLAMA31_PATH",
	"QWEN25_MODEL_PATH":    "QWEN25_PATH",
	"CODER_MODEL_PATH":     "QWEN25_CODER_PATH",
	"CODER_ALT_MODEL_PATH": "DEEPSEEK_CODER_PATH",
	"GEMMA2_MODEL_PATH":    "GEMMA2_PATH",
	"LATENT_MODEL_PATH":    "WORKER_MICRO_LATENT_MODEL",
}

var pull = modelpull.Pull
var quiet bool

type pair struct {
	repoVar string
	pathVar string
}

var pairs = []pair{
	{"SMALL_MODEL_REPO", "SMALL_MODEL_PATH"},
	{"MICRO_MODEL_REPO", "MICRO_MODEL_PATH"},
	{"BIG_MODEL_REPO", "BIG_MODEL_PATH"},
	{"LLAMA31_MODEL_REPO", "LLAMA31_MODEL_PATH"},
	{"QWEN25_MODEL_REPO", "QWEN25_MODEL_PATH"},
	{"CODER_MODEL_REPO", "CODER_MODEL_PATH"},
	{"CODER_ALT_MODEL_REPO", "CODER_ALT_MODEL_PATH"},
	{"GEMMA2_MODEL_REPO", "GEMMA2_MODEL_PATH"},
	{"ONNX_MODEL_REPO", "ONNX_MODEL_PATH"},
	{"LATENT_MODEL_REPO", "LATENT_MODEL_PATH"},
}

func envPath(key string) string {
	val := strings.TrimSpace(viper.GetString(key))
	if val == "" {
		val = strings.TrimSpace(config.GetEnvDirect(key))
	}
	if val == "" {
		return ""
	}
	return os.ExpandEnv(val)
}

func targetPath(varName, repo string) string {
	if val := envPath(varName); val != "" {
		return val
	}
	if dir := envPath(alias[varName]); dir != "" {
		if strings.HasSuffix(dir, ".gguf") || strings.HasSuffix(dir, ".onnx") {
			return dir
		}
		name := filepath.Base(repo)
		if !strings.HasSuffix(name, ".gguf") && !strings.HasSuffix(name, ".onnx") {
			name += ".gguf"
		}
		return filepath.Join(dir, name)
	}
	cache := envPath("MODEL_CACHE")
	if cache == "" {
		if home, err := os.UserHomeDir(); err == nil {
			cache = filepath.Join(home, "fluxibri-models")
		} else {
			cache = "/tmp/fluxibri-models"
		}
	}
	name := filepath.Base(repo)
	if !strings.HasSuffix(name, ".gguf") && !strings.HasSuffix(name, ".onnx") {
		name += ".gguf"
	}
	return filepath.Join(cache, name)
}

func download(repoVar, pathVar string) error {
	repo := envPath(repoVar)
	if repo == "" {
		return nil
	}
	dest := targetPath(pathVar, repo)
	
	// Check if file already exists (fast cache hit)
	if _, err := os.Stat(dest); err == nil {
		fmt.Println("cached", dest)
		return nil
	}
	
	src := modelupdate.NormalizeSource(repo, dest)
	fmt.Println("fetching", src)
	var progressFn func(int64, int64)
	if !quiet {
		progressFn = func(n, total int64) {
			if total > 0 {
				pct := int(float64(n) * 100 / float64(total))
				_, _ = fmt.Fprintf(os.Stdout, "\r%3d%%", pct)
				if n >= total {
					fmt.Println()
				}
			}
		}
	}
	_, err := pull(src, dest, viper.GetString("MODEL_REGISTRY"), "", verifyHeader, progressFn)
	if err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("%w: set MODEL_CACHE to a writable directory", err)
		}
		return err
	}
	return nil
}

func run(cmd *cobra.Command, args []string) error {
	if noDotenv {
		config.Load()
	} else {
		if err := config.LoadAll(); err != nil {
			return err
		}
	}
	config.NormalizeModelEnv()
	found := false
	for _, p := range pairs {
		if envPath(p.repoVar) == "" {
			continue
		}
		found = true
		if doDownload {
			if err := download(p.repoVar, p.pathVar); err != nil {
				return err
			}
		}
	}
	if !found {
		return fmt.Errorf("configure at least one model repository (SMALL_MODEL_REPO, MICRO_MODEL_REPO, BIG_MODEL_REPO, ONNX_MODEL_REPO, or LATENT_MODEL_REPO)")
	}
	return nil
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "download_models_env", Short: "Manage HF models", RunE: run}
	root.Flags().BoolVar(&noDotenv, "no-dotenv", false, "skip loading .env file")
	root.Flags().BoolVar(&verifyHeader, "verify-header", false, "validate GGUF header")
	root.Flags().BoolVar(&doDownload, "download", false, "fetch configured weights")
	root.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "suppress progress output")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
