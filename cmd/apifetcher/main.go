package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/redis/go-redis/v9"
	otelgrpc "go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"

	"github.com/mfahsold/llm_local/pkg/apifetcher"
	"github.com/mfahsold/llm_local/pkg/apifetcher/cache"
	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/logging"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

func RunE() error {
	config.Load()
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()

	cacheTTL := flag.Duration("cache-ttl", 0, "cache duration, 0 disables")
	port := flag.String("port", "9005", "listen port")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lis, err := net.Listen("tcp", ":"+*port)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	opts := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(
			otelgrpc.UnaryServerInterceptor(),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			otelgrpc.StreamServerInterceptor(),
			grpcprometheus.StreamServerInterceptor,
		),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    config.GRPCKeepaliveTime(),
			Timeout: config.GRPCKeepaliveTimeout(),
		}),
	}
	s := grpc.NewServer(opts...)
	grpcprometheus.Register(s)

	var svc *apifetcher.Service
	if *cacheTTL > 0 {
		host := os.Getenv("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
		port := os.Getenv("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
		rdb := redis.NewClient(&redis.Options{
			Addr:        host + ":" + port,
			Password:    os.Getenv("REDIS_PASSWORD"),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		svc = apifetcher.NewServiceWithCache(cache.NewRedisStore(rdb), *cacheTTL)
	} else {
		svc = apifetcher.NewService()
	}
	pb.RegisterAPIFetcherServer(s, svc)
	reflection.Register(s)

	go func() {
		if err := s.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logging.Logger.Sugar().Fatalf("serve: %v", err)
		}
	}()
	logging.Logger.Sugar().Infof("apifetcher listening on %s", lis.Addr())

	<-ctx.Done()
	logging.Logger.Sugar().Infof("shutdown signal received")
	s.Stop()
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
