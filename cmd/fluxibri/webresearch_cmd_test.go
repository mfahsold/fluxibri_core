// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestWebResearchCmdDryRunJSON(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	viper.Reset()
	config.Load()

	cmd := newWebResearchCmd()
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--json", "--query", "test query"})
	require.NoError(t, cmd.Execute())

	var out webResearchDryRun
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &out))
	require.True(t, out.DryRun)
	require.NotEmpty(t, out.ProviderPriority)
	require.Equal(t, "test query", out.Query)
}

func TestWebResearchCmdRequiresDryRun(t *testing.T) {
	t.Setenv("NO_DOTENV", "1")
	viper.Reset()
	config.Load()

	cmd := newWebResearchCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--dry-run=false"})
	err := cmd.Execute()
	require.Error(t, err)
}
