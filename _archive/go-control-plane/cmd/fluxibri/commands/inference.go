// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"github.com/spf13/cobra"
)

// NewInferenceCommand returns a unified inference and AI command.
func NewInferenceCommand(voiceDeps VoiceDeps, modelDeps ModelDeps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "inference",
		Short: "Manage inference tasks and models",
	}

	// 1. Model management
	cmd.AddCommand(NewModelCommand(modelDeps))

	// 2. Interactive QA
	cmd.AddCommand(NewAskCommand())

	// 3. Voice helpers
	cmd.AddCommand(NewVoiceCommand(voiceDeps))

	// 4. Job status
	cmd.AddCommand(NewStatusCommand())

	return cmd
}
