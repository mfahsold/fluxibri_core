package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	llama "github.com/go-skynet/go-llama.cpp"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/mfahsold/llm_local/pkg/backchannel"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

var fatalf = log.Fatalf
var llamaNew = llama.New

var bcClient *backchannel.Client

type job struct {
	JobID  string `json:"job_id"`
	Prompt string `json:"prompt"`
}

type config struct {
	redisAddr string
	modelPath string
	threads   int
	consumer  string
	ctxTopK   int
}

func waitForBackchannel() {
	if bcClient != nil {
		bcClient.Wait()
	}
}

func sendBackchannelRequest(jobID, q string, k int) {
	if bcClient != nil {
		bcClient.Request(context.Background(), jobID, q, k)
	}
}

func checkModelPath(path string) {
	if path == "" {
		fatalf("BIG_MODEL_PATH is unset; see docs/guides/Environment.md")
	}
}

func detectIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "127.0.0.1"
	}
	defer conn.Close()
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return addr.IP.String()
	}
	return "127.0.0.1"
}

func detectMAC() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "00:00:00:00:00:00"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || len(iface.HardwareAddr) == 0 {
			continue
		}
		return strings.ToUpper(iface.HardwareAddr.String())
	}
	return "00:00:00:00:00:00"
}

func gpuNames() []string {
	out, err := exec.Command("nvidia-smi", "--query-gpu=name", "--format=csv,noheader").CombinedOutput()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

func collectHardwareInfo() *pb.HardwareInfo {
	cpuCount, _ := cpu.Counts(false)
	vm, _ := mem.VirtualMemory()
	return &pb.HardwareInfo{
		Cores:    int32(cpuCount),
		MemoryGb: int32(vm.Total / (1024 * 1024 * 1024)),
		HasGpu:   len(gpuNames()) > 0,
	}
}

func startHardwareUpdate(ctx context.Context, client pb.NodeRegistryClient, name string, d time.Duration) {
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				client.UpdateHardwareInfo(ctx, &pb.UpdateHardwareInfoRequest{
					Name: name,
					Info: collectHardwareInfo(),
				})
			case <-ctx.Done():
				return
			}
		}
	}()
}

func registerNode(ctx context.Context, client pb.NodeRegistryClient, name string) {
	_, err := client.RegisterNode(ctx, &pb.RegisterNodeRequest{
		Name: name,
		Ip:   detectIP(),
		Mac:  detectMAC(),
	})
	if err != nil {
		log.Printf("node registration failed: %v", err)
	}
}

func startHeartbeat(ctx context.Context, client pb.NodeRegistryClient, name string) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_, err := client.Heartbeat(ctx, &pb.NodeHeartbeatRequest{Name: name})
				if err != nil {
					log.Printf("heartbeat failed: %v", err)
				}
			case <-ctx.Done():
				return
			}
		}
	}()
}

func loadConfig() config {
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	threads := 0
	if v := os.Getenv("WORKER_THREADS"); v != "" {
		if t, err := strconv.Atoi(v); err == nil {
			threads = t
		}
	}
	consumer := os.Getenv("CONSUMER_NAME")
	if consumer == "" {
		consumer = strconv.Itoa(os.Getpid())
	}
	topk := 4
	if v := os.Getenv("CTX_TOP_K"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			topk = n
		}
	}
	return config{
		redisAddr: host + ":" + port,
		modelPath: os.Getenv("BIG_MODEL_PATH"),
		threads:   threads,
		consumer:  consumer,
		ctxTopK:   topk,
	}
}

func requestContext(ctx context.Context, stub pb.RetrieverClient, q string, k int) []string {
	resp, err := stub.Retrieve(ctx, &pb.RetrievalRequest{QueryText: q, TopK: int32(k)})
	if err != nil {
		log.Printf("retrieval failed: %v", err)
		return nil
	}
	out := make([]string, 0, len(resp.GetResults()))
	for _, d := range resp.GetResults() {
		out = append(out, d.GetContent())
	}
	return out
}

func handleJob(ctx context.Context, rdb *redis.Client, l *llama.LLama, cfg config, stub pb.RetrieverClient, j job) {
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
	var parts []string
	_, err := l.Predict(prompt,
		llama.SetThreads(cfg.threads),
		llama.SetTokenCallback(func(tok string) bool {
			if ctx.Err() != nil {
				return false
			}
			parts = append(parts, tok)
			rdb.Publish(ctx, "stream:"+j.JobID, tok)
			return true
		}))
	if err != nil {
		log.Printf("predict error: %v", err)
		return
	}
	answer := strings.Join(parts, "")
	res, _ := json.Marshal(map[string]string{"output": answer})
	rdb.RPush(ctx, "result:"+j.JobID, string(res))
}

func run(ctx context.Context) error {
	cfg := loadConfig()
	checkModelPath(cfg.modelPath)

	if ctx.Err() != nil {
		return ctx.Err()
	}

	rdb := redis.NewClient(&redis.Options{Addr: cfg.redisAddr})
	defer rdb.Close()

	orchHost := os.Getenv("ORCHESTRATOR_HOST")
	if orchHost == "" {
		orchHost = "localhost"
	}
	orchPort := os.Getenv("ORCHESTRATOR_GRPC_PORT")
	if orchPort == "" {
		orchPort = "9000"
	}
	conn, err := grpc.Dial(orchHost+":"+orchPort, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("grpc dial: %w", err)
	}
	defer conn.Close()
	nrClient := pb.NewNodeRegistryClient(conn)
	retrClient := pb.NewRetrieverClient(conn)
	bcEnabled := strings.ToLower(os.Getenv("ENABLE_BACKCHANNEL")) == "true"
	if bcEnabled {
		stub := pb.NewBackchannelServiceClient(conn)
		c, err := backchannel.StartClient(ctx, stub, rdb)
		if err != nil {
			log.Printf("backchannel init: %v", err)
		} else {
			bcClient = c
		}
	}
	registerNode(ctx, nrClient, "worker_big")
	nrClient.UpdateHardwareInfo(ctx, &pb.UpdateHardwareInfoRequest{
		Name: "worker_big",
		Info: collectHardwareInfo(),
	})
	startHardwareUpdate(ctx, nrClient, "worker_big", 5*time.Minute)
	startHeartbeat(ctx, nrClient, "worker_big")

	if err := rdb.XGroupCreateMkStream(ctx, "jobs.big", "wrk-big", "0").Err(); err != nil {
		if !strings.Contains(err.Error(), "BUSYGROUP") {
			log.Fatal(err)
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	l, err := llamaNew(cfg.modelPath)
	if err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			waitForBackchannel()
			return nil
		default:
		}
		res, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    "wrk-big",
			Consumer: cfg.consumer,
			Streams:  []string{"jobs.big", ">"},
			Count:    1,
			Block:    time.Second,
		}).Result()
		if err != nil {
			if err == redis.Nil {
				continue
			}
			log.Printf("read error: %v", err)
			time.Sleep(time.Second)
			continue
		}
		for _, strm := range res {
			for _, msg := range strm.Messages {
				val, ok := msg.Values["data"].(string)
				if !ok {
					rdb.XAck(ctx, "jobs.big", "wrk-big", msg.ID)
					continue
				}
				var j job
				if err := json.Unmarshal([]byte(val), &j); err != nil {
					rdb.XAck(ctx, "jobs.big", "wrk-big", msg.ID)
					continue
				}
				if j.JobID == "" {
					rdb.XAck(ctx, "jobs.big", "wrk-big", msg.ID)
					continue
				}
				handleJob(ctx, rdb, l, cfg, retrClient, j)
				rdb.XAck(ctx, "jobs.big", "wrk-big", msg.ID)
			}
		}
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
