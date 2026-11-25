package orchestrator

import (
	"os"
	"strconv"

	"github.com/spf13/viper"
)

// ensureViperEnv ensures that the viper environment is loaded.
// This is a helper to make sure config is available.
func ensureViperEnv() {
	// In a real app, config.LoadAll() should be called in main.
	// This is just a safety check or no-op if already loaded.
	if len(viper.AllKeys()) == 0 {
		// Try to load if empty, though usually main handles this.
		// For now, we assume main has called config.LoadAll()
	}
}

// parseEnvIntLocal gets an int from env or viper with a default.
func parseEnvIntLocal(key string, def int) int {
	ensureViperEnv()
	if viper.IsSet(key) {
		return viper.GetInt(key)
	}
	val := os.Getenv(key)
	if val == "" {
		return def
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return def
	}
	return i
}

// getIntEnv is an alias for parseEnvIntLocal to match existing code usage
func getIntEnv(key string, def int) int {
	return parseEnvIntLocal(key, def)
}

// configString gets a string from env or viper
func configString(key string) string {
	ensureViperEnv()
	if viper.IsSet(key) {
		return viper.GetString(key)
	}
	return os.Getenv(key)
}

// selfVerifyMinResults returns the minimum results for self-verification
func selfVerifyMinResults() int {
	return getIntEnv("WARP_MIN_RESULTS", 0)
}

// focusModeSentenceLimit returns the configured sentence limit for focus mode.
func focusModeSentenceLimit() int {
	return getIntEnv("FOCUS_MODE_SENTENCES", 1)
}
