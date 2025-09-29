// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package grpcutil

import (
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// DefaultDialOptions returns a slice of gRPC dial options that enable
// keepalive pings and a conservative reconnect backoff so transient network
// blips keep worker connections alive. Callers may append extra options (e.g.
// interceptors or WithBlock) on the returned slice.
func DefaultDialOptions(creds credentials.TransportCredentials, extras ...grpc.DialOption) []grpc.DialOption {
	if creds == nil {
		creds = insecure.NewCredentials()
	}
	kp := keepalive.ClientParameters{
		Time:                config.GRPCKeepaliveTime(),
		Timeout:             config.GRPCKeepaliveTimeout(),
		PermitWithoutStream: true,
	}
	cp := grpc.ConnectParams{
		Backoff: backoff.Config{
			BaseDelay:  500 * time.Millisecond,
			Multiplier: 1.6,
			Jitter:     0.2,
			MaxDelay:   5 * time.Second,
		},
		MinConnectTimeout: 5 * time.Second,
	}
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(creds),
		grpc.WithKeepaliveParams(kp),
		grpc.WithConnectParams(cp),
	}
	if len(extras) > 0 {
		opts = append(opts, extras...)
	}
	return opts
}
