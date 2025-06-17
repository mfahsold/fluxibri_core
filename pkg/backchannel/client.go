package backchannel

import (
	"context"
	"encoding/json"
	"log"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
)

// Client maintains a streaming connection to the BackchannelService and
// stores incoming context snippets in Redis.
type Client struct {
	rdb   *redis.Client
	ready chan struct{}
}

// StartClient opens the gRPC backchannel stream and launches a goroutine to
// persist all responses under `ctx:<job_id>`. The returned Client becomes ready
// once the stream is established.
func StartClient(ctx context.Context, stub pb.BackchannelServiceClient, rdb *redis.Client) (*Client, error) {
	stream, err := stub.Backchannel(ctx)
	if err != nil {
		return nil, err
	}
	c := &Client{rdb: rdb, ready: make(chan struct{})}
	go c.listen(ctx, stream)
	return c, nil
}

func (c *Client) listen(ctx context.Context, stream pb.BackchannelService_BackchannelClient) {
	close(c.ready)
	for {
		resp, err := stream.Recv()
		if err != nil {
			log.Printf("backchannel recv: %v", err)
			return
		}
		docs := make([]string, 0, len(resp.GetResults()))
		for _, d := range resp.GetResults() {
			docs = append(docs, d.GetContent())
		}
		data, err := json.Marshal(docs)
		if err != nil {
			log.Printf("json marshal docs: %v", err)
			continue
		}
		c.rdb.Set(ctx, "ctx:"+resp.GetJobId(), string(data), 0)
	}
}

// Wait blocks until the gRPC stream is ready.
func (c *Client) Wait() {
	<-c.ready
}

// Request publishes a context request for this client.
func (c *Client) Request(ctx context.Context, jobID, query string, topK int) error {
	return SendRequest(ctx, c.rdb, jobID, query, topK)
}

// SendRequest publishes a context request via Redis so the orchestrator can
// retrieve additional documents.
func SendRequest(ctx context.Context, rdb *redis.Client, jobID, query string, topK int) error {
	req := pb.BackchannelRequest{JobId: jobID, QueryText: query, TopK: int32(topK)}
	data, err := json.Marshal(&req)
	if err != nil {
		return err
	}
	return rdb.Publish(ctx, "backchannel.requests", string(data)).Err()
}
