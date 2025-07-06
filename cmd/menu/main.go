//go:build cgo

package main

import (
	"fmt"
	"log"
	"os"

	llm "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/rivo/tview"
)

var llamaNew = llm.New

func loadModel(path string) {
	if path == "" {
		log.Printf("model path not set")
		return
	}
	l, err := llamaNew(path)
	if err != nil {
		log.Printf("load %s: %v", path, err)
		return
	}
	defer l.Free()
	fmt.Printf("Loaded model: %s\n", path)
}

func main() {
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
		log.Fatal(err)
	}
}
