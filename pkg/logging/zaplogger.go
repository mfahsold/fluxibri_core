// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/term"

	"github.com/mfahsold/fluxibri_core/pkg/otel"
	"github.com/spf13/viper"
)

var Logger *zap.Logger
var otelShutdown func(context.Context) error

func init() {
	if Logger == nil {
		Logger = zap.NewNop()
	}
}

// DefaultFormat returns the preferred log format for the current process.
// Interactive CLIs default to console output, whereas background services
// default to JSON for structured aggregation.
func DefaultFormat() string {
	return determineDefaultFormat()
}

func determineDefaultFormat() string {
	if truthy(viper.GetString("LOG_FORCE_JSON")) {
		return "json"
	}
	if truthy(viper.GetString("LOG_FORCE_CONSOLE")) {
		return "console"
	}
	if term.IsTerminal(int(os.Stdout.Fd())) {
		return "console"
	}
	return "json"
}

// Init configures the global zap Logger at the given level.

func Init(level string) error {
	return InitWithFormat(level, DefaultFormat())
}

func InitWithFormat(level, format string) error {
	format = strings.TrimSpace(format)
	if format == "" {
		format = DefaultFormat()
	}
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
	return InitWithFileFormat(level, file, DefaultFormat())
}

func InitWithFileFormat(level, file, format string) error {
	format = strings.TrimSpace(format)
	if format == "" {
		format = DefaultFormat()
	}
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
	level := viper.GetString("LOG_LEVEL")
	if level == "" {
		level = def
	}
	format := viper.GetString("LOG_FORMAT")
	if format == "" {
		format = DefaultFormat()
	}
	shutdown, err := otel.StartFromEnv()
	if err == nil {
		otelShutdown = shutdown
	}
	return InitWithFormat(level, strings.ToLower(format))
}

func newConfig(format string) zap.Config {
	var cfg zap.Config
	lower := strings.ToLower(format)
	if lower == "json" {
		cfg = zap.NewProductionConfig()
	} else {
		cfg = zap.NewDevelopmentConfig()
	}
	cfg.InitialFields = runtimeMetadata(lower)
	cfg.EncoderConfig.TimeKey = "timestamp"
	cfg.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout(time.RFC3339)
	cfg.EncoderConfig.LevelKey = "level"
	return cfg
}

func runtimeMetadata(format string) map[string]any {
	fields := map[string]any{
		"service":       serviceName(),
		"pid":           os.Getpid(),
		"go_version":    runtime.Version(),
		"go_arch":       runtime.GOARCH,
		"go_os":         runtime.GOOS,
		"log_format":    format,
		"logger":        "zap",
		"logger_source": "pkg/logging",
	}
	if env := environmentName(); env != "" {
		fields["environment"] = env
	}
	if ver := versionValue(); ver != "" {
		fields["version"] = ver
	}
	if sha := gitSHA(); sha != "" {
		fields["git_sha"] = sha
	}
	if host, err := os.Hostname(); err == nil && host != "" {
		fields["host"] = host
	}
	return fields
}

func environmentName() string {
	return firstNonEmpty(
		viper.GetString("FLUXIBRI_ENV"),
		viper.GetString("core.environment"),
		viper.GetString("ENVIRONMENT"),
	)
}

func versionValue() string {
	return firstNonEmpty(
		viper.GetString("FLUXIBRI_VERSION"),
		viper.GetString("VERSION"),
		viper.GetString("TAG"),
	)
}

func gitSHA() string {
	return firstNonEmpty(
		viper.GetString("GIT_SHA"),
		viper.GetString("GIT_COMMIT"),
	)
}

func serviceName() string {
	return firstNonEmpty(
		viper.GetString("SERVICE_NAME"),
		viper.GetString("OTEL_SERVICE_NAME"),
		viper.GetString("FLUXIBRI_SERVICE"),
		processName(),
	)
}

func processName() string {
	if len(os.Args) == 0 {
		return "fluxibri"
	}
	name := strings.TrimSpace(filepath.Base(os.Args[0]))
	if name == "" {
		return "fluxibri"
	}
	return name
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "t", "yes", "y", "on":
		return true
	default:
		return false
	}
}

// Shutdown flushes the logger and stops the OpenTelemetry exporter.
func Shutdown() {
	if otelShutdown != nil {
		_ = otelShutdown(context.Background())
	}
	if Logger != nil {
		_ = Logger.Sync()
	}
}

// Infof formats and logs a message at the info level.
func Infof(template string, args ...interface{}) {
	Logger.Sugar().Infof(template, args...)
}

// Errorf formats and logs a message at the error level.
func Errorf(template string, args ...interface{}) {
	Logger.Sugar().Errorf(template, args...)
}

// Warnf formats and logs a message at the warn level.
func Warnf(template string, args ...interface{}) {
	Logger.Sugar().Warnf(template, args...)
}

// Debugf formats and logs a message at the debug level.
func Debugf(template string, args ...interface{}) {
	Logger.Sugar().Debugf(template, args...)
}

// Fatalf formats and logs a message at the fatal level, then exits.
func Fatalf(template string, args ...interface{}) {
	Logger.Sugar().Fatalf(template, args...)
}
