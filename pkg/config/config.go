package config

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

// Load reads .env if present and prepares Viper.
func Load() {
	// defaults come first so later sources can override them
	viper.SetDefault("REDIS_HOST", "localhost")
	viper.SetDefault("REDIS_PORT", 6379)
	viper.SetDefault("ORCHESTRATOR_GRPC_PORT", 9000)
	viper.SetDefault("RETRIEVER_PORT", 9001)
	viper.SetDefault("DOCS_ROOT", "docs")

	// .env values overwrite defaults but stay local
	_ = godotenv.Load()

	// optional config.toml for persistent repo settings
	viper.SetConfigName("config")
	viper.SetConfigType("toml")
	viper.AddConfigPath(".")
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			log.Printf("read config.toml: %v", err)
		}
	}

	// finally let environment variables take precedence
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()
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

// ModelCacheDir returns the directory for all model files.
// Defaults to "$HOME/fluxibri-models" when MODEL_CACHE is unset.
func ModelCacheDir() string {
	dir := viper.GetString("MODEL_CACHE")
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, "fluxibri-models")
		} else {
			dir = "./models"
		}
	}
	return os.ExpandEnv(dir)
}
