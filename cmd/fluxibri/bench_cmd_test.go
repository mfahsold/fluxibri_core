//go:build latentbench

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

func TestLatentBenchDryRunJSON(t *testing.T) {
    t.Setenv("NO_DOTENV", "1")
    viper.Reset()
    config.Load()

    cmd := newLatentBenchCmd()
    var stdout bytes.Buffer
    cmd.SetOut(&stdout)
    cmd.SetErr(&bytes.Buffer{})
    cmd.SetArgs([]string{"--json", "--runs", "2"})
    require.NoError(t, cmd.Execute())

    var out latentBenchOutput
    require.NoError(t, json.Unmarshal(stdout.Bytes(), &out))
    require.True(t, out.DryRun)
    require.Equal(t, 2, out.Runs)
    require.NotEmpty(t, out.Summary)
}

func TestLatentBenchRequiresDryRunForNow(t *testing.T) {
    t.Setenv("NO_DOTENV", "1")
    viper.Reset()
    config.Load()

    cmd := newLatentBenchCmd()
    cmd.SetOut(&bytes.Buffer{})
    cmd.SetErr(&bytes.Buffer{})
    cmd.SetArgs([]string{"--dry-run=false"})
    err := cmd.Execute()
    require.Error(t, err)
}
