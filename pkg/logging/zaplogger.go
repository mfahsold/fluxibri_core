package logging

import (
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var Logger *zap.Logger

func init() {
	if Logger == nil {
		Logger = zap.NewNop()
	}
}

// Init configures the global zap Logger at the given level.
func Init(level string) error {
	cfg := zap.NewProductionConfig()
	cfg.EncoderConfig.TimeKey = "timestamp"
	cfg.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout(time.RFC3339)
	cfg.EncoderConfig.LevelKey = "level"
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
	cfg := zap.NewProductionConfig()
	cfg.EncoderConfig.TimeKey = "timestamp"
	cfg.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout(time.RFC3339)
	cfg.EncoderConfig.LevelKey = "level"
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
	return Init(level)
}
