//go:build !latentpb

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/keepalive"
)

type LatentReasonerClient interface {
	Reason(ctx context.Context, in *LatentRequest, opts ...any) (*LatentReply, error)
	Close() error
}

// gRPC client implementation for latent reasoning service
type latentClient struct {
	conn   *grpc.ClientConn
	client pb.LatentReasonerClient
	addr   string
}

func (c *latentClient) Reason(ctx context.Context, req *LatentRequest, opts ...any) (*LatentReply, error) {
	// Check if connection is ready
	if c.conn.GetState() != connectivity.Ready {
		logging.Logger.Sugar().Warnf("Latent reasoner connection not ready, state: %v", c.conn.GetState())
		return &LatentReply{
			FinalAnswer:  "Latent reasoner service unavailable",
			Confidence:   0.0,
			Trace:        []float32{},
			EvidenceNote: "connection-not-ready",
		}, nil
	}

	// Convert our request type to protobuf
	pbReq := &pb.LatentRequest{
		SessionId: req.SessionID,
		TaskId:    req.TaskID,
		Text:      req.Text,
		Embeds:    req.Embeds,
		MaxSteps:  int32(req.MaxSteps),
		Mode:      req.Mode,
	}

	logging.Logger.Sugar().Debugf("Calling latent reasoner service: mode=%s, text_length=%d",
		req.Mode, len(req.Text))

	// Make the gRPC call
	resp, err := c.client.Reason(ctx, pbReq)
	if err != nil {
		logging.Logger.Sugar().Errorf("Latent reasoner gRPC call failed: %v", err)
		return &LatentReply{
			FinalAnswer:  fmt.Sprintf("Latent reasoning failed: %v", err),
			Confidence:   0.0,
			Trace:        []float32{},
			EvidenceNote: "grpc-call-failed",
		}, nil
	}

	// Convert protobuf response back to our types
	reply := &LatentReply{
		FinalAnswer:  resp.FinalAnswer,
		Confidence:   resp.Confidence,
		Trace:        resp.Trace,
		EvidenceNote: resp.EvidenceNote,
	}

	logging.Logger.Sugar().Debugf("Latent reasoner response: confidence=%.2f, trace_length=%d",
		resp.Confidence, len(resp.Trace))

	return reply, nil
}

func (c *latentClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func newLatentClient(addr string) (LatentReasonerClient, error) {
	if addr == "" {
		addr = "localhost:5001" // Default latent reasoner port
	}

	logging.Logger.Sugar().Infof("Connecting to latent reasoner service at %s", addr)

	// Create gRPC connection with keepalive and proper backoff
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	creds, err := grpcutil.ClientTransportCredentials(addr)
	if err != nil {
		return nil, fmt.Errorf("configure latent TLS: %w", err)
	}
	dialOpts := grpcutil.DefaultDialOptions(creds,
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             3 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(16*1024*1024), // 16MB max message size
			grpc.MaxCallSendMsgSize(16*1024*1024),
		),
		grpc.WithBlock(),
	)
	conn, err := grpc.DialContext(ctx, addr, dialOpts...)

	if err != nil {
		logging.Logger.Sugar().Errorf("Failed to connect to latent reasoner at %s: %v", addr, err)
		return nil, fmt.Errorf("failed to connect to latent reasoner: %w", err)
	}

	client := pb.NewLatentReasonerClient(conn)

	logging.Logger.Sugar().Infof("Successfully connected to latent reasoner service at %s", addr)

	return &latentClient{
		conn:   conn,
		client: client,
		addr:   addr,
	}, nil
}
