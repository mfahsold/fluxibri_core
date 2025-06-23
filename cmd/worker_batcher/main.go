//go:build batcherproto

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/mfahsold/llm_local/pkg/llm_service"
)

type job struct {
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
}

type worker struct {
	rdb   *redis.Client
	queue string
	svc   llmservice.Service
	cache map[string]string
}

func newWorker(rdb *redis.Client, queue string, svc llmservice.Service) *worker {
	return &worker{rdb: rdb, queue: queue, svc: svc, cache: make(map[string]string)}
}

func (w *worker) enqueue(ctx context.Context, j job) error {
	data, _ := json.Marshal(j)
	return w.rdb.RPush(ctx, w.queue, data).Err()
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

func (w *worker) handle(ctx context.Context, j job) {
	if out, ok := w.cache[j.Prompt]; ok {
		w.rdb.RPush(ctx, "result:"+j.ID, out)
		return
	}
	var parts []string
	err := w.svc.Generate(j.Prompt, 0, func(tok string) bool {
		parts = append(parts, tok)
		return true
	})
	if err != nil {
		log.Printf("generate: %v", err)
		return
	}
	out := strings.Join(parts, "")
	w.cache[j.Prompt] = out
	w.rdb.RPush(ctx, "result:"+j.ID, out)
}

func (w *worker) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		j, err := w.dequeue(ctx)
		if err != nil {
			if err == redis.Nil {
				continue
			}
			log.Printf("dequeue: %v", err)
			time.Sleep(time.Second)
			continue
		}
		w.handle(ctx, j)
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

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	queue := os.Getenv("PROMPT_QUEUE")
	if queue == "" {
		queue = "prompts"
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatal(err)
	}
	model := os.Getenv("MODEL_PATH")
	svc, err := llmservice.NewFromEnv(model)
	if err != nil {
		log.Fatal(err)
	}
	wk := newWorker(rdb, queue, svc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go wk.run(ctx)

	http.HandleFunc("/submit", submitHandler(wk))
	port := os.Getenv("BATCHER_PORT")
	if port == "" {
		port = "8091"
	}
	log.Printf("worker batcher listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
