// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/cobra"

	"github.com/mfahsold/fluxibri_core/pkg/gguf"
)

var noDotenv bool
var checkArch bool

var aliases = map[string]string{
	"SMALL_MODEL_PATH": "PHI3_PATH",
	"BIG_MODEL_PATH":   "MISTRAL_PATH",
	"ONNX_MODEL_PATH":  "ONNX_PATH",
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1024*1024)
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func cachedHash(path string) (string, error) {
	sumFile := path + ".sha256"
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if si, err := os.Stat(sumFile); err == nil && !info.ModTime().After(si.ModTime()) {
		if data, err := os.ReadFile(sumFile); err == nil {
			sum := strings.TrimSpace(string(data))
			if len(sum) == 64 {
				return sum, nil
			}
		}
	}
	sum, err := hashFile(path)
	if err != nil {
		return "", err
	}
	_ = os.WriteFile(sumFile, []byte(sum+"\n"), 0o644)
	return sum, nil
}

func envPath(key string) string {
	val := os.Getenv(key)
	if val == "" {
		return ""
	}
	return os.ExpandEnv(val)
}

func checkModel(varName string) error {
	path := envPath(varName)
	if path == "" {
		if alt := aliases[varName]; alt != "" {
			path = envPath(alt)
		}
	}
	if path == "" {
		fmt.Printf("%s not configured\n", varName)
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		fmt.Printf("Model file missing: %s\n", path)
		return nil
	}
	if info.IsDir() {
		fmt.Printf("%s points to a directory: %s\n", varName, path)
		return nil
	}
	digest, err := cachedHash(path)
	if err != nil {
		return err
	}
	fmt.Printf("%s %s: %s\n", varName, path, digest)
	if checkArch {
		arch, err := gguf.Architecture(path)
		if err != nil {
			return err
		}
		if err := gguf.ValidateArchitecture(arch); err != nil {
			return fmt.Errorf("%s: %w", varName, err)
		}
		fmt.Printf("%s architecture: %s\n", varName, arch)
	}
	return nil
}

func checkONNX(varName string) error {
	path := envPath(varName)
	if path == "" {
		if alt := aliases[varName]; alt != "" {
			path = envPath(alt)
		}
	}
	if path == "" {
		fmt.Printf("%s not configured\n", varName)
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		fmt.Printf("Model file missing: %s\n", path)
		return nil
	}
	if info.IsDir() {
		fmt.Printf("%s points to a directory: %s\n", varName, path)
		return nil
	}
	data := path + ".data"
	if _, err := os.Stat(data); err != nil {
		fmt.Printf("ONNX data file missing: %s\n", data)
	}
	digest, err := cachedHash(path)
	if err != nil {
		return err
	}
	fmt.Printf("%s %s: %s\n", varName, path, digest)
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
	vars := []string{"SMALL_MODEL_PATH", "BIG_MODEL_PATH"}
	for _, v := range vars {
		if err := checkModel(v); err != nil {
			return err
		}
	}
	if err := checkONNX("ONNX_MODEL_PATH"); err != nil {
		return err
	}
	return nil
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "verify_models", Short: "Print SHA256 hashes of model files and optionally check the architecture", RunE: run}
	root.Flags().BoolVar(&noDotenv, "no-dotenv", false, "skip loading .env file")
	root.Flags().BoolVar(&checkArch, "check-architecture", false, "validate general.architecture header")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
