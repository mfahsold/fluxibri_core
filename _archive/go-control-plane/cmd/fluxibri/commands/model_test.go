// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/model"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestModelPullCommand(t *testing.T) {
	var calls []struct {
		ID  string
		Dir string
	}
	deps := ModelDeps{
		ModelDir: "/tmp/models",
		Pull: func(ctx context.Context, id, dir string) (model.Info, error) {
			calls = append(calls, struct {
				ID  string
				Dir string
			}{ID: id, Dir: dir})
			return model.Info{File: "foo.gguf", SHA256: "abc123"}, nil
		},
	}
	modelCmd := NewModelCommand(deps)

	root := &cobra.Command{Use: "root"}
	root.AddCommand(modelCmd)

	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"model", "pull", "math-7b"})

	require.NoError(t, root.Execute())
	require.Equal(t, "foo.gguf abc123\n", buf.String())
	require.Len(t, calls, 1)
	require.Equal(t, "math-7b", calls[0].ID)
	require.Equal(t, "/tmp/models", calls[0].Dir)
}

func TestModelEnsureAggregatesErrors(t *testing.T) {
	deps := ModelDeps{
		LoadAll: func() error { return nil },
		LoadModels: func() ([]modelupdate.Model, error) {
			return []modelupdate.Model{{Path: "model.gguf"}}, nil
		},
		EnsureAll: func(models []modelupdate.Model, registry string, verify bool) map[string]modelupdate.Status {
			return map[string]modelupdate.Status{
				"model.gguf": {Error: "download failed"},
			}
		},
		GetString: func(key string) string { return "https://registry" },
		GetBool:   func(key string) bool { return false },
	}

	root := &cobra.Command{Use: "root"}
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.AddCommand(NewModelCommand(deps))
	root.SetArgs([]string{"model", "ensure"})

	err := root.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "model ensure failed")
	require.Contains(t, err.Error(), "download failed")
}

func TestModelEnvDownloadUsesProcessStarter(t *testing.T) {
	var captured []struct {
		SubCmd string
		Args   []string
		Debug  bool
	}
	deps := ModelDeps{
		StartProcess: func(subCmd string, extraEnv map[string]string, debug bool, args ...string) (WaitFunc, error) {
			captured = append(captured, struct {
				SubCmd string
				Args   []string
				Debug  bool
			}{SubCmd: subCmd, Args: append([]string{}, args...), Debug: debug})
			return func() error { return nil }, nil
		},
		Debug: true,
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewModelCommand(deps))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"model", "env", "--download"})

	require.NoError(t, root.Execute())
	require.Len(t, captured, 1)
	require.Equal(t, "./cmd/download_models_env", captured[0].SubCmd)
	require.Equal(t, []string{"--download"}, captured[0].Args)
	require.True(t, captured[0].Debug)
}

func TestModelSetupRequiresProcessStarter(t *testing.T) {
	deps := ModelDeps{}
	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewModelCommand(deps))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"model", "setup"})

	err := root.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "requires StartProcess")
}

func TestModelSetupRunsDownloadOnFlag(t *testing.T) {
	var sequence []string
	deps := ModelDeps{
		StartProcess: func(subCmd string, extraEnv map[string]string, debug bool, args ...string) (WaitFunc, error) {
			sequence = append(sequence, subCmd)
			if subCmd == "./cmd/model_setup" {
				return func() error { return nil }, nil
			}
			if subCmd == "./cmd/download_models_env" {
				return func() error { return nil }, nil
			}
			return nil, errors.New("unexpected command")
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewModelCommand(deps))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"model", "setup", "--download"})

	require.NoError(t, root.Execute())
	require.Equal(t, []string{"./cmd/model_setup", "./cmd/download_models_env"}, sequence)
}
