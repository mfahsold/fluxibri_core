package ragnarok

import (
	json "github.com/goccy/go-json"
	"io"
	"os"
)

type Sample struct {
	Query      string `json:"query"`
	Answer     string `json:"answer"`
	Prediction string `json:"prediction"`
}

type Result struct {
	Total   int
	Correct int
}

// Run processes a simple JSONL dataset and returns accuracy results.
func Run(datasetPath string) (*Result, error) {
	f, err := os.Open(datasetPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	res := &Result{}
	for {
		var s Sample
		if err := dec.Decode(&s); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		res.Total++
		if s.Answer == s.Prediction {
			res.Correct++
		}
	}
	return res, nil
}
