// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build batcherproto

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/spf13/viper"
)

type job struct {
	ID          string  `json:"id"`
	Prompt      string  `json:"prompt"`
	MaxTokens   int     `json:"max_tokens,omitempty"`
	Temperature float32 `json:"temperature,omitempty"`
	Role        string  `json:"role,omitempty"`
}

type worker struct {
	rdb       *redis.Client
	queue     string
	group     string
	consumer  string
	svc       llmservice.Service
	cache     map[string]string
	threads   int
	batchSize int
	pending   bool
	block     time.Duration
	backoff   *workerutil.ExponentialBackoff
}

func newWorker(rdb *redis.Client, queue, group, consumer string, svc llmservice.Service, threads int, block, maxBackoff time.Duration, bs int) *worker {
	if bs < 1 {
		bs = 1
	}
	if block <= 0 {
		block = time.Second
	}
	if maxBackoff <= 0 || (block > 0 && maxBackoff > block) {
		maxBackoff = block
	}
	if maxBackoff < 200*time.Millisecond {
		maxBackoff = 200 * time.Millisecond
	}
	return &worker{rdb: rdb, queue: queue, group: group, consumer: consumer, svc: svc,
		cache: make(map[string]string), threads: threads, batchSize: bs, pending: true,
		block: block, backoff: workerutil.NewExponentialBackoff(200*time.Millisecond, maxBackoff)}
}

func (w *worker) enqueue(ctx context.Context, j job) error {
	data, _ := json.Marshal(j)
	return w.rdb.XAdd(ctx, &redis.XAddArgs{Stream: w.queue, Values: map[string]any{"data": string(data)}}).Err()
}

func (w *worker) dequeue(ctx context.Context) (job, error) {
	res, err := w.rdb.BLPop(ctx, 0, w.queue).Result()
	if err != nil {
		return job{}, err
	}
	if len(res) != 2 {
		return job{}, fmt.Errorf("invalid queue result")
	}
	var j job
	if err := json.Unmarshal([]byte(res[1]), &j); err != nil {
		return job{}, err
	}
	return j, nil
}

func (w *worker) dequeueBatch(ctx context.Context) ([]job, []string, error) {
	id := ">"
	if w.pending {
		id = "0"
	}
	res, err := w.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    w.group,
		Consumer: w.consumer,
		Streams:  []string{w.queue, id},
		Count:    int64(w.batchSize),
		Block:    w.block,
	}).Result()
	if err != nil {
		if err == redis.Nil {
			if w.pending {
				w.pending = false
			}
			return nil, nil, err
		}
		return nil, nil, err
	}
	jobs := make([]job, 0, len(res))
	ids := make([]string, 0, len(res))
	for _, strm := range res {
		for _, msg := range strm.Messages {
			ids = append(ids, msg.ID)
			val, ok := msg.Values["data"].(string)
			if !ok {
				continue
			}
			var j job
			if json.Unmarshal([]byte(val), &j) != nil {
				continue
			}
			jobs = append(jobs, j)
		}
	}
	w.pending = false
	return jobs, ids, nil
}

func (w *worker) generateBatch(ctx context.Context, prompts []string) ([]string, error) {
	if bs, ok := w.svc.(interface {
		GenerateBatch([]string, int) ([]string, error)
	}); ok {
		return bs.GenerateBatch(prompts, 0)
	}
	outs := make([]string, len(prompts))
	for i, p := range prompts {
		var parts []string
		err := w.svc.Generate(ctx, p, llmservice.GenerateOptions{Threads: w.threads}, func(tok string) bool {
			parts = append(parts, tok)
			return true
		})
		if err != nil {
			return nil, err
		}
		outs[i] = strings.Join(parts, "")
	}
	return outs, nil
}

func (w *worker) handleBatch(ctx context.Context, jobs []job) {
	var prompts []string
	ids := make([][]string, 0, len(jobs))
	for _, j := range jobs {
		if out, ok := w.cache[j.Prompt]; ok {
			w.rdb.RPush(ctx, "result:"+j.ID, out)
			continue
		}
		// check if prompt already queued
		idx := -1
		for i, p := range prompts {
			if p == j.Prompt {
				idx = i
				break
			}
		}
		if idx == -1 {
			prompts = append(prompts, j.Prompt)
			ids = append(ids, []string{j.ID})
		} else {
			ids[idx] = append(ids[idx], j.ID)
		}
	}
	if len(prompts) == 0 {
		return
	}
	outs, err := w.generateBatch(ctx, prompts)
	if err != nil {
		logging.Logger.Sugar().Errorf("generate: %v", err)
		return
	}
	for i, out := range outs {
		p := prompts[i]
		w.cache[p] = out
		for _, id := range ids[i] {
			w.rdb.RPush(ctx, "result:"+id, out)
		}
	}
}

func (w *worker) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		jobs, ids, err := w.dequeueBatch(ctx)
		if err != nil {
			if err == redis.Nil {
				if w.backoff != nil {
					w.backoff.Reset()
				}
				continue
			}
			logging.Logger.Sugar().Errorf("dequeue: %v", err)
			if w.backoff != nil {
				time.Sleep(w.backoff.Next())
			} else {
				time.Sleep(time.Second)
			}
			continue
		}
		if w.backoff != nil {
			w.backoff.Reset()
		}
		if len(jobs) == 0 {
			continue
		}
		w.handleBatch(ctx, jobs)
		if len(ids) > 0 {
			w.rdb.XAck(ctx, w.queue, w.group, ids...)
		}
	}
}

func submitHandler(wk *worker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var in struct {
			Prompt string `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Prompt == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		id := uuid.NewString()
		j := job{ID: id, Prompt: in.Prompt}
		if err := wk.enqueue(r.Context(), j); err != nil {
			http.Error(w, "enqueue failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"job_id": id})
	}
}

func RunE() error {
	config.Load()
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	threads, _ := workerutil.WorkerThreadCount("WORKER_THREADS")
	workerutil.ApplyThreadHints(threads)

	// Use viper.SetDefault("REDIS_ADDR", "localhost:6379") in config.LoadAll()
	addr := viper.GetString("REDIS_ADDR")
	queue := viper.GetString("PROMPT_QUEUE")
	if queue == "" {
		queue = "prompts"
	}
	group := viper.GetString("CONSUMER_GROUP")
	if group == "" {
		group = "batchers"
	}
	consumer := viper.GetString("CONSUMER_NAME")
	if consumer == "" {
		consumer = strconv.Itoa(os.Getpid())
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:        addr,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return err
	}
	model := viper.GetString("MODEL_PATH")
	svc, err := llmservice.NewFromEnv(model)
	if err != nil {
		return err
	}
	bs := 4
	if v := viper.GetString("BATCH_SIZE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			bs = n
		}
	}
	if err := rdb.XGroupCreateMkStream(context.Background(), queue, group, "0").Err(); err != nil {
		if !strings.Contains(err.Error(), "BUSYGROUP") {
			return err
		}
	}

	block := config.RedisStreamBlock()
	maxBackoff := config.RedisStreamBackoff()
	if block > 0 && (maxBackoff <= 0 || maxBackoff > block) {
		maxBackoff = block
	}
	if maxBackoff < 200*time.Millisecond {
		maxBackoff = 200 * time.Millisecond
	}
	wk := newWorker(rdb, queue, group, consumer, svc, threads, block, maxBackoff, bs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go wk.run(ctx)

	http.HandleFunc("/submit", submitHandler(wk))
	port := viper.GetString("BATCHER_PORT")
	if port == "" {
		port = "8091"
	}
	logging.Logger.Sugar().Infof("worker batcher listening on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		return err
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
