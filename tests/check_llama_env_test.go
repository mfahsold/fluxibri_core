package tests

import (
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func TestCheckLlamaEnv(t *testing.T) {
	RequireLlamaEnv(t)
	if err := config.CheckLlamaEnv(); err != nil {
		t.Fatal(err)
	}
}
