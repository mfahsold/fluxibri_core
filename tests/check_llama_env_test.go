package tests

import (
	"context"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func TestCheckLlamaEnv(t *testing.T) {
	RequireLlamaEnv(t)
	if err := config.CheckLlamaEnv(context.Background()); err != nil {
		t.Fatal(err)
	}
}
