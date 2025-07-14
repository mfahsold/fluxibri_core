package config

import (
	"fmt"
	"github.com/mfahsold/llm_local/pkg/logging"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	viper.SetDefault("CTX_STORE", "redissearch")
	viper.SetDefault("HARDWARE_FILE", "infra/hardware.yaml")

	// .env values overwrite defaults but stay local
	if !envLoaded {
		_ = godotenv.Load()
	}

	// optional config.toml for persistent repo settings
	viper.SetConfigName("config")
	viper.SetConfigType("toml")
	viper.AddConfigPath(".")
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			logging.Logger.Sugar().Errorf("read config.toml: %v", err)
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
				logging.Logger.Sugar().Errorf("set %s: %v", k, err)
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

// NodesFile returns the path to the node registry file.
func NodesFile() string {
	p := viper.GetString("NODES_FILE")
	if p == "" {
		p = "infra/nodes.yaml"
	}
	return p
}

// HardwareFile returns the path to the hardware info file.
func HardwareFile() string {
	p := viper.GetString("HARDWARE_FILE")
	if p == "" {
		p = "infra/hardware.yaml"
	}
	return p
}

// OrchestratorPort returns the gRPC port for the orchestrator.
func OrchestratorPort() string {
	return fmt.Sprint(viper.GetInt("ORCHESTRATOR_GRPC_PORT"))
}

// RetrieverAddr returns host:port for the retriever service.
func RetrieverAddr() string {
	if addr := viper.GetString("RETRIEVER_ADDR"); addr != "" {
		return addr
	}
	host := viper.GetString("RETRIEVER_HOST")
	if host == "" {
		host = "localhost"
	}
	port := viper.GetInt("RETRIEVER_PORT")
	if port == 0 {
		port = 9100
	}
	return fmt.Sprintf("%s:%d", host, port)
}

// PrometheusPort returns the metrics port.
// When PROM_PORT is set to 0 the caller receives "0" so the
// HTTP server binds an ephemeral port. This avoids clashes in tests
// where multiple metrics servers run concurrently.
func PrometheusPort() string {
	port := viper.GetInt("PROM_PORT")
	if port == 0 {
		return "0"
	}
	return fmt.Sprint(port)
}

// JobQueues exposes queue names for micro, small and big workers.
func JobQueueMicro() string {
	q := viper.GetString("JOB_QUEUE_MICRO")
	if q == "" {
		q = "jobs.micro"
	}
	return q
}

func JobQueueSmall() string {
	q := viper.GetString("JOB_QUEUE_SMALL")
	if q == "" {
		q = "jobs.small"
	}
	return q
}

func JobQueueBig() string {
	q := viper.GetString("JOB_QUEUE_BIG")
	if q == "" {
		q = "jobs.big"
	}
	return q
}

// JobTimeout returns the job timeout duration.
func JobTimeout() time.Duration {
	sec := viper.GetInt("JOB_TIMEOUT_SEC")
	if sec <= 0 {
		sec = 60
	}
	return time.Duration(sec) * time.Second
}

// RetrieverTimeout returns the retrieval timeout duration.
func RetrieverTimeout() time.Duration {
	sec := viper.GetInt("RETRIEVER_TIMEOUT_SEC")
	if sec <= 0 {
		sec = 10
	}
	return time.Duration(sec) * time.Second
}

// BigModelWOLPort returns the UDP port used for Wake-on-LAN.
func BigModelWOLPort() int {
	port := viper.GetInt("BIG_MODEL_WOL_PORT")
	if port == 0 {
		port = 9
	}
	return port
}

// PepTalk and FantasyWorld return optional prompt decorators.
func PepTalk() string      { return viper.GetString("PEP_TALK") }
func FantasyWorld() string { return viper.GetString("FANTASY_WORLD") }

// CTXTopK returns the retrieval top-k value.
func CTXTopK() int {
	k := viper.GetInt("CTX_TOP_K")
	if k <= 0 {
		return 4
	}
	return k
}

// Additional helpers used by dev commands.
func PrometheusPortInt() int {
	p := viper.GetInt("PROM_PORT")
	if p == 0 {
		p = 8000
	}
	return p
}

func OrchestratorPortInt() int {
	p := viper.GetInt("ORCHESTRATOR_GRPC_PORT")
	if p == 0 {
		p = 9000
	}
	return p
}

func RetrieverPortInt() int {
	p := viper.GetInt("RETRIEVER_PORT")
	if p == 0 {
		p = 9001
	}
	return p
}

func RedisSkipStart() bool { return viper.GetBool("REDIS_SKIP_START") }

func RedisHost() string {
	host := viper.GetString("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	return host
}

func RedisPort() int {
	p := viper.GetInt("REDIS_PORT")
	if p == 0 {
		p = 6379
	}
	return p
}

func RedisAutoPort() bool    { return viper.GetBool("REDIS_AUTO_PORT") }
func RedisForceFree() bool   { return viper.GetBool("REDIS_FORCE_FREE") }
func RedisServerBin() string { return viper.GetString("REDIS_SERVER_BIN") }
func RedisConf() string      { return viper.GetString("REDIS_CONF") }

func CTXStore() string {
	s := strings.ToLower(viper.GetString("CTX_STORE"))
	if s == "" {
		s = "redissearch"
	}
	return s
}

func ModelCacheServer() bool { return viper.GetString("MODEL_CACHE_SERVER") != "" }

func CTXDocDir() string {
	dir := viper.GetString("CTX_DOC_DIR")
	if dir == "" {
		dir = "context_builder/documents"
	}
	return dir
}

func DevUpTest() string { return viper.GetString("DEVUP_TEST") }

func FluxibriBackend() string { return viper.GetString("FLUXIBRI_BACKEND") }
