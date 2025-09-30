//go:build !latentpb

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package client

import (
    "context"
    "fmt"
)

// Request mirrors the LatentRequest fields for callers when Go stubs are not generated yet.
type Request struct {
    SessionID string
    TaskID    string
    Text      string
    Embeds    []float32
    MaxSteps  int32
    Mode      string
}

// Reply mirrors LatentReply for callers when Go stubs are not generated yet.
type Reply struct {
    FinalAnswer  string
    Confidence   float32
    Trace        []float32
    EvidenceNote string
}

// Client is a placeholder that returns a helpful error until the proto stubs
// are generated. Build with -tags=latentpb after running protoc generation.
type Client struct{}

func New(_ string, _ bool) (*Client, error) { return &Client{}, nil }

func (c *Client) Close() error { return nil }

func (c *Client) Reason(_ context.Context, _ Request) (Reply, error) {
    return Reply{}, fmt.Errorf("LatentReasoner client is not available; generate Go stubs (protoc) and build with -tags=latentpb")
}

