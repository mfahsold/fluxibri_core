package logging

import (
	"go.uber.org/zap"
)

var Logger *zap.Logger

// Init configures the global zap Logger at the given level.
func Init(level string) error {
	cfg := zap.NewProductionConfig()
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
