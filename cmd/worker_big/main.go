// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Usage: configure WORKER_NAME for a custom node name. Set NODE_IP if
// automatic IP detection fails.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	json "github.com/goccy/go-json"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/flightrecorder"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/backchannel"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

var fatalf = logging.Logger.Sugar().Fatalf
var serviceNew = llmservice.NewFromEnv

var bcClient *backchannel.Client

// newRedisClient abstracts redis.NewClient for testing.
var newRedisClient = redis.NewClient

func workerName() string {
	if n := viper.GetString("WORKER_NAME"); n != "" {
		return n
	}
	return "worker_big"
}

type job struct {
	JobID         string  `json:"job_id"`
	Prompt        string  `json:"prompt"`
	PreferBackend string  `json:"prefer_backend,omitempty"`
	MaxTokens     int     `json:"max_tokens,omitempty"`
	Temperature   float32 `json:"temperature,omitempty"`
	Role          string  `json:"role,omitempty"`
}

type config struct {
	redisAddr     string
	redisDB       int
	modelPath     string
	threads       int
	consumer      string
	ctxTopK       int
	queue         string
	llamaEndpoint string
}

func waitForBackchannel() {
	if bcClient != nil {
		bcClient.Wait()
	}
}

// nolint:unused // optional backchannel integration
func sendBackchannelRequest(jobID, q string, k int) {
	if bcClient != nil {
		bcClient.Request(context.Background(), jobID, q, k)
	}
}

// reference optional helper for optional backchannel usage
var _ = sendBackchannelRequest

func checkModelPath(path string) {
	if path == "" {
		fatalf("BIG_MODEL_PATH is unset; see docs/technical/guides/Environment.md")
	}
}

// registerNode sends node details to the orchestrator. Set NODE_IP to
// override the detected address when auto-detection fails.
func registerNode(ctx context.Context, client pb.NodeRegistryClient, name string) {
	ip := viper.GetString("NODE_IP")
	if ip == "" {
		ip = workerutil.DetectIP()
	}
	tier, models, warm := nodeRegistryMetadata()
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := client.RegisterNode(c, &pb.RegisterNodeRequest{
		Name:      name,
		Ip:        ip,
		Mac:       workerutil.DetectMAC(),
		Tier:      tier,
		Models:    models,
		WarmCache: warm,
	})
	if err != nil {
		logging.Logger.Sugar().Errorf("node registration failed: %v", err)
	}
}

func nodeRegistryMetadata() (string, []string, bool) {
	tier := strings.TrimSpace(viper.GetString("NODE_TIER"))
	if tier == "" {
		tier = "big"
	}
	var models []string
	if raw := viper.GetString("NODE_MODELS"); raw != "" {
		parts := strings.Split(raw, ",")
		models = models[:0]
		seen := make(map[string]struct{}, len(parts))
		for _, p := range parts {
			if m := strings.TrimSpace(p); m != "" {
				key := strings.ToLower(m)
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				models = append(models, m)
			}
		}
	}
	if len(models) == 0 {
		if m := strings.TrimSpace(viper.GetString("BIG_MODEL_REPO")); m != "" {
			models = append(models, m)
		}
	}
	warm := false
	if raw := viper.GetString("NODE_WARM_CACHE"); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			warm = parsed
		}
	}
	return strings.ToLower(tier), models, warm
}

func claimPending(ctx context.Context, rdb *redis.Client, stream, group, consumer string, idle, timeout time.Duration) {
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pendings, err := rdb.XPendingExt(opCtx, &redis.XPendingExtArgs{
		Stream: stream,
		Group:  group,
		Start:  "-",
		End:    "+",
		Count:  10,
		Idle:   idle,
	}).Result()
	if err != nil && err != redis.Nil {
		logging.Logger.Sugar().Warnf("xpending: %v", err)
		return
	}
	if len(pendings) == 0 && idle > 0 {
		// miniredis doesn't update idle times; retry without filter
		pendings, err = rdb.XPendingExt(opCtx, &redis.XPendingExtArgs{
			Stream: stream,
			Group:  group,
			Start:  "-",
			End:    "+",
			Count:  10,
		}).Result()
		if err != nil && err != redis.Nil {
			logging.Logger.Sugar().Warnf("xpending fallback: %v", err)
			return
		}
	}
	if len(pendings) == 0 {
		return
	}
	ids := make([]string, 0, len(pendings))
	for _, p := range pendings {
		ids = append(ids, p.ID)
	}
	if _, err := rdb.XClaim(opCtx, &redis.XClaimArgs{
		Stream:   stream,
		Group:    group,
		Consumer: consumer,
		MinIdle:  idle,
		Messages: ids,
	}).Result(); err != nil {
		logging.Logger.Sugar().Warnf("xclaim: %v", err)
	}
}

func autoClaim(ctx context.Context, rdb *redis.Client, stream, group, consumer string, out chan<- string, timeout, interval time.Duration) {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for {
			opCtx, cancel := context.WithTimeout(ctx, timeout)
			ids, next, err := rdb.XAutoClaimJustID(opCtx, &redis.XAutoClaimArgs{
				Stream:   stream,
				Group:    group,
				Consumer: consumer,
				Start:    "0-0",
				MinIdle:  0,
				Count:    100,
			}).Result()
			cancel()
			if err != nil {
				if err != redis.Nil {
					logging.Logger.Sugar().Warnf("xautoclaim: %v", err)
				}
				break
			}
			for _, id := range ids {
				select {
				case out <- id:
				case <-ctx.Done():
					return
				}
			}
			if len(ids) < 100 || next == "0-0" {
				break
			}
		}
	}
}

func loadConfig() config {
	host := viper.GetString("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := viper.GetString("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	db := 0
	if v := viper.GetString("REDIS_DB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			db = n
		}
	}
	threads, _ := workerutil.WorkerThreadCount("WORKER_THREADS")
	consumer := viper.GetString("CONSUMER_NAME")
	if consumer == "" {
		consumer = strconv.Itoa(os.Getpid())
	}
	topk := 4
	if v := viper.GetString("CTX_TOP_K"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			topk = n
		}
	}
	queue := viper.GetString("JOB_QUEUE_BIG")
	if queue == "" {
		queue = "jobs.big"
	}
	// Use viper.SetDefault("LLAMA_SERVER_ENDPOINT", "http://localhost:8081") in config.LoadAll()
	endpoint := viper.GetString("LLAMA_SERVER_ENDPOINT")
	return config{
		redisAddr:     host + ":" + port,
		redisDB:       db,
		modelPath:     viper.GetString("BIG_MODEL_PATH"),
		threads:       threads,
		consumer:      consumer,
		ctxTopK:       topk,
		queue:         queue,
		llamaEndpoint: endpoint,
	}
}

func requestContext(ctx context.Context, stub pb.RetrieverClient, q string, k int) []string {
	resp, err := stub.Retrieve(ctx, &pb.RetrievalRequest{QueryText: q, TopK: int32(k)})
	if err != nil {
		logging.Logger.Sugar().Errorf("retrieval failed: %v", err)
		return nil
	}
	out := make([]string, 0, len(resp.GetResults()))
	for _, d := range resp.GetResults() {
		out = append(out, d.GetContent())
	}
	return out
}

func handleJob(ctx context.Context, rdb *redis.Client, l llmservice.Service, cfg config, stub pb.RetrieverClient, j job) {
	name := workerName()
	timer := prometheus.NewTimer(metrics.JobDuration.WithLabelValues(name))
	defer timer.ObserveDuration()
	prompt := j.Prompt
	if strings.Contains(prompt, "[CTX]") {
		q := strings.ReplaceAll(prompt, "[CTX]", "")
		docs := requestContext(ctx, stub, q, cfg.ctxTopK)
		if len(docs) > 0 {
			b, _ := json.Marshal(docs)
			rdb.Set(ctx, "ctx:"+j.JobID, string(b), 0)
			prompt = strings.Replace(prompt, "[CTX]", strings.Join(docs, "\n"), 1)
		}
	}
	var pubBuf strings.Builder
	var builder strings.Builder
	builder.Grow(len(prompt) + 512)
	flushInterval := cfgpkg.StreamFlushInterval()
	flushChars := cfgpkg.StreamFlushChars()
	lastFlush := time.Now()
	flush := func() {
		if pubBuf.Len() == 0 {
			return
		}
		payload := pubBuf.String()
		pubBuf.Reset()
		if err := rdb.Publish(ctx, "stream:"+j.JobID, payload).Err(); err != nil {
			logging.Logger.Sugar().Warnf("publish: %v", err)
		}
	}
	opts := llmservice.GenerateOptions{
		Threads:     cfg.threads,
		MaxTokens:   j.MaxTokens,
		Temperature: j.Temperature,
		Role:        j.Role,
	}
	err := l.Generate(ctx, prompt, opts, func(tok string) bool {
		if ctx.Err() != nil {
			return false
		}
		builder.WriteString(tok)
		pubBuf.WriteString(tok)
		needFlush := false
		if strings.ContainsAny(tok, " \n\t.") {
			needFlush = true
		}
		if !needFlush && pubBuf.Len() >= flushChars {
			needFlush = true
		}
		if !needFlush && time.Since(lastFlush) >= flushInterval {
			needFlush = true
		}
		if needFlush {
			flush()
			lastFlush = time.Now()
		}
		return true
	})
	if err != nil {
		logging.Logger.Sugar().Errorf("predict error: %v", err)
		return
	}
	flush()
	answer := builder.String()
	res, _ := json.Marshal(map[string]string{"output": answer})
	rdb.RPush(ctx, "result:"+j.JobID, string(res))
	metrics.JobsProcessed.WithLabelValues(name).Inc()
}

func run(ctx context.Context, creds credentials.TransportCredentials, ready chan<- struct{}) error {
	name := workerName()
	flightrecorder.Start()
	if a, err := metrics.Start(":"+cfgpkg.PrometheusPort(), nil); err == nil {
		if a != "" {
			logging.Logger.Sugar().Infof("prometheus exporter on %s", a)
		}
	} else {
		logging.Logger.Sugar().Errorf("metrics listen: %v", err)
	}
	defer func() { _ = metrics.Stop(context.Background()) }()
	metrics.JobDuration.WithLabelValues(name)
	metrics.JobsProcessed.WithLabelValues(name)

	cfg := loadConfig()
	checkModelPath(cfg.modelPath)

	streamBlock := cfgpkg.RedisStreamBlock()
	if streamBlock <= 0 {
		streamBlock = time.Second
	}
	readTimeout := streamBlock + cfgpkg.RedisPubSubTimeout()
	if readTimeout < streamBlock {
		readTimeout = streamBlock + time.Second
	}
	claimInterval := streamBlock / 2
	if claimInterval < 500*time.Millisecond {
		claimInterval = 500 * time.Millisecond
	}
	maxBackoff := cfgpkg.RedisStreamBackoff()
	if streamBlock > 0 && (maxBackoff <= 0 || maxBackoff > streamBlock) {
		maxBackoff = streamBlock
	}
	if maxBackoff < 200*time.Millisecond {
		maxBackoff = 200 * time.Millisecond
	}
	readBackoff := workerutil.NewExponentialBackoff(200*time.Millisecond, maxBackoff)
	workerutil.ApplyThreadHints(cfg.threads)

	if ctx.Err() != nil {
		return ctx.Err()
	}

	rdb := newRedisClient(&redis.Options{
		Addr:        cfg.redisAddr,
		DB:          cfg.redisDB,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    cfgpkg.RedisPoolSize(),
		PoolTimeout: cfgpkg.RedisPoolTimeout(),
	})
	defer rdb.Close()
	cancelPool := metrics.ExportRedisPoolStats(name, rdb)
	defer cancelPool()

	orchHost := viper.GetString("ORCHESTRATOR_HOST")
	if orchHost == "" {
		orchHost = "localhost"
	}
	orchPort := viper.GetString("ORCHESTRATOR_GRPC_PORT")
	if orchPort == "" {
		orchPort = "9000"
	}
	var dialCreds credentials.TransportCredentials
	if creds != nil {
		dialCreds = creds
	} else {
		dialCreds = insecure.NewCredentials()
	}
	opts := grpcutil.DefaultDialOptions(dialCreds)
	if logging.GRPCEnabled() {
		opts = append(opts,
			grpc.WithUnaryInterceptor(logging.UnaryClientInterceptor),
			grpc.WithStreamInterceptor(logging.StreamClientInterceptor),
		)
	}
	var err error
	var conn *grpc.ClientConn
	conn, err = grpc.Dial(orchHost+":"+orchPort, opts...)
	if err != nil {
		return fmt.Errorf("grpc dial: %w", err)
	}
	defer conn.Close()
	nrClient := pb.NewNodeRegistryClient(conn)
	retrClient := pb.NewRetrieverClient(conn)
	bcEnabled := strings.ToLower(viper.GetString("ENABLE_BACKCHANNEL")) == "true"
	if bcEnabled {
		stub := pb.NewBackchannelServiceClient(conn)
		c, err := backchannel.StartClient(ctx, stub, rdb, logging.Logger)
		if err != nil {
			logging.Logger.Sugar().Errorf("backchannel init: %v", err)
		} else {
			bcClient = c
		}
	}
	registerNode(ctx, nrClient, name)
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	nrClient.UpdateHardwareInfo(c, &pb.UpdateHardwareInfoRequest{
		Name: name,
		Info: workerutil.CollectHardwareInfo(),
	})
	cancel()
	hb := workerutil.EnvDuration("HEARTBEAT_INTERVAL_SEC", 30*time.Second)
	hw := workerutil.EnvDuration("HW_UPDATE_INTERVAL_SEC", 5*time.Minute)
	workerutil.StartHardwareUpdate(ctx, nrClient, name, hw)
	workerutil.StartHeartbeat(ctx, nrClient, name, hb)

	group := "wrk-" + strings.TrimPrefix(name, "worker_")
	if err := rdb.XGroupCreateMkStream(ctx, cfg.queue, group, "0").Err(); err != nil {
		if !strings.Contains(err.Error(), "BUSYGROUP") {
			logging.Logger.Sugar().Fatal(err)
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}
	useCache := viper.GetString("ENABLE_KV_CACHE") == "1"
	var l llmservice.Service

	if strings.ToLower(viper.GetString("FLUXIBRI_BACKEND")) == "llama-server" {
		l = llmservice.NewLlamaServer(cfg.llamaEndpoint)
	} else {
		l, err = serviceNew(cfg.modelPath)
		if err != nil {
			return err
		}
	}
	svcMu := sync.Mutex{}
	svcPool := make(map[string]llmservice.Service)
	defer func() {
		svcMu.Lock()
		for key, svc := range svcPool {
			if svc != nil {
				_ = svc.Close()
			}
			delete(svcPool, key)
		}
		svcMu.Unlock()
	}()
	getService := func(pref string) (llmservice.Service, error) {
		norm := strings.ToLower(strings.TrimSpace(pref))
		if useCache && (norm == "" || norm == "llama" || norm == "llama.cpp") {
			return l, nil
		}
		key := norm
		if key == "" || key == "llama.cpp" {
			key = "llama"
		}
		svcMu.Lock()
		existing, ok := svcPool[key]
		svcMu.Unlock()
		if ok && existing != nil {
			return existing, nil
		}
		var created llmservice.Service
		var createErr error
		switch key {
		case "bitnet":
			created, createErr = llmservice.NewBitNetService(cfg.modelPath)
			if createErr != nil {
				logging.Logger.Sugar().Infof("bitnet backend unavailable, falling back to default: %v", createErr)
				created, createErr = serviceNew(cfg.modelPath)
			}
		case "llama":
			created, createErr = serviceNew(cfg.modelPath)
		default:
			created, createErr = serviceNew(cfg.modelPath)
		}
		if createErr != nil {
			return nil, createErr
		}
		svcMu.Lock()
		svcPool[key] = created
		svcMu.Unlock()
		return created, nil
	}
	idCh := make(chan string, 100)
	go autoClaim(ctx, rdb, cfg.queue, group, cfg.consumer, idCh, readTimeout, claimInterval)
	if ready != nil {
		select {
		case ready <- struct{}{}:
		default:
		}
	}

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			waitForBackchannel()
			return nil
		case <-ticker.C:
			claimPending(ctx, rdb, cfg.queue, group, cfg.consumer, time.Minute, readTimeout)
		case id := <-idCh:
			opCtx, cancelMsg := context.WithTimeout(ctx, readTimeout)
			msgs, err := rdb.XRange(opCtx, cfg.queue, id, id).Result()
			cancelMsg()
			if err != nil || len(msgs) == 0 {
				continue
			}
			msg := msgs[0]
			val, ok := msg.Values["data"].(string)
			if !ok {
				rdb.XAck(ctx, cfg.queue, group, id)
				continue
			}
			var j job
			if json.Unmarshal([]byte(val), &j) != nil || j.JobID == "" {
				rdb.XAck(ctx, cfg.queue, group, id)
				continue
			}
			pref := strings.ToLower(strings.TrimSpace(j.PreferBackend))
			svc, svcErr := getService(pref)
			if svcErr != nil {
				logging.Logger.Sugar().Errorf("model load: %v", svcErr)
				rdb.XAck(ctx, cfg.queue, group, id)
				continue
			}
			handleJob(ctx, rdb, svc, cfg, retrClient, j)
			rdb.XAck(ctx, cfg.queue, group, id)
			readBackoff.Reset()
			continue
		default:
		}
		ctxRead, cancel := context.WithTimeout(ctx, readTimeout)
		res, err := rdb.XReadGroup(ctxRead, &redis.XReadGroupArgs{
			Group:    group,
			Consumer: cfg.consumer,
			Streams:  []string{cfg.queue, ">"},
			Count:    1,
			Block:    streamBlock,
		}).Result()
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				readBackoff.Reset()
				continue
			}
			if err == redis.Nil {
				readBackoff.Reset()
				continue
			}
			logging.Logger.Sugar().Errorf("read error: %v", err)
			time.Sleep(readBackoff.Next())
			continue
		}
		readBackoff.Reset()
		for _, strm := range res {
			for _, msg := range strm.Messages {
				val, ok := msg.Values["data"].(string)
				if !ok {
					rdb.XAck(ctx, cfg.queue, group, msg.ID)
					continue
				}
				var j job
				if err := json.Unmarshal([]byte(val), &j); err != nil {
					rdb.XAck(ctx, cfg.queue, group, msg.ID)
					continue
				}
				if j.JobID == "" {
					rdb.XAck(ctx, cfg.queue, group, msg.ID)
					continue
				}
				pref := strings.ToLower(strings.TrimSpace(j.PreferBackend))
				svc, svcErr := getService(pref)
				if svcErr != nil {
					logging.Logger.Sugar().Errorf("model load: %v", svcErr)
					rdb.XAck(ctx, cfg.queue, group, msg.ID)
					continue
				}
				handleJob(ctx, rdb, svc, cfg, retrClient, j)
				rdb.XAck(ctx, cfg.queue, group, msg.ID)
			}
		}
	}
}

func RunE() error {
	if err := cfgpkg.LoadAll(); err != nil {
		return fmt.Errorf("load env: %w", err)
	}
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	tlsCert := flag.String("tls-cert", "", "client certificate for the orchestrator")
	tlsKey := flag.String("tls-key", "", "client key for the orchestrator")
	caCert := flag.String("ca-cert", "", "CA certificate to verify the orchestrator")
	insecure := flag.Bool("insecure", false, "skip TLS certificate verification")
	flag.Parse()
	workerutil.ApplyTLSFlags(tlsCert, tlsKey, caCert)

	if *tlsCert == "" {
		*tlsCert = cfgpkg.GRPCCertFile()
	}
	if *tlsKey == "" {
		*tlsKey = cfgpkg.GRPCKeyFile()
	}
	if *caCert == "" {
		*caCert = cfgpkg.GRPCCAFile()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var creds credentials.TransportCredentials
	if *tlsCert != "" || *caCert != "" {
		tlsConf := &tls.Config{InsecureSkipVerify: *insecure}
		if *caCert != "" {
			caPEM, err := os.ReadFile(*caCert)
			if err != nil {
				return err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("parse ca cert")
			}
			tlsConf.RootCAs = pool
		}
		if *tlsCert != "" && *tlsKey != "" {
			cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
			if err != nil {
				return err
			}
			tlsConf.Certificates = []tls.Certificate{cert}
		}
		creds = credentials.NewTLS(tlsConf)
	} else if *insecure {
		// Leave creds nil to use insecure.NewCredentials() in simpleworker
		creds = nil
	} else {
		return fmt.Errorf("no TLS credentials; pass --insecure to disable verification")
	}

	if err := run(ctx, creds, nil); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
