package main

import (
	"context"
	"errors"
	json "github.com/goccy/go-json"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/google/uuid"
	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	"github.com/mfahsold/llm_local/pkg/apifetcher"
	"github.com/mfahsold/llm_local/pkg/backchannel"
	"github.com/mfahsold/llm_local/pkg/noderegistry"
	"github.com/mfahsold/llm_local/pkg/scheduler"
	"github.com/mfahsold/llm_local/pkg/wol"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

type server struct {
	pb.UnimplementedLLMServiceServer
	rdb        *redis.Client
	retriever  pb.RetrieverClient
	retrConn   *grpc.ClientConn
	wolPort    int
	registry   *noderegistry.NodeRegistry
	jobTimeout time.Duration
	queueMicro string
	queueSmall string
	queueBig   string
	mode       atomic.Value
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

// unaryLoggingInterceptor records the duration of each request and prints the
// method name alongside any error. A tiny nod to our hummingbird keeps the log
// playful but precise.
func unaryLoggingInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()
	resp, err := handler(ctx, req)
	log.Printf("%s finished in %s (err=%v)", info.FullMethod, time.Since(start), err)
	return resp, err
}

// streamLoggingInterceptor does the same for streaming RPCs.
func streamLoggingInterceptor(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	start := time.Now()
	err := handler(srv, ss)
	log.Printf("%s stream finished in %s (err=%v)", info.FullMethod, time.Since(start), err)
	return err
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

func (s *server) hardwareInfo() map[string]scheduler.HardwareInfo {
	nodes := s.registry.List()
	out := make(map[string]scheduler.HardwareInfo)
	for _, n := range nodes {
		data, ok := s.registry.GetHardwareInfo(n.Name)
		if !ok {
			continue
		}
		var hw struct {
			CPUCount      int      `json:"cpu_count"`
			TotalMemoryGB float64  `json:"total_memory_gb"`
			GPU           []string `json:"gpu"`
		}
		if err := json.Unmarshal(data, &hw); err != nil {
			continue
		}
		out[n.Name] = scheduler.HardwareInfo{
			Cores:    hw.CPUCount,
			MemoryGB: int(hw.TotalMemoryGB),
			HasGPU:   len(hw.GPU) > 0,
		}
	}
	return out
}

func sanitizeText(s string) string {
	s = strings.ReplaceAll(s, "{", "")
	s = strings.ReplaceAll(s, "}", "")
	return s
}

func (s *server) assemblePrompt(ctx context.Context, prompt string) string {
	topK := ctxTopK()
	resp, err := s.retriever.Retrieve(ctx, &pb.RetrievalRequest{QueryText: prompt, TopK: int32(topK)})
	var snippets []string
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
	req := scheduler.JobRequirements{}
	if s.currentMode() == "performance" {
		req.RequiresGPU = true
	}
	node, err := scheduler.SelectNode(s.registry, s.hardwareInfo(), req)
	if err != nil {
		log.Printf("scheduler error: %v", err)
		if s.currentMode() == "performance" {
			return "worker_big"
		}
		return "worker_small"
	}
	log.Printf("job scheduled on %s", node)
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
	var err error
	rdb := redis.NewClient(&redis.Options{Addr: host + ":" + port})
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if err = rdb.Ping(c).Err(); err != nil {
		cancel()
		rdb.Close()
		return nil, err
	}
	cancel()

	var conn *grpc.ClientConn
	defer func() {
		if conn == nil {
			rdb.Close()
		}
	}()

	retrAddr := os.Getenv("RETRIEVER_ADDR")
	if retrAddr == "" {
		retrAddr = "localhost:9100"
	}
	dialCtx, cancelDial := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelDial()
	conn, err = grpc.DialContext(dialCtx, retrAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
	if err != nil {
		rdb.Close()
		return nil, err
	}
	stub := pb.NewRetrieverClient(conn)

	wolPort := 9
	if v := os.Getenv("BIG_MODEL_WOL_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			wolPort = p
		}
	}

	timeout := 60 * time.Second
	if v := os.Getenv("JOB_TIMEOUT_SEC"); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			timeout = time.Duration(sec) * time.Second
		}
	}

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
	s := &server{
		rdb:        rdb,
		retriever:  stub,
		retrConn:   conn,
		wolPort:    wolPort,
		registry:   reg,
		jobTimeout: timeout,
		queueMicro: qMicro,
		queueSmall: qSmall,
		queueBig:   qBig,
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
	combined := s.assemblePrompt(ctx, req.GetPrompt())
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
	combined := s.assemblePrompt(ctx, req.GetPrompt())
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	promPort := os.Getenv("PROM_PORT")
	if promPort == "" {
		promPort = "8000"
	}
	go func() {
		http.Handle("/metrics", promhttp.Handler())
		log.Printf("prometheus exporter on :%s", promPort)
		if err := http.ListenAndServe(":"+promPort, nil); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("metrics server: %v", err)
		}
	}()

	port := os.Getenv("ORCHESTRATOR_GRPC_PORT")
	if port == "" {
		port = "9000"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	s := grpc.NewServer(
		grpc.ChainUnaryInterceptor(unaryLoggingInterceptor, grpcprometheus.UnaryServerInterceptor),
		grpc.ChainStreamInterceptor(streamLoggingInterceptor, grpcprometheus.StreamServerInterceptor),
	)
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
