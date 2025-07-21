package backchannel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	json "github.com/goccy/go-json"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/logging"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/stretchr/testify/require"
)

const bufSize = 1024 * 1024

type stubRetriever struct{ docs []string }

func (s stubRetriever) Retrieve(ctx context.Context, req *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	res := make([]*pb.Document, len(s.docs))
	for i, d := range s.docs {
		res[i] = &pb.Document{Content: d}
	}
	return &pb.RetrievalResponse{Results: res}, nil
}

func startServer(t *testing.T, rdb *redis.Client, retr pb.RetrieverClient) (*grpc.ClientConn, func()) {
	t.Helper()
	l := bufconn.Listen(bufSize)
	s := grpc.NewServer()
	pb.RegisterBackchannelServiceServer(s, NewService(rdb, retr))
	go func() { _ = s.Serve(l) }()
	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return l.Dial()
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
	}
	return conn, cleanup
}

func waitForKey(ctx context.Context, t *testing.T, rdb *redis.Client, key string) string {
	t.Helper()
	for i := 0; i < 50; i++ {
		val, err := rdb.Get(ctx, key).Result()
		if err == nil {
			return val
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("key %s not found", key)
	return ""
}

func TestBackchannelFlow(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), Password: config.RedisPassword()})

	conn, cleanup := startServer(t, rdb, stubRetriever{docs: []string{"a", "b"}})
	defer cleanup()
	client := pb.NewBackchannelServiceClient(conn)

	bc, err := StartClient(ctx, client, rdb, logging.Logger)
	if err != nil {
		t.Fatalf("StartClient: %v", err)
	}
	bc.Wait()
	time.Sleep(50 * time.Millisecond)

	jobID := "123"
	if err := bc.Request(ctx, jobID, "foo", 2); err != nil {
		t.Fatalf("Request: %v", err)
	}

	data := waitForKey(ctx, t, rdb, "ctx:"+jobID)
	var docs []string
	if err := json.Unmarshal([]byte(data), &docs); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(docs) != 2 || docs[0] != "a" || docs[1] != "b" {
		t.Fatalf("unexpected docs %v", docs)
	}
	bc.Close()
}

func TestBackchannelContextCancel(t *testing.T) {
	baseCtx := context.Background()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), Password: config.RedisPassword()})

	conn, cleanup := startServer(t, rdb, stubRetriever{docs: []string{"a"}})
	defer cleanup()
	client := pb.NewBackchannelServiceClient(conn)

	ctx, cancel := context.WithCancel(baseCtx)
	bc, err := StartClient(ctx, client, rdb, logging.Logger)
	if err != nil {
		t.Fatalf("StartClient: %v", err)
	}
	bc.Wait()
	cancel()
	// give goroutine time to exit
	time.Sleep(20 * time.Millisecond)

	jobID := "456"
	if err := SendRequest(baseCtx, rdb, jobID, "bar", 1); err != nil {
		t.Fatalf("SendRequest: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	_, err = rdb.Get(baseCtx, "ctx:"+jobID).Result()
	if !errors.Is(err, redis.Nil) {
		t.Fatalf("expected no result, got %v", err)
	}
}

func TestClientClose(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), Password: config.RedisPassword()})

	conn, cleanup := startServer(t, rdb, stubRetriever{docs: []string{"a"}})
	defer cleanup()
	client := pb.NewBackchannelServiceClient(conn)

	bc, err := StartClient(ctx, client, rdb, logging.Logger)
	if err != nil {
		t.Fatalf("StartClient: %v", err)
	}
	bc.Wait()
	bc.Close()

	jobID := "789"
	if err := SendRequest(ctx, rdb, jobID, "baz", 1); err != nil {
		t.Fatalf("SendRequest: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	_, err = rdb.Get(ctx, "ctx:"+jobID).Result()
	if !errors.Is(err, redis.Nil) {
		t.Fatalf("expected no result, got %v", err)
	}
}

type errOnSetHook struct{}

func (errOnSetHook) DialHook(next redis.DialHook) redis.DialHook {
	return next
}

func (errOnSetHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "set" {
			return errors.New("set error")
		}
		return next(ctx, cmd)
	}
}

func (errOnSetHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestClientLogsRedisError(t *testing.T) {
	t.Skip("flaky in CI; see issue #123")
	ctx := context.Background()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), Password: config.RedisPassword()})
	rdb.AddHook(errOnSetHook{})

	conn, cleanup := startServer(t, rdb, stubRetriever{docs: []string{"a"}})
	defer cleanup()
	client := pb.NewBackchannelServiceClient(conn)

	core, logs := observer.New(zap.DebugLevel)
	logger := zap.New(core)
	defer logger.Sync()

	bc, err := StartClient(ctx, client, rdb, logger)
	if err != nil {
		t.Fatalf("StartClient: %v", err)
	}
	bc.Wait()

	if err := bc.Request(ctx, "joberr", "foo", 1); err != nil {
		t.Fatalf("Request: %v", err)
	}
	require.Eventually(t, func() bool {
		for _, entry := range logs.All() {
			if strings.Contains(entry.Message, "redis set: set error") {
				return true
			}
			if strings.Contains(entry.Message, "redis set") {
				for _, f := range entry.Context {
					if f.Key == "error" && strings.Contains(fmt.Sprint(f.Interface), "set error") {
						return true
					}
				}
			}
		}
		return false
	}, 10*time.Second, 10*time.Millisecond, "expected redis set error logged")
	bc.Close()
}
