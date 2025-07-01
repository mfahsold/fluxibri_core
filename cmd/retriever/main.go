package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/retriever"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

func main() {
	tlsCert := flag.String("tls-cert", "", "TLS certificate for the gRPC server")
	tlsKey := flag.String("tls-key", "", "TLS key for the gRPC server")
	clientCA := flag.String("client-ca", "", "Client CA certificate for mTLS")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	port := os.Getenv("RETRIEVER_PORT")
	if port == "" {
		port = "9001"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	var opts []grpc.ServerOption
	if *tlsCert != "" && *tlsKey != "" {
		var creds credentials.TransportCredentials
		if *clientCA != "" {
			cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
			if err != nil {
				log.Fatalf("load tls cert: %v", err)
			}
			caPEM, err := os.ReadFile(*clientCA)
			if err != nil {
				log.Fatalf("read client ca: %v", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				log.Fatalf("parse client ca")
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
				log.Fatalf("load tls cert: %v", err)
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
	pb.RegisterRetrieverServer(s, retriever.NewService())

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	reflection.Register(s)

	log.Printf("retriever listening on %s", lis.Addr())

	go func() {
		if err := s.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	log.Print("shutdown signal received")
	s.Stop()
}
