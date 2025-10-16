// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"errors"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestLogsCommandViewer(t *testing.T) {
	var viewerCalled bool
	deps := LogsDeps{
		Viewer: func(filter string) error {
			viewerCalled = true
			require.Equal(t, "all", filter)
			return nil
		},
		Follower: func(ctx context.Context, filter string) error {
			t.Fatalf("follower should not be called")
			return nil
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewLogsCommand(deps))
	root.SetArgs([]string{"logs"})

	require.NoError(t, root.Execute())
	require.True(t, viewerCalled)
}

func TestLogsCommandFollowerPlain(t *testing.T) {
	var followerCalled bool
	deps := LogsDeps{
		Viewer: func(string) error { return nil },
		Follower: func(ctx context.Context, filter string) error {
			followerCalled = true
			require.Equal(t, "worker", filter)
			require.NotNil(t, ctx)
			return nil
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewLogsCommand(deps))
	root.SetArgs([]string{"logs", "--plain", "--filter", "worker"})

	require.NoError(t, root.Execute())
	require.True(t, followerCalled)
}

func TestLogsCommandFollowerSwallowsCanceled(t *testing.T) {
	deps := LogsDeps{
		Viewer: func(string) error { return nil },
		Follower: func(ctx context.Context, filter string) error {
			return context.Canceled
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewLogsCommand(deps))
	root.SetArgs([]string{"logs", "--plain"})

	require.NoError(t, root.Execute())
}

func TestLogsCommandPropagatesErrors(t *testing.T) {
	deps := LogsDeps{
		Viewer:   func(string) error { return errors.New("boom") },
		Follower: func(context.Context, string) error { return nil },
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewLogsCommand(deps))
	root.SetArgs([]string{"logs"})

	err := root.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "boom")
}
