package annharness

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Command struct {
	Name    string
	Command string
}

type Config struct {
	Commands []Command
	Dataset  string
	Queries  string
	K        string
	Timeout  time.Duration
}

func LoadConfigFromEnv() Config {
	timeout := 5 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("ANN_TIMEOUT_SECONDS")); raw != "" {
		if seconds, err := time.ParseDuration(raw + "s"); err == nil && seconds > 0 {
			timeout = seconds
		}
	}

	commands := make([]Command, 0, 3)
	if cmd := strings.TrimSpace(os.Getenv("ANN_FAISS_CMD")); cmd != "" {
		commands = append(commands, Command{Name: "faiss", Command: cmd})
	}
	if cmd := strings.TrimSpace(os.Getenv("ANN_SCANN_CMD")); cmd != "" {
		commands = append(commands, Command{Name: "scann", Command: cmd})
	}
	if cmd := strings.TrimSpace(os.Getenv("ANN_HNSW_CMD")); cmd != "" {
		commands = append(commands, Command{Name: "hnsw", Command: cmd})
	}

	return Config{
		Commands: commands,
		Dataset:  strings.TrimSpace(os.Getenv("ANN_DATASET")),
		Queries:  strings.TrimSpace(os.Getenv("ANN_QUERIES")),
		K:        strings.TrimSpace(os.Getenv("ANN_K")),
		Timeout:  timeout,
	}
}

func (c Config) Enabled() bool {
	return len(c.Commands) > 0
}

type Result struct {
	Name     string
	Command  string
	Duration time.Duration
	Output   string
	Err      error
}

func Run(ctx context.Context, cfg Config) ([]Result, error) {
	results := make([]Result, 0, len(cfg.Commands))
	var errs error

	baseEnv := os.Environ()
	if cfg.Dataset != "" {
		baseEnv = append(baseEnv, "ANN_DATASET="+cfg.Dataset)
	}
	if cfg.Queries != "" {
		baseEnv = append(baseEnv, "ANN_QUERIES="+cfg.Queries)
	}
	if cfg.K != "" {
		baseEnv = append(baseEnv, "ANN_K="+cfg.K)
	}

	for _, cmd := range cfg.Commands {
		commandCtx := ctx
		cancel := func() {}
		if cfg.Timeout > 0 {
			commandCtx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		}

		start := time.Now()
		output, runErr := runCommand(commandCtx, cmd.Command, baseEnv)
		duration := time.Since(start)
		cancel()

		if errors.Is(commandCtx.Err(), context.DeadlineExceeded) {
			runErr = errors.New("command deadline exceeded")
		}

		if runErr != nil {
			errs = errors.Join(errs, runErr)
		}

		results = append(results, Result{
			Name:     cmd.Name,
			Command:  cmd.Command,
			Duration: duration,
			Output:   output,
			Err:      runErr,
		})
	}

	return results, errs
}

func runCommand(ctx context.Context, command string, env []string) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", errors.New("empty command")
	}

	cmd := exec.CommandContext(ctx, "bash", "-lc", command)
	cmd.Env = env
	output, err := cmd.CombinedOutput()
	return string(output), err
}
