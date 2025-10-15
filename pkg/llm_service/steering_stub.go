//go:build !cgo || !llama

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import "fmt"

func applySteering(cfg SteeringConfig) error {
	payload, err := cfg.payload()
	if err != nil {
		return err
	}
	if len(payload.DenseVector()) == 0 {
		return fmt.Errorf("steering vector is empty")
	}
	return fmt.Errorf("activation steering not available in this build")
}

func disableSteering() {}
