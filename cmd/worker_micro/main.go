// Usage: set WORKER_NAME to override the default name. Use NODE_IP when
// auto-detection picks the wrong address.
package main

import (
	"context"
	"errors"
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
	return "worker_micro"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opt := simpleworker.Options{
		Name:         workerName(),
		ModelEnv:     "MICRO_MODEL_PATH",
		AltModelEnv:  "WORKER_MICRO_PATH",
		QueueEnv:     "JOB_QUEUE_MICRO",
		DefaultQueue: "jobs.micro",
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
