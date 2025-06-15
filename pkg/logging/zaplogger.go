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
