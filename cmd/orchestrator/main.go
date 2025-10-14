// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"net/http"
	_ "net/http/pprof"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/healthdash"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"

	"github.com/mfahsold/fluxibri_core/pkg/apifetcher"
	"github.com/mfahsold/fluxibri_core/pkg/backchannel"
	"github.com/mfahsold/fluxibri_core/pkg/flightrecorder"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/modelpull"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	orchestratorpkg "github.com/mfahsold/fluxibri_core/pkg/orchestrator"

	"path/filepath"

	"strings"

	honeyserver "github.com/mfahsold/fluxibri_core/pkg/honeybadger/server"
	honeypb "github.com/mfahsold/fluxibri_core/proto/fluxibri/honeybadger"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	tlsCert := flag.String("tls-cert", "", "TLS certificate for the gRPC server")
	tlsKey := flag.String("tls-key", "", "TLS key for the gRPC server")
	clientCA := flag.String("client-ca", "", "Client CA certificate for mTLS")
	retrCa := flag.String("retriever-ca", "", "CA certificate to verify the retriever")
	retrCert := flag.String("retriever-cert", "", "Client certificate for the retriever connection")
	retrKey := flag.String("retriever-key", "", "Client key for the retriever connection")
	flag.Parse()

	// Helper: Get TLS config from flag or viper (env vars take precedence over flags)
	getTLSConfig := func(flagVal *string, envKey string) string {
		if envVal := viper.GetString(envKey); envVal != "" {
			return envVal
		}
		if *flagVal != "" {
			return *flagVal
		}
		return ""
	}

	var retrCreds credentials.TransportCredentials
	if *retrCa != "" || (*retrCert != "" && *retrKey != "") {
		tlsConf := &tls.Config{}
		if *retrCa != "" {
			caPEM, err := os.ReadFile(*retrCa)
			if err != nil {
				return fmt.Errorf("read retriever ca: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("parse retriever ca")
			}
			tlsConf.RootCAs = pool
		}
		if *retrCert != "" && *retrKey != "" {
			cert, err := tls.LoadX509KeyPair(*retrCert, *retrKey)
			if err != nil {
				return fmt.Errorf("load retriever cert: %w", err)
			}
			tlsConf.Certificates = []tls.Certificate{cert}
		}
		retrCreds = credentials.NewTLS(tlsConf)
	}
	if err := config.LoadAll(); err != nil {
		return err
	}
	if err := config.LoadAndSetBackendConfig(); err != nil {
		// For now, we'll log this as a warning instead of a fatal error
		// to allow the system to function without a backend config.
		logging.Logger.Sugar().Warnf("failed to load backend registry: %v", err)
	}

	// Validate critical embedding configuration early (fail-fast on misconfiguration)
	if err := config.ValidateEmbeddingConfig(); err != nil {
		logging.Logger.Sugar().Errorf("❌ Embedding configuration validation failed: %v", err)
		logging.Logger.Sugar().Error("Please check EMBED_GRPC_ADDR, EMBED_INSECURE, or EMBED_ENDPOINT environment variables")
		return fmt.Errorf("embedding config validation: %w", err)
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
			logging.Logger.Sugar().Infof("pprof listening on http://%s/debug/pprof/", addr)
			if err := http.ListenAndServe(addr, nil); err != nil {
				logging.Logger.Sugar().Errorf("pprof: %v", err)
			}
		}()
	}

	flightrecorder.Start()
	if _, err := metrics.Start(":"+config.PrometheusPort(), nil); err != nil {
		log.Printf("metrics listen: %v", err)
	}
	defer func() { _ = metrics.Stop(context.Background()) }()
	dash := healthdash.New(map[string]string{"orchestrator": "127.0.0.1:" + config.OrchestratorPort()})
	dash.Start(ctx, 5*time.Second)
	http.Handle("/health", dash)

	models, err := modelupdate.Load()
	if err != nil {
		logging.Logger.Sugar().Errorf("model update load: %v", err)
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
	// TLS config: environment variables (GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE) take precedence over flags
	tlsCertPath := getTLSConfig(tlsCert, "GRPC_CERT_FILE")
	tlsKeyPath := getTLSConfig(tlsKey, "GRPC_KEY_FILE")
	clientCAPath := getTLSConfig(clientCA, "GRPC_CA_FILE")

	if tlsCertPath != "" && tlsKeyPath != "" {
		var creds credentials.TransportCredentials
		if clientCAPath != "" {
			cert, err := tls.LoadX509KeyPair(tlsCertPath, tlsKeyPath)
			if err != nil {
				return fmt.Errorf("load tls cert: %w", err)
			}
			caPEM, err := os.ReadFile(clientCAPath)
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
				NextProtos:   []string{"h2"},
			})
			logging.Logger.Sugar().Infof("TLS enabled (mTLS required) - cert: %s, ca: %s", tlsCertPath, clientCAPath)
		} else {
			pair, err := tls.LoadX509KeyPair(tlsCertPath, tlsKeyPath)
			if err != nil {
				return fmt.Errorf("load tls cert: %w", err)
			}
			creds = credentials.NewTLS(&tls.Config{
				Certificates: []tls.Certificate{pair},
				NextProtos:   []string{"h2"},
			})
			logging.Logger.Sugar().Info("TLS enabled")
		}
		opts = append(opts, grpc.Creds(creds))
	} else {
		opts = append(opts, grpc.Creds(insecure.NewCredentials()))
		logging.Logger.Sugar().Warn("TLS disabled — running insecure gRPC")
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
	opts = append(opts, grpc.KeepaliveParams(keepalive.ServerParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
	minTime := config.GRPCKeepaliveTime()
	if minTime <= 0 {
		minTime = 10 * time.Second
	}
	if minTime > 2*time.Second {
		minTime -= time.Second
	}
	opts = append(opts, grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: minTime, PermitWithoutStream: true}))
	s := grpc.NewServer(opts...)
	grpcprometheus.Register(s)
	nrSvc, err := noderegistry.NewService()
	if err != nil {
		return fmt.Errorf("init node registry: %w", err)
	}
	srv, err := orchestratorpkg.NewServer(nrSvc.Registry(), retrCreds)
	if err != nil {
		return fmt.Errorf("init server: %w", err)
	}

	pb.RegisterLLMServiceServer(s, srv)
	pb.RegisterOrchestratorServer(s, srv)
	pb.RegisterNodeRegistryServer(s, nrSvc)
	pb.RegisterBackchannelServiceServer(s, backchannel.NewService(srv.RDB, srv.Retriever))
	pb.RegisterAPIFetcherServer(s, apifetcher.NewService())
	// Register Honey Badger negotiator on the same gRPC server
	hb := &honeyserver.Server{}
	honeypb.RegisterHoneyNegotiatorServer(s, hb)
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	reflection.Register(s)
	interval := envDuration("REDIS_HEALTH_INTERVAL_SEC", 10*time.Second)
	cancelHealth := startHealthWatch(healthSrv, srv.RDB, nrSvc.Registry(), interval)
	logging.Logger.Sugar().Infof("gRPC server listening on %s", lis.Addr())

	go func() {
		if err := s.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logging.Logger.Sugar().Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	logging.Logger.Sugar().Infof("shutdown signal received")
	grace := envDuration("ORCHESTRATOR_GRACEFUL_STOP_SEC", 10*time.Second)
	force := envDuration("ORCHESTRATOR_FORCE_STOP_SEC", 5*time.Second)
	stopGRPCServerWithTimeout(s, grace, force)
	cancelHealth()
	nrSvc.Close()
	srv.Close()
	return nil
}

func stopGRPCServerWithTimeout(s *grpc.Server, grace, force time.Duration) {
	done := make(chan struct{})
	go func() {
		s.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
		return
	case <-time.After(grace):
		logging.Logger.Sugar().Warnf("graceful shutdown exceeded %s; forcing stop", grace)
		s.Stop()
	}
	select {
	case <-done:
	case <-time.After(force):
		logging.Logger.Sugar().Warnf("gRPC server still stopping after extra %s", force)
	}
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func envDuration(key string, def time.Duration) time.Duration {
	if sec := viper.GetInt(key); sec > 0 {
		return time.Duration(sec) * time.Second
	}
	return def
}

func envBool(key string, def bool) bool {
	if viper.IsSet(key) {
		return viper.GetBool(key)
	}
	return def
}

func startHealthWatch(h *health.Server, rdb *redis.Client, reg noderegistry.Registry, interval time.Duration) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())

	services := []string{
		pb.LLMService_ServiceDesc.ServiceName,
		pb.Orchestrator_ServiceDesc.ServiceName,
		pb.NodeRegistry_ServiceDesc.ServiceName,
		pb.BackchannelService_ServiceDesc.ServiceName,
		pb.APIFetcher_ServiceDesc.ServiceName,
		honeypb.HoneyNegotiator_ServiceDesc.ServiceName,
	}

	setStatus := func(status healthpb.HealthCheckResponse_ServingStatus) {
		h.SetServingStatus("", status)
		for _, svc := range services {
			h.SetServingStatus(svc, status)
		}
	}

	setStatus(healthpb.HealthCheckResponse_NOT_SERVING)

	check := func() {
		c, cancelPing := context.WithTimeout(ctx, time.Second)
		defer cancelPing()
		status := healthpb.HealthCheckResponse_SERVING
		if err := rdb.Ping(c).Err(); err != nil {
			logging.Logger.Sugar().Warnf("healthcheck redis ping failed: %v", err)
			status = healthpb.HealthCheckResponse_NOT_SERVING
		}
		if status == healthpb.HealthCheckResponse_SERVING && reg != nil {
			if err := reg.HealthCheck(c); err != nil {
				logging.Logger.Sugar().Warnf("healthcheck registry failed: %v", err)
				status = healthpb.HealthCheckResponse_NOT_SERVING
			}
		}
		setStatus(status)
	}

	check()

	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				check()
			}
		}
	}()

	return cancel
}

type modelSpec struct {
	name string
	repo string
	path string
}

func loadModelSpecs() []modelSpec {
	models, err := modelupdate.Load()
	if err == nil && len(models) > 0 {
		specs := make([]modelSpec, 0, len(models))
		for _, m := range models {
			name := m.Name
			if name == "" {
				name = filepath.Base(m.Path)
			}
			specs = append(specs, modelSpec{name: name, repo: m.Src, path: m.Path})
		}
		return specs
	}
	pairs := []struct{ repoEnv, pathEnv, name string }{
		{"SMALL_MODEL_REPO", "SMALL_MODEL_PATH", "small"},
		{"MICRO_MODEL_REPO", "MICRO_MODEL_PATH", "micro"},
		{"BIG_MODEL_REPO", "BIG_MODEL_PATH", "big"},
		{"ONNX_MODEL_REPO", "ONNX_MODEL_PATH", "onnx"},
	}
	var specs []modelSpec
	for _, p := range pairs {
		repo := viper.GetString(p.repoEnv)
		path := os.ExpandEnv(viper.GetString(p.pathEnv))
		if repo != "" && path != "" {
			specs = append(specs, modelSpec{name: p.name, repo: repo, path: path})
		}
	}
	return specs
}

func syncModels(specs []modelSpec, registry string, digests map[string]string) {
	for _, m := range specs {
		digest, err := modelpull.Pull(m.repo, m.path, registry, "", false, nil)
		if err != nil {
			logging.Logger.Sugar().Errorf("model sync %s: %v", m.name, err)
			continue
		}
		if digests[m.path] != digest {
			digests[m.path] = digest
			logging.Logger.Sugar().Infof("model updated %s -> %s", m.name, digest)
			metrics.ModelSyncs.WithLabelValues(m.name).Inc()
		}
	}
}

func startModelSync(specs []modelSpec, registry string, interval time.Duration) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	if len(specs) == 0 {
		return cancel
	}
	digests := make(map[string]string)
	// If no HF token is available and specs target Hugging Face, skip sync to
	// avoid repeated 401 noise. Users can run 'fluxibri model env --download'
	// or set HF_TOKEN to enable automatic sync later.
	// If HF_TOKEN is missing, skip sync when any spec targets huggingface.co
	token := config.GetEnvDirect("HF_TOKEN")
	if token == "" {
		for _, m := range specs {
			if strings.Contains(registry, "huggingface.co") || strings.Contains(m.repo, "huggingface.co") {
				logging.Logger.Sugar().Warn("HF_TOKEN not set; skipping model auto-sync. Run 'huggingface-cli login' or set HF_TOKEN, or run 'fluxibri model env --download'.")
				return cancel
			}
		}
	} else {
		// If token is present but invalid (causes 401), validate it once and skip sync on invalid
		for _, m := range specs {
			if strings.Contains(registry, "huggingface.co") || strings.Contains(m.repo, "huggingface.co") {
				if !hfTokenValid(token) {
					logging.Logger.Sugar().Warn("HF_TOKEN set but invalid or unauthorized for Hugging Face; skipping model auto-sync. Verify token with 'huggingface-cli whoami' or update HF_TOKEN.")
					return cancel
				}
				break
			}
		}
	}
	check := func() { syncModels(specs, registry, digests) }
	go func() {
		// Run the initial sync in the background so orchestrator startup is not blocked
		check()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				check()
			}
		}
	}()
	return cancel
}

// hfTokenValid performs a lightweight validation of the provided HF token by
// calling the Hugging Face whoami endpoint. Returns true if token is valid.
func hfTokenValid(token string) bool {
	if token == "" {
		return false
	}
	req, err := http.NewRequest(http.MethodGet, "https://huggingface.co/api/whoami-v2", nil)
	if err != nil {
		logging.Logger.Sugar().Warnf("hfTokenValid: create request: %v", err)
		return false
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		logging.Logger.Sugar().Warnf("hfTokenValid: request failed: %v", err)
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		return true
	}
	logging.Logger.Sugar().Warnf("hfTokenValid: unexpected status %d", resp.StatusCode)
	return false
}
