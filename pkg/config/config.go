package config

import (
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

// Load reads .env if present and prepares Viper.
func Load() {
	_ = godotenv.Load()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	// defaults
	viper.SetDefault("REDIS_HOST", "localhost")
	viper.SetDefault("REDIS_PORT", 6379)
	viper.SetDefault("ORCHESTRATOR_GRPC_PORT", 9000)
	viper.SetDefault("RETRIEVER_PORT", 9001)
	viper.SetDefault("DOCS_ROOT", "docs")
}

// ApplyCGOEnv exports CGO flags from config to the process environment.
func ApplyCGOEnv() {
	for _, k := range []string{"CGO_CFLAGS", "CGO_CXXFLAGS", "CGO_LDFLAGS"} {
		if v := viper.GetString(k); v != "" {
			if err := os.Setenv(k, v); err != nil {
				log.Printf("set %s: %v", k, err)
			}
		}
	}
}

// RedisAddr returns host:port for the redis server.
func RedisAddr() string {
	host := viper.GetString("REDIS_HOST")
	port := viper.GetString("REDIS_PORT")
	return host + ":" + port
}

// DocsRoot returns the path to the documentation folder.
func DocsRoot() string {
	return viper.GetString("DOCS_ROOT")
}
