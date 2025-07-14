//go:build cgo && llama

package main

import (
	"fmt"
	"os"

	llm_service "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/rivo/tview"
)

var llamaLoad = llm_service.Load
var llamaFree = llm_service.Free

func loadModel(path string) {
	if path == "" {
		logging.Logger.Sugar().Infof("model path not set")
		return
	}
	ctx, err := llamaLoad(path, 128)
	if err != nil {
		logging.Logger.Sugar().Errorf("load %s: %v", path, err)
		return
	}
	defer llamaFree(ctx)
	fmt.Printf("Loaded model: %s\n", path)
}

func RunE() error {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	if err := logging.Init(level); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()

	app := tview.NewApplication()
	list := tview.NewList().
		AddItem("Load small model", "SMALL_MODEL_PATH", 's', func() {
			loadModel(os.Getenv("SMALL_MODEL_PATH"))
		}).
		AddItem("Load big model", "BIG_MODEL_PATH", 'b', func() {
			loadModel(os.Getenv("BIG_MODEL_PATH"))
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
