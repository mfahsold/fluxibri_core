package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/cliutils"
)

func main() {
	img, msg := cliutils.SelectLlamaImage()
	fmt.Fprintln(os.Stderr, msg)
	fmt.Print(img)
}
