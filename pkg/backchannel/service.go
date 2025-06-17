package backchannel

import (
	"encoding/json"
	"log"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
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

// Backchannel listens for context requests on the Redis channel "backchannel.requests"
// and streams retrieval results back to the client.
func (s *Service) Backchannel(stream pb.BackchannelService_BackchannelServer) error {
	ctx := stream.Context()
	sub := s.rdb.Subscribe(ctx, "backchannel.requests")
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
				log.Printf("retriever error: %v", err)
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
