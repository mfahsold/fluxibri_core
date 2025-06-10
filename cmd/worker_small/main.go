package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	llama "github.com/go-skynet/go-llama.cpp"
	"github.com/redis/go-redis/v9"
)

type job struct {
	JobID  string `json:"job_id"`
	Prompt string `json:"prompt"`
}

type config struct {
	redisAddr string
	modelPath string
	threads   int
	consumer  string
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
	return config{
		redisAddr: host + ":" + port,
		modelPath: os.Getenv("SMALL_MODEL_PATH"),
		threads:   threads,
		consumer:  consumer,
	}
}

func handleJob(ctx context.Context, rdb *redis.Client, l *llama.LLama, cfg config, j job) {
	var parts []string
	_, err := l.Predict(j.Prompt,
		llama.SetThreads(cfg.threads),
		llama.SetTokenCallback(func(tok string) bool {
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

func main() {
	cfg := loadConfig()
	ctx := context.Background()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.redisAddr})
	defer rdb.Close()

	if err := rdb.XGroupCreateMkStream(ctx, "jobs.small", "wrk-small", "0").Err(); err != nil {
		if !strings.Contains(err.Error(), "BUSYGROUP") {
			log.Fatal(err)
		}
	}

	l, err := llama.New(cfg.modelPath)
	if err != nil {
		log.Fatalf("load model: %v", err)
	}

	for {
		res, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    "wrk-small",
			Consumer: cfg.consumer,
			Streams:  []string{"jobs.small", ">"},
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
					rdb.XAck(ctx, "jobs.small", "wrk-small", msg.ID)
					continue
				}
				var j job
				if err := json.Unmarshal([]byte(val), &j); err != nil {
					rdb.XAck(ctx, "jobs.small", "wrk-small", msg.ID)
					continue
				}
				if j.JobID == "" {
					rdb.XAck(ctx, "jobs.small", "wrk-small", msg.ID)
					continue
				}
				handleJob(ctx, rdb, l, cfg, j)
				rdb.XAck(ctx, "jobs.small", "wrk-small", msg.ID)
			}
		}
	}
}
