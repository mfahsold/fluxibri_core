package logging

import (
	"context"
	"os"
	"strings"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	otelpkg "github.com/mfahsold/llm_local/pkg/otel"
)

var Logger *zap.Logger

const defaultFormat = "console"

func init() {
	if Logger == nil {
		Logger = zap.NewNop()
	}
}

// Init configures the global zap Logger at the given level.
func Init(level string) error {
	return InitWithFormat(level, defaultFormat)
}

func InitWithFormat(level, format string) error {
	cfg := newConfig(format)
	if err := cfg.Level.UnmarshalText([]byte(level)); err != nil {
		return err
	}
	l, err := cfg.Build()
	if err != nil {
		return err
	}
	Logger = l
	return nil
}

// InitWithFile configures the global zap logger with optional file output.
// When file is empty the logger behaves like Init and writes only to stdout/stderr.
func InitWithFile(level, file string) error {
	return InitWithFileFormat(level, file, defaultFormat)
}

func InitWithFileFormat(level, file, format string) error {
	cfg := newConfig(format)
	if err := cfg.Level.UnmarshalText([]byte(level)); err != nil {
		return err
	}
	if file != "" {
		cfg.OutputPaths = []string{"stdout", file}
		cfg.ErrorOutputPaths = []string{"stderr", file}
	}
	l, err := cfg.Build()
	if err != nil {
		return err
	}
	Logger = l
	return nil
}

// InitFromEnv initialises the logger using the LOG_LEVEL environment
// variable. When the variable is unset the provided default level
// applies.
func InitFromEnv(def string) error {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = def
	}
	format := os.Getenv("LOG_FORMAT")
	if format == "" {
		format = defaultFormat
	}
	if err := InitWithFormat(level, strings.ToLower(format)); err != nil {
		return err
	}
	if otelpkg.Enabled() {
		shutdown, err := otelpkg.StartFromEnv(context.Background())
		if err != nil {
			return err
		}
		_ = shutdown
	}
	return nil
}

func newConfig(format string) zap.Config {
	var cfg zap.Config
	if strings.ToLower(format) == "json" {
		cfg = zap.NewProductionConfig()
	} else {
		cfg = zap.NewDevelopmentConfig()
	}
	cfg.EncoderConfig.TimeKey = "timestamp"
	cfg.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout(time.RFC3339)
	cfg.EncoderConfig.LevelKey = "level"
	return cfg
}
