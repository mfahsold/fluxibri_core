// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/mfahsold/fluxibri_core/pkg/voiceworker"
	"github.com/spf13/viper"
)

func workerName() string {
	if v := viper.GetString("WORKER_NAME"); v != "" {
		return v
	}
	return "worker_voice"
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return err
	}
	defer logging.Shutdown()

	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opt := voiceworker.Options{
		Name:         workerName(),
		QueueEnv:     "VOICE_QUEUE",
		DefaultQueue: "jobs.voice",
		WakeFactory: func() (voice.WakeWatcher, error) {
			return voice.NewWakeWatcherFromEnv()
		},
	}
	if err := voiceworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
