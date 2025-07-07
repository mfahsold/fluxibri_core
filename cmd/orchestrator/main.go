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
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	json "github.com/goccy/go-json"

	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"net/http"
	_ "net/http/pprof"

	"github.com/google/uuid"
	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	gtranslate "github.com/bregydoc/gtranslate"
	"github.com/mfahsold/llm_local/pkg/apifetcher"
	"github.com/mfahsold/llm_local/pkg/backchannel"
	"github.com/mfahsold/llm_local/pkg/flightrecorder"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/modelpull"
	"github.com/mfahsold/llm_local/pkg/modelupdate"
	"github.com/mfahsold/llm_local/pkg/noderegistry"
	orchestratorpkg "github.com/mfahsold/llm_local/pkg/orchestrator"
	"github.com/mfahsold/llm_local/pkg/scheduler"
	"github.com/mfahsold/llm_local/pkg/wol"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

var translate = func(text string) (string, error) {
	return gtranslate.TranslateWithParams(text, gtranslate.TranslationParams{From: "auto", To: "en"})
}

type server struct {
	pb.UnimplementedLLMServiceServer
	rdb         *redis.Client
	retriever   pb.RetrieverClient
	retrConn    *grpc.ClientConn
	wolPort     int
	registry    *noderegistry.NodeRegistry
	jobTimeout  time.Duration
	retrTimeout time.Duration
	queueMicro  string
	queueSmall  string
	queueBig    string
	mode        atomic.Value
	decorators  orchestratorpkg.PromptDecorators
}

func (s *server) Close() {
	if s.rdb != nil {
		s.rdb.Close()
	}
	if s.retrConn != nil {
		s.retrConn.Close()
	}
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			return time.Duration(sec) * time.Second
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

// startHealthWatch updates the gRPC health status based on Redis connectivity.
// It runs a ping check at the specified interval and returns a cancel function
// to stop the goroutine.
func startHealthWatch(h *health.Server, rdb *redis.Client, interval time.Duration) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())

	check := func() {
		c, done := context.WithTimeout(ctx, time.Second)
		if err := rdb.Ping(c).Err(); err != nil {
			h.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		} else {
			h.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
		}
		done()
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
	pairs := []struct{ repoEnv, pathEnv, name string }{
		{"SMALL_MODEL_REPO", "SMALL_MODEL_PATH", "small"},
		{"MICRO_MODEL_REPO", "MICRO_MODEL_PATH", "micro"},
		{"BIG_MODEL_REPO", "BIG_MODEL_PATH", "big"},
		{"ONNX_MODEL_REPO", "ONNX_MODEL_PATH", "onnx"},
	}
	var specs []modelSpec
	for _, p := range pairs {
		repo := os.Getenv(p.repoEnv)
		path := os.ExpandEnv(os.Getenv(p.pathEnv))
		if repo != "" && path != "" {
			specs = append(specs, modelSpec{name: p.name, repo: repo, path: path})
		}
	}
	return specs
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func syncModels(specs []modelSpec, registry string, digests map[string]string) {
	for _, m := range specs {
		digest, err := modelpull.Pull(m.repo, m.path, registry, "", false)
		if err != nil {
			log.Printf("model sync %s: %v", m.name, err)
			continue
		}
		if digests[m.path] != digest {
			digests[m.path] = digest
			log.Printf("model updated %s -> %s", m.name, digest)
			metrics.ModelSyncs.WithLabelValues(m.name).Inc()
		}
	}
}

func startModelSync(specs []modelSpec, registry string, interval time.Duration) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	digests := make(map[string]string)
	check := func() { syncModels(specs, registry, digests) }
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

func (s *server) hardwareInfo() map[string]scheduler.HardwareInfo {
	nodes := s.registry.List()
	out := make(map[string]scheduler.HardwareInfo)
	for _, n := range nodes {
		data, ok := s.registry.GetHardwareInfo(n.Name)
		if !ok {
			continue
		}

		// First try to parse the protobuf representation used by workers
		var pbInfo pb.HardwareInfo
		if err := json.Unmarshal(data, &pbInfo); err == nil &&
			(pbInfo.Cores != 0 || pbInfo.MemoryGb != 0 || pbInfo.HasGpu) {
			out[n.Name] = scheduler.HardwareInfo{
				Cores:    int(pbInfo.GetCores()),
				MemoryGB: int(pbInfo.GetMemoryGb()),
				HasGPU:   pbInfo.GetHasGpu(),
			}
			continue
		}

		// Fall back to the legacy hardware_inventory format
		var inv struct {
			CPUCount      int      `json:"cpu_count"`
			TotalMemoryGB float64  `json:"total_memory_gb"`
			GPU           []string `json:"gpu"`
		}
		if err := json.Unmarshal(data, &inv); err != nil {
			continue
		}
		out[n.Name] = scheduler.HardwareInfo{
			Cores:    inv.CPUCount,
			MemoryGB: int(inv.TotalMemoryGB),
			HasGPU:   len(inv.GPU) > 0,
		}
	}
	return out
}

func sanitizeText(s string) string {
	s = strings.ReplaceAll(s, "{", "")
	s = strings.ReplaceAll(s, "}", "")
	return s
}

func (s *server) assemblePrompt(ctx context.Context, prompt string, doTranslate bool) string {
	topK := ctxTopK()
	c, cancel := context.WithTimeout(ctx, s.retrTimeout)
	resp, err := s.retriever.Retrieve(c, &pb.RetrievalRequest{QueryText: prompt, TopK: int32(topK)})
	cancel()
	var snippets []string
	if doTranslate && err == nil && len(resp.GetResults()) == 0 && translate != nil {
		if eng, tErr := translate(prompt); tErr == nil && eng != prompt {
			c2, cancel2 := context.WithTimeout(ctx, s.retrTimeout)
			resp, err = s.retriever.Retrieve(c2, &pb.RetrievalRequest{QueryText: eng, TopK: int32(topK)})
			cancel2()
		}
	}
	if err == nil {
		for _, d := range resp.GetResults() {
			snippets = append(snippets, sanitizeText(strings.TrimSpace(d.GetContent())))
		}
	} else {
		log.Printf("retriever error: %v", err)
	}
	joined := strings.Join(snippets, "\n")
	systemPrompt := os.Getenv("SYSTEM_PROMPT")
	if systemPrompt == "" {
		systemPrompt = "Answer precisely based on the documents."
	}
	cleanPrompt := sanitizeText(prompt)
	cleanPrompt = s.decorators.Apply(cleanPrompt)

	return systemPrompt + "\n\n[CONTEXT]\n" + joined + "\n\n[QUESTION]\n" + cleanPrompt
}

type job struct {
	JobID  string `json:"job_id"`
	Prompt string `json:"prompt"`
}

func (s *server) enqueueJob(ctx context.Context, j job, node string) error {
	q := s.queueSmall
	if node == "worker_micro" {
		q = s.queueMicro
	} else if node == "worker_big" {
		q = s.queueBig
	}
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return s.rdb.XAdd(ctx, &redis.XAddArgs{Stream: q, Values: map[string]any{"data": string(data)}}).Err()
}

func (s *server) awaitResult(ctx context.Context, jobID string) (string, error) {
	key := "result:" + jobID
	res, err := s.rdb.BRPop(ctx, 0, key).Result()
	if err != nil || len(res) != 2 {
		return "", err
	}
	var out struct {
		Output string `json:"output"`
	}
	if err := json.Unmarshal([]byte(res[1]), &out); err != nil {
		return "", err
	}
	return out.Output, nil
}

func (s *server) currentMode() string {
	if v, ok := s.mode.Load().(string); ok && v != "" {
		return v
	}
	return "eco"
}

// ctxTopK reads CTX_TOP_K and defaults to 4 when unset or invalid.
func ctxTopK() int {
	if v := os.Getenv("CTX_TOP_K"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 4
}

// selectWorker chooses the target node for a job.
// It consults the NodeRegistry and falls back to
// the current energy mode when scheduling fails.
func (s *server) selectWorker() string {
	mode := s.currentMode()
	node, err := orchestratorpkg.SelectWorker(s.registry, s.hardwareInfo(), mode)
	if err != nil {
		log.Printf("scheduler error: %v", err)
		if mode == "performance" {
			return "worker_big"
		}
		return "worker_small"
	}
	log.Printf("job scheduled on %s", node)
	metrics.JobsScheduled.WithLabelValues(node).Inc()
	return node
}

func newServer(reg *noderegistry.NodeRegistry) (*server, error) {
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	db := 0
	if v := os.Getenv("REDIS_DB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			db = n
		}
	}
	rdb := redis.NewClient(&redis.Options{Addr: host + ":" + port, DB: db})
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if err := rdb.Ping(c).Err(); err != nil {
		cancel()
		return nil, err
	}
	cancel()

	retrAddr := os.Getenv("RETRIEVER_ADDR")
	if retrAddr == "" {
		retrAddr = "localhost:9100"
	}
	dialCtx, cancelDial := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelDial()
	conn, err := grpc.DialContext(dialCtx, retrAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
	if err != nil {
		return nil, err
	}
	stub := pb.NewRetrieverClient(conn)

	wolPort := 9
	if v := os.Getenv("BIG_MODEL_WOL_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			wolPort = p
		}
	}

	timeout := envDuration("JOB_TIMEOUT_SEC", 60*time.Second)
	rTimeout := envDuration("RETRIEVER_TIMEOUT_SEC", 10*time.Second)

	qMicro := os.Getenv("JOB_QUEUE_MICRO")
	if qMicro == "" {
		qMicro = "jobs.micro"
	}
	qSmall := os.Getenv("JOB_QUEUE_SMALL")
	if qSmall == "" {
		qSmall = "jobs.small"
	}
	qBig := os.Getenv("JOB_QUEUE_BIG")
	if qBig == "" {
		qBig = "jobs.big"
	}
	dec := orchestratorpkg.PromptDecorators{
		PepTalk:      os.Getenv("PEP_TALK"),
		FantasyWorld: os.Getenv("FANTASY_WORLD"),
	}
	s := &server{
		rdb:         rdb,
		retriever:   stub,
		retrConn:    conn,
		wolPort:     wolPort,
		registry:    reg,
		jobTimeout:  timeout,
		retrTimeout: rTimeout,
		queueMicro:  qMicro,
		queueSmall:  qSmall,
		queueBig:    qBig,
		decorators:  dec,
	}
	m := os.Getenv("ENERGY_MODE")
	if m == "" {
		m = "eco"
	}
	s.mode.Store(m)
	return s, nil
}

func (s *server) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingReply, error) {
	return &pb.PingReply{Msg: "pong"}, nil
}

func (s *server) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
	jobID := uuid.NewString()
	combined := s.assemblePrompt(ctx, req.GetPrompt(), req.GetTranslate())
	j := job{JobID: jobID, Prompt: combined}
	node := s.selectWorker()
	if err := s.enqueueJob(ctx, j, node); err != nil {
		return nil, err
	}
	c, cancel := context.WithTimeout(ctx, s.jobTimeout)
	defer cancel()
	out, err := s.awaitResult(c, jobID)
	if err != nil {
		return nil, err
	}
	return &pb.GenerateResponse{OutputText: out, Eos: true}, nil
}

func (s *server) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
	ctx, cancel := context.WithTimeout(stream.Context(), s.jobTimeout)
	defer cancel()
	jobID := uuid.NewString()
	combined := s.assemblePrompt(ctx, req.GetPrompt(), req.GetTranslate())
	j := job{JobID: jobID, Prompt: combined}
	node := s.selectWorker()
	if err := s.enqueueJob(ctx, j, node); err != nil {
		return err
	}
	pubsub := s.rdb.Subscribe(ctx, "stream:"+jobID)
	defer pubsub.Close()
	ch := pubsub.Channel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case msg := <-ch:
			if msg != nil {
				if err := stream.Send(&pb.GenerateResponse{OutputText: msg.Payload, Eos: false}); err != nil {
					return err
				}
			}
		case <-ticker.C:
			exists, _ := s.rdb.Exists(ctx, "result:"+jobID).Result()
			if exists == 1 {
				stream.Send(&pb.GenerateResponse{OutputText: "", Eos: true})
				return nil
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *server) WakeWorker(ctx context.Context, req *pb.WakeWorkerRequest) (*pb.WakeWorkerReply, error) {
	ok, _ := wol.SendMagicPacket(req.GetMac(), req.GetIp(), s.wolPort)
	return &pb.WakeWorkerReply{Awake: ok}, nil
}

func (s *server) SetEnergyMode(ctx context.Context, req *pb.SetEnergyModeRequest) (*pb.SetEnergyModeReply, error) {
	mode := req.GetMode()
	if mode == "" {
		return nil, status.Error(codes.InvalidArgument, "mode required")
	}
	s.mode.Store(mode)
	os.Setenv("ENERGY_MODE", mode)
	return &pb.SetEnergyModeReply{Ok: true}, nil
}

func main() {
	tlsCert := flag.String("tls-cert", "", "TLS certificate for the gRPC server")
	tlsKey := flag.String("tls-key", "", "TLS key for the gRPC server")
	clientCA := flag.String("client-ca", "", "Client CA certificate for mTLS")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if os.Getenv("ENABLE_PPROF") == "1" || strings.ToLower(os.Getenv("ENABLE_PPROF")) == "true" {
		port := os.Getenv("PPROF_PORT")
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

	models, err := modelupdate.Load()
	if err != nil {
		log.Printf("model update load: %v", err)
	}
	if len(models) > 0 {
		interval := envDuration("MODEL_UPDATE_INTERVAL_SEC", time.Hour)
		verify := envBool("VERIFY_MODEL_HEADER", false)
		mu := modelupdate.Start(ctx, models, interval, os.Getenv("MODEL_REGISTRY"), verify)
		http.Handle("/model_status", mu)
	}

	specs := loadModelSpecs()
	syncInterval := envDuration("MODEL_SYNC_INTERVAL_SEC", time.Hour)
	registry := os.Getenv("MODEL_REGISTRY")
	cancelSync := startModelSync(specs, registry, syncInterval)
	defer cancelSync()

	port := os.Getenv("ORCHESTRATOR_GRPC_PORT")
	if port == "" {
		port = "9000"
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
	grpcprometheus.Register(s)
	nrSvc := noderegistry.NewService()
	srv, err := newServer(nrSvc.Registry())
	if err != nil {
		log.Fatalf("init server: %v", err)
	}

	pb.RegisterLLMServiceServer(s, srv)
	pb.RegisterNodeRegistryServer(s, nrSvc)
	pb.RegisterBackchannelServiceServer(s, backchannel.NewService(srv.rdb, srv.retriever))
	pb.RegisterAPIFetcherServer(s, apifetcher.NewService())
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	reflection.Register(s)
	interval := envDuration("REDIS_HEALTH_INTERVAL_SEC", 10*time.Second)
	cancelHealth := startHealthWatch(healthSrv, srv.rdb, interval)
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
}
