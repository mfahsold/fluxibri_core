// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package backchannel

import (
	"context"
	"fmt"

	json "github.com/goccy/go-json"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Client maintains a streaming connection to the BackchannelService and
// stores incoming context snippets in Redis.
type Client struct {
	rdb    *redis.Client
	logger *zap.Logger
	ready  chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

// StartClient opens the gRPC backchannel stream and launches a goroutine to
// persist all responses under `ctx:<job_id>`. The returned Client becomes ready
// once the stream is established.
func StartClient(ctx context.Context, stub pb.BackchannelServiceClient, rdb *redis.Client, logger *zap.Logger) (*Client, error) {
	cctx, cancel := context.WithCancel(ctx)
	stream, err := stub.Backchannel(cctx)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to establish backchannel gRPC stream: %w", err)
	}
	if logger == nil {
		logger = logging.Logger
	}
	c := &Client{rdb: rdb, logger: logger, ready: make(chan struct{}), cancel: cancel, done: make(chan struct{})}
	go c.listen(cctx, stream)
	return c, nil
}

func (c *Client) listen(ctx context.Context, stream pb.BackchannelService_BackchannelClient) {
	defer close(c.done)
	close(c.ready)
	for {
		resp, err := stream.Recv()
		if err != nil {
			c.logger.Sugar().Errorf("backchannel recv: %v", err)
			return
		}
		docs := make([]string, 0, len(resp.GetResults()))
		for _, d := range resp.GetResults() {
			docs = append(docs, d.GetContent())
		}
		data, err := json.Marshal(docs)
		if err != nil {
			c.logger.Sugar().Errorf("json marshal docs: %v", err)
			continue
		}
		if err := c.rdb.Set(ctx, "ctx:"+resp.GetJobId(), string(data), 0).Err(); err != nil {
			c.logger.Sugar().Errorf("redis set: %v", err)
		}
	}
}

// Wait blocks until the gRPC stream is ready.
func (c *Client) Wait() {
	<-c.ready
}

// Close stops the receive loop and waits until it finishes.
func (c *Client) Close() {
	if c.cancel != nil {
		c.cancel()
	}
	if c.done != nil {
		<-c.done
	}
}

// Request publishes a context request for this client.
func (c *Client) Request(ctx context.Context, jobID, query string, topK int) error {
	return SendRequest(ctx, c.rdb, jobID, query, topK)
}

// SendRequest publishes a context request via Redis so the orchestrator can
// retrieve additional documents. The Redis channel is configurable via the
// BACKCHANNEL_CHANNEL environment variable (default "backchannel.requests").
func SendRequest(ctx context.Context, rdb *redis.Client, jobID, query string, topK int) error {
	req := pb.BackchannelRequest{JobId: jobID, QueryText: query, TopK: int32(topK)}
	data, err := json.Marshal(&req)
	if err != nil {
		return fmt.Errorf("failed to marshal backchannel request for job %s: %w", jobID, err)
	}
	chName := viper.GetString("BACKCHANNEL_CHANNEL")
	if chName == "" {
		chName = "backchannel.requests"
	}
	if err := rdb.Publish(ctx, chName, string(data)).Err(); err != nil {
		return fmt.Errorf("failed to publish backchannel request to Redis channel %s: %w", chName, err)
	}
	return nil
}
