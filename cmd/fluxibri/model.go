package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/model"
	"github.com/mfahsold/llm_local/pkg/modelpull"
	"github.com/spf13/cobra"
)

func newModelCmd(debug *bool) *cobra.Command {
	modelCmd := &cobra.Command{Use: "model", Short: "Manage GGUF models"}
	modelDir := config.ModelCacheDir()
	modelPull := &cobra.Command{
		Use:   "pull [id]",
		Short: "Download model from HuggingFace or URL",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := model.Pull(cmd.Context(), args[0], modelDir)
			if err != nil {
				return err
			}
			fmt.Printf("%s %s\n", info.File, info.SHA256)
			return nil
		},
	}
	modelList := &cobra.Command{
		Use:   "list",
		Short: "List downloaded models",
		RunE: func(cmd *cobra.Command, args []string) error {
			infos, err := model.List(modelDir)
			if err != nil {
				return err
			}
			for _, i := range infos {
				fmt.Printf("%s %s\n", i.File, i.SHA256)
			}
			return nil
		},
	}
	modelRemove := &cobra.Command{
		Use:   "remove [file]",
		Short: "Remove model file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return model.Remove(modelDir, args[0])
		},
	}
	var envDownload bool
	modelEnv := &cobra.Command{
		Use:   "env",
		Short: "Manage models defined in .env (use --download to fetch)",
		RunE: func(cmd *cobra.Command, args []string) error {
			extraArgs := []string{}
			if envDownload {
				extraArgs = append(extraArgs, "--download")
			}
			p, err := startGoProcess("./cmd/download_models_env", nil, *debug, extraArgs...)
			if err != nil {
				return err
			}
			return <-p.done
		},
	}
	modelEnv.Flags().BoolVar(&envDownload, "download", false, "download configured weights")
	var setupDownload bool
	modelSetup := &cobra.Command{
		Use:   "setup",
		Short: "Run interactive setup and optionally fetch weights",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := startGoProcess("./cmd/model_setup", nil, *debug)
			if err != nil {
				return err
			}
			if err := <-p.done; err != nil {
				return err
			}
			if !setupDownload {
				return nil
			}
			p, err = startGoProcess("./cmd/download_models_env", nil, *debug)
			if err != nil {
				return err
			}
			return <-p.done
		},
	}
	modelSetup.Flags().BoolVar(&setupDownload, "download", false, "download models after setup")
	modelCmd.AddCommand(modelPull, modelList, modelRemove, modelEnv, modelSetup)
	return modelCmd
}

func newPullCmd() *cobra.Command {
	var registry string
	var checkHeader bool
	cmd := &cobra.Command{
		Use:    "pull <source> [dest]",
		Short:  "Download a GGUF model via HTTP (experimental)",
		Hidden: true,
		Args:   cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			src := args[0]
			dest := filepath.Base(src)
			if len(args) > 1 {
				dest = args[1]
			}
			want, _ := cmd.Flags().GetString("sha256")
			digest, err := modelpull.Pull(src, dest, registry, want, checkHeader)
			if err != nil {
				return err
			}
			fmt.Println("saved to", dest)
			fmt.Println("sha256", digest)
			return nil
		},
	}
	cmd.Flags().String("sha256", "", "expected SHA256 of the file")
	cmd.Flags().StringVar(&registry, "registry", os.Getenv("MODEL_REGISTRY"), "model registry base URL")
	cmd.Flags().BoolVar(&checkHeader, "verify-header", false, "validate GGUF header")
	return cmd
}
