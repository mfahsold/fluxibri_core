// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestVoiceStatusJSON(t *testing.T) {
	status := voice.Status{Ready: true, BinaryExec: "/bin/whisper"}
	deps := VoiceDeps{
		StatusFunc: func() voice.Status { return status },
		PrintStatus: func(w io.Writer, s voice.Status) {
			t.Fatalf("PrintStatus should not be called when --json is set")
		},
		RunStatusTUI: func(time.Duration) error {
			t.Fatalf("RunStatusTUI should not be invoked without --watch")
			return nil
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewVoiceCommand(deps))
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"voice", "status", "--json"})

	require.NoError(t, root.Execute())
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	require.Equal(t, true, got["ready"])
	require.Equal(t, "/bin/whisper", got["binary_exec"])
}

func TestVoiceStatusWatchInvokesTUI(t *testing.T) {
	var called bool
	deps := VoiceDeps{
		StatusFunc: func() voice.Status { return voice.Status{} },
		PrintStatus: func(io.Writer, voice.Status) {
			t.Fatalf("PrintStatus should not run when --watch is used")
		},
		RunStatusTUI: func(d time.Duration) error {
			called = true
			require.Equal(t, 2*time.Second, d)
			return nil
		},
	}
	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewVoiceCommand(deps))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"voice", "status", "--watch", "--refresh", "2s"})

	require.NoError(t, root.Execute())
	require.True(t, called)
}

func TestVoiceTranscribeUsesVoiceService(t *testing.T) {
	deps := VoiceDeps{
		VoiceServiceRun: func(ctx context.Context, req VoiceServiceRequest) (string, error) {
			require.Equal(t, "sample.wav", req.FilePath)
			require.Equal(t, "en", req.Language)
			return "Hello world", nil
		},
		OrchestratorRun: func(context.Context, OrchestratorRequest) (string, []Segment, error) {
			return "", nil, errors.New("fallback should not run")
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewVoiceCommand(deps))
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"voice", "transcribe", "sample.wav", "--lang", "en"})

	require.NoError(t, root.Execute())
	require.Equal(t, "Hello world\n", buf.String())
}

func TestVoiceTranscribeFallsBackToOrchestrator(t *testing.T) {
	deps := VoiceDeps{
		VoiceServiceRun: func(context.Context, VoiceServiceRequest) (string, error) {
			return "", errors.New("service offline")
		},
		OrchestratorRun: func(ctx context.Context, req OrchestratorRequest) (string, []Segment, error) {
			require.Equal(t, "sample.wav", req.FilePath)
			return "Fallback transcript", []Segment{
				{Start: 0, End: 1.5, Text: "Fallback segment"},
			}, nil
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewVoiceCommand(deps))
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"voice", "transcribe", "sample.wav"})

	require.NoError(t, root.Execute())
	require.Equal(t, "Fallback transcript\n[00.00-01.50] Fallback segment\n", buf.String())
}
