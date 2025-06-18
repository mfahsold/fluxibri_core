package ragnarok

import (
	"fmt"

	ragnaroklib "github.com/mfahsold/llm_local/third_party/ragnarok"
)

// Run executes the Ragnarök benchmark suite using the provided dataset file.
func Run(datasetPath string) error {
	res, err := ragnaroklib.Run(datasetPath)
	if err != nil {
		return err
	}
	acc := 0.0
	if res.Total > 0 {
		acc = float64(res.Correct) / float64(res.Total)
	}
	fmt.Printf("Ragnar\u00f6k benchmark accuracy %.2f (%d/%d)\n", acc, res.Correct, res.Total)
	return nil
}
