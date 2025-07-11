package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	json "github.com/goccy/go-json"

	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"net/http"
	_ "net/http/pprof"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/healthdash"
	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"

	"github.com/mfahsold/llm_local/pkg/apifetcher"
	"github.com/mfahsold/llm_local/pkg/backchannel"
	"github.com/mfahsold/llm_local/pkg/flightrecorder"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/modelpull"
	"github.com/mfahsold/llm_local/pkg/modelupdate"
	"github.com/mfahsold/llm_local/pkg/noderegistry"
	orchestratorpkg "github.com/mfahsold/llm_local/pkg/orchestrator"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

func RunE() error {
	tlsCert := flag.String("tls-cert", "", "TLS certificate for the gRPC server")
	tlsKey := flag.String("tls-key", "", "TLS key for the gRPC server")
	clientCA := flag.String("client-ca", "", "Client CA certificate for mTLS")
	flag.Parse()
	if err := config.LoadAll(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if viper.GetBool("ENABLE_PPROF") {
		port := viper.GetString("PPROF_PORT")
		if port == "" {
			port = "6060"
		}
		go func() {
			addr := "localhost:" + port
			log.Printf("pprof listening on http://%s/debug/pprof/", addr)
			if err := http.ListenAndServe(addr, nil); err != nil {
				log.Printf("pprof: %v", err)
			}
		}()
	}

	flightrecorder.Start()
	metrics.Start()
	dash := healthdash.New(map[string]string{"orchestrator": "127.0.0.1:" + config.OrchestratorPort()})
	dash.Start(ctx, 5*time.Second)
	http.Handle("/health", dash)

	models, err := modelupdate.Load()
	if err != nil {
		log.Printf("model update load: %v", err)
	}
	if len(models) > 0 {
		interval := envDuration("MODEL_UPDATE_INTERVAL_SEC", time.Hour)
		verify := envBool("VERIFY_MODEL_HEADER", false)
		mu := modelupdate.Start(ctx, models, interval, viper.GetString("MODEL_REGISTRY"), verify)
		http.Handle("/model_status", mu)
	}

	specs := loadModelSpecs()
	syncInterval := envDuration("MODEL_SYNC_INTERVAL_SEC", time.Hour)
	registry := viper.GetString("MODEL_REGISTRY")
	cancelSync := startModelSync(specs, registry, syncInterval)
	defer cancelSync()

	port := config.OrchestratorPort()
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	var opts []grpc.ServerOption
	if *tlsCert != "" && *tlsKey != "" {
		var creds credentials.TransportCredentials
		if *clientCA != "" {
			cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
			if err != nil {
				return fmt.Errorf("load tls cert: %w", err)
			}
			caPEM, err := os.ReadFile(*clientCA)
			if err != nil {
				return fmt.Errorf("read client ca: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("parse client ca")
			}
			creds = credentials.NewTLS(&tls.Config{
				Certificates: []tls.Certificate{cert},
				ClientCAs:    pool,
				ClientAuth:   tls.RequireAndVerifyClientCert,
			})
		} else {
			var err error
			creds, err = credentials.NewServerTLSFromFile(*tlsCert, *tlsKey)
			if err != nil {
				return fmt.Errorf("load tls cert: %w", err)
			}
		}
		opts = append(opts, grpc.Creds(creds))
	} else {
		opts = append(opts, grpc.Creds(insecure.NewCredentials()))
	}

	if logging.GRPCEnabled() {
		opts = append(opts,
			grpc.ChainUnaryInterceptor(logging.UnaryServerInterceptor, grpcprometheus.UnaryServerInterceptor),
			grpc.ChainStreamInterceptor(logging.StreamServerInterceptor, grpcprometheus.StreamServerInterceptor),
		)
	} else {
		opts = append(opts,
			grpc.ChainUnaryInterceptor(grpcprometheus.UnaryServerInterceptor),
			grpc.ChainStreamInterceptor(grpcprometheus.StreamServerInterceptor),
		)
	}
	s := grpc.NewServer(opts...)
	grpcprometheus.Register(s)
	nrSvc := noderegistry.NewService()
	srv, err := orchestratorpkg.NewServer(nrSvc.Registry())
	if err != nil {
		return fmt.Errorf("init server: %w", err)
	}

	pb.RegisterLLMServiceServer(s, srv)
	pb.RegisterNodeRegistryServer(s, nrSvc)
	pb.RegisterBackchannelServiceServer(s, backchannel.NewService(srv.RDB, srv.Retriever))
	pb.RegisterAPIFetcherServer(s, apifetcher.NewService())
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	reflection.Register(s)
	interval := envDuration("REDIS_HEALTH_INTERVAL_SEC", 10*time.Second)
	cancelHealth := startHealthWatch(healthSrv, srv.RDB, interval)
	log.Printf("gRPC server listening on %s", lis.Addr())

	go func() {
		if err := s.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	log.Print("shutdown signal received")
	s.Stop()
	nrSvc.Close()
	srv.Close()
	cancelHealth()
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
