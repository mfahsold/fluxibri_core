//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo && llama

package main

import (
	"fmt"

	llm_service "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/rivo/tview"
	"github.com/spf13/viper"
)

var llamaLoad = llm_service.Load
var llamaFree = llm_service.Free

func loadModel(path string) {
	if path == "" {
		logging.Logger.Sugar().Infof("model path not set")
		return
	}
	ctx, _, err := llamaLoad(path, 128)
	if err != nil {
		logging.Logger.Sugar().Errorf("load %s: %v", path, err)
		return
	}
	defer llamaFree(ctx)
	fmt.Printf("Loaded model: %s\n", path)
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	app := tview.NewApplication()
	list := tview.NewList().
		AddItem("Load small model", "SMALL_MODEL_PATH", 's', func() {
			loadModel(viper.GetString("SMALL_MODEL_PATH"))
		}).
		AddItem("Load big model", "BIG_MODEL_PATH", 'b', func() {
			loadModel(viper.GetString("BIG_MODEL_PATH"))
		}).
		AddItem("Quit", "", 'q', func() {
			app.Stop()
		})
	list.SetBorder(true).SetTitle("Model Loader")
	if err := app.SetRoot(list, true).Run(); err != nil {
		return err
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
