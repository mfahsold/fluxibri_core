// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package backchannel

import (
	json "github.com/goccy/go-json"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

// Service implements the BackchannelService RPC.
type Service struct {
	pb.UnimplementedBackchannelServiceServer
	rdb       *redis.Client
	retriever pb.RetrieverClient
}

// NewService creates a BackchannelService using the given Redis client and Retriever stub.
func NewService(rdb *redis.Client, retriever pb.RetrieverClient) *Service {
	return &Service{rdb: rdb, retriever: retriever}
}

// Backchannel listens for context requests on the Redis channel defined by the
// BACKCHANNEL_CHANNEL environment variable (default "backchannel.requests") and
// streams retrieval results back to the client.
func (s *Service) Backchannel(stream pb.BackchannelService_BackchannelServer) error {
	ctx := stream.Context()
	chName := viper.GetString("BACKCHANNEL_CHANNEL")
	if chName == "" {
		chName = "backchannel.requests"
	}
	sub := s.rdb.Subscribe(ctx, chName)
	if _, err := sub.ReceiveTimeout(ctx, config.RedisPubSubTimeout()); err != nil {
		return err
	}
	defer sub.Close()
	ch := sub.Channel()

	for {
		select {
		case msg := <-ch:
			if msg == nil {
				continue
			}
			var req pb.BackchannelRequest
			if err := json.Unmarshal([]byte(msg.Payload), &req); err != nil {
				continue
			}
			topK := req.GetTopK()
			if topK <= 0 {
				topK = 5
			}
			resp, err := s.retriever.Retrieve(ctx, &pb.RetrievalRequest{QueryText: req.GetQueryText(), TopK: topK})
			if err != nil {
				logging.Logger.Sugar().Errorf("retriever error: %v", err)
				continue
			}
			if err := stream.Send(&pb.BackchannelResponse{JobId: req.GetJobId(), Results: resp.GetResults()}); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
