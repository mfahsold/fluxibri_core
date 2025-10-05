// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
	"github.com/spf13/viper"
)

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	models, err := modelupdate.Load()
	if err != nil {
		return err
	}
	if len(models) == 0 {
		return fmt.Errorf("no models configured")
	}
	verify := viper.GetString("VERIFY_MODEL_HEADER") == "1"
	status := modelupdate.UpdateAll(models, viper.GetString("MODEL_REGISTRY"), verify)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(status)
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
