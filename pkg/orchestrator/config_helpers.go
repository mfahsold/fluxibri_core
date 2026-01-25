package orchestrator

import (
	"os"
	"strconv"
	"strings"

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

// envBoolLocal gets a boolean from env or viper with a default.
func envBoolLocal(key string, def bool) bool {
	ensureViperEnv()
	if viper.IsSet(key) {
		return viper.GetBool(key)
	}
	val := os.Getenv(key)
	if val == "" {
		return def
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return def
	}
	return b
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

// parseEnvFloatLocal gets a float64 from env or viper with a default.
func parseEnvFloatLocal(key string, def float64) float64 {
	ensureViperEnv()
	if viper.IsSet(key) {
		return viper.GetFloat64(key)
	}
	val := os.Getenv(key)
	if val == "" {
		return def
	}
	f, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return def
	}
	return f
}

func clamp(val, min, max int) int {
	if val < min {
		return min
	}
	if val > max {
		return max
	}
	return val
}

func clampFloat64(val float64) float64 {
	if val < 0.0 {
		return 0.0
	}
	if val > 1.0 {
		return 1.0
	}
	return val
}

// sanitizeText cleans up text for logging or display
func sanitizeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		return r
	}, s)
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

// focusModeSentenceLimit returns the default sentence limit for focus mode
func focusModeSentenceLimit() int {
	return getIntEnv("FOCUS_MODE_SENTENCE_LIMIT", 5)
}

// getFocusModeTokenLimit calculates token limit based on query length
func getFocusModeTokenLimit(query string) int {
	// Simple heuristic: base limit + query length factor
	base := getIntEnv("FOCUS_MODE_TOKEN_LIMIT_BASE", 512)
	return base + len(query)/2
}
