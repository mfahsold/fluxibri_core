// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/model"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// WaitFunc waits for an asynchronous process to finish.
type WaitFunc func() error

// ModelProcessStarter creates a process for the provided Go command and returns a waiter.
type ModelProcessStarter func(subCmd string, extraEnv map[string]string, debug bool, args ...string) (WaitFunc, error)

// ModelDeps encapsulates dependencies used by the model command family.
type ModelDeps struct {
	ModelDir     string
	Debug        bool
	Pull         func(context.Context, string, string) (model.Info, error)
	List         func(string) ([]model.Info, error)
	Remove       func(string, string) error
	LoadAll      func() error
	LoadModels   func() ([]modelupdate.Model, error)
	EnsureAll    func([]modelupdate.Model, string, bool) map[string]modelupdate.Status
	StartProcess ModelProcessStarter
	GetString    func(string) string
	GetBool      func(string) bool
}

// NewModelCommand returns a cobra command for managing local GGUF models.
func NewModelCommand(deps ModelDeps) *cobra.Command {
	if deps.ModelDir == "" {
		deps.ModelDir = config.ModelCacheDir()
	}
	if deps.Pull == nil {
		deps.Pull = model.Pull
	}
	if deps.List == nil {
		deps.List = model.List
	}
	if deps.Remove == nil {
		deps.Remove = model.Remove
	}
	if deps.LoadAll == nil {
		deps.LoadAll = config.LoadAll
	}
	if deps.LoadModels == nil {
		deps.LoadModels = modelupdate.Load
	}
	if deps.EnsureAll == nil {
		deps.EnsureAll = modelupdate.EnsureAll
	}
	if deps.GetString == nil {
		deps.GetString = viper.GetString
	}
	if deps.GetBool == nil {
		deps.GetBool = viper.GetBool
	}

	modelCmd := &cobra.Command{Use: "model", Short: "Manage GGUF models"}

	modelPull := &cobra.Command{
		Use:   "pull [id]",
		Short: "Download model from HuggingFace or URL",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := deps.Pull(cmd.Context(), args[0], deps.ModelDir)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s %s\n", info.File, info.SHA256)
			return err
		},
	}

	modelList := &cobra.Command{
		Use:   "list",
		Short: "List downloaded models",
		RunE: func(cmd *cobra.Command, args []string) error {
			infos, err := deps.List(deps.ModelDir)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, info := range infos {
				if _, err := fmt.Fprintf(out, "%s %s\n", info.File, info.SHA256); err != nil {
					return err
				}
			}
			return nil
		},
	}

	modelRemove := &cobra.Command{
		Use:   "remove [file]",
		Short: "Remove model file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return deps.Remove(deps.ModelDir, args[0])
		},
	}

	var ensureVerify bool
	modelEnsure := &cobra.Command{
		Use:   "ensure",
		Short: "Ensure models from .env or MODELS_FILE exist locally",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := deps.LoadAll(); err != nil {
				return err
			}
			mods, err := deps.LoadModels()
			if err != nil {
				return err
			}
			if len(mods) == 0 {
				return fmt.Errorf("no models configured; set SMALL_MODEL_REPO/BIG_MODEL_REPO or MODELS_FILE")
			}
			registry := deps.GetString("MODEL_REGISTRY")
			verify := ensureVerify || deps.GetBool("VERIFY_MODEL_HEADER")
			results := deps.EnsureAll(mods, registry, verify)
			failed := []string{}
			for path, st := range results {
				if strings.TrimSpace(st.Error) != "" {
					failed = append(failed, fmt.Sprintf("%s: %s", path, st.Error))
				}
			}
			if len(failed) > 0 {
				return fmt.Errorf("model ensure failed:\n%s", strings.Join(failed, "\n"))
			}
			return nil
		},
	}
	modelEnsure.Flags().BoolVar(&ensureVerify, "verify-header", false, "validate GGUF headers of existing/downloaded models")

	var envDownload bool
	modelEnv := &cobra.Command{
		Use:   "env",
		Short: "Manage models defined in .env (use --download to fetch)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if deps.StartProcess == nil {
				return fmt.Errorf("model env command requires StartProcess dependency")
			}
			extraArgs := []string{}
			if envDownload {
				extraArgs = append(extraArgs, "--download")
			}
			wait, err := deps.StartProcess("./cmd/download_models_env", nil, deps.Debug, extraArgs...)
			if err != nil {
				return err
			}
			return wait()
		},
	}
	modelEnv.Flags().BoolVar(&envDownload, "download", false, "download configured weights")

	var setupDownload bool
	modelSetup := &cobra.Command{
		Use:   "setup",
		Short: "Run interactive setup and optionally fetch weights",
		RunE: func(cmd *cobra.Command, args []string) error {
			if deps.StartProcess == nil {
				return fmt.Errorf("model setup command requires StartProcess dependency")
			}
			wait, err := deps.StartProcess("./cmd/model_setup", nil, deps.Debug)
			if err != nil {
				return err
			}
			if err := wait(); err != nil {
				return err
			}
			if !setupDownload {
				return nil
			}
			wait, err = deps.StartProcess("./cmd/download_models_env", nil, deps.Debug)
			if err != nil {
				return err
			}
			return wait()
		},
	}
	modelSetup.Flags().BoolVar(&setupDownload, "download", false, "download models after setup")

	modelCmd.AddCommand(modelPull, modelList, modelRemove, modelEnv, modelSetup, modelEnsure)
	return modelCmd
}
