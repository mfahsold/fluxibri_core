package testhelpers

import (
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

// LoadConfig sets test defaults and loads the configuration.
func LoadConfig(t *testing.T) {
	t.Helper()
	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	config.Load()
}
