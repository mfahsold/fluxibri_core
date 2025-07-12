// Usage: set WORKER_NAME to override the default name. NODE_IP can be set
// to bypass automatic IP detection.
package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/simpleworker"
)

func workerName() string {
	if n := os.Getenv("WORKER_NAME"); n != "" {
		return n
	}
	return "worker_small"
}

func waitForBackchannel()                           { simpleworker.WaitClient() }
func sendBackchannelRequest(jobID, q string, k int) { simpleworker.SendRequest(jobID, q, k) }

func RunE() error {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	if err := logging.Init(level); err != nil {
		return err
	}
	defer logging.Logger.Sync()

	backend := flag.String("backend", "", "override FLUXIBRI_BACKEND")
	flag.Parse()

	if *backend != "" {
		os.Setenv("FLUXIBRI_BACKEND", *backend)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opt := simpleworker.Options{
		Name:         workerName(),
		ModelEnv:     "SMALL_MODEL_PATH",
		AltModelEnv:  "MICRO_MODEL_PATH",
		QueueEnv:     "JOB_QUEUE_SMALL",
		DefaultQueue: "jobs.small",
	}
	if err := simpleworker.Run(ctx, opt); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
