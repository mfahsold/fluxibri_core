package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	json "github.com/goccy/go-json"

	"github.com/valyala/fasthttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/mfahsold/llm_local/pkg/portutil"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Messages    []chatMessage `json:"messages"`
	Stream      bool          `json:"stream"`
	MaxTokens   int           `json:"max_tokens"`
	Temperature float32       `json:"temperature"`
}

func main() {
	orch := os.Getenv("ORCHESTRATOR_ADDR")
	if orch == "" {
		orch = "localhost:9000"
	}
	conn, err := grpc.Dial(orch, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("dial orchestrator: %v", err)
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)

	embSvc, _ := llmservice.NewFromEnv("")
	metrics.Start()

	h := func(ctx *fasthttp.RequestCtx) {
		switch string(ctx.Path()) {

		// ---------- Chat completions ----------

		case "/v1/chat/completions":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}

			var req chatRequest
			if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
				ctx.Error("bad request", fasthttp.StatusBadRequest)
				return
			}
			if len(req.Messages) == 0 {
				ctx.Error("empty message", fasthttp.StatusBadRequest)
				return
			}

			prompt := req.Messages[len(req.Messages)-1].Content
			gReq := &pb.GenerateRequest{
				Prompt:      prompt,
				MaxTokens:   int32(req.MaxTokens),
				Temperature: req.Temperature,
			}

			// streaming mode
			if req.Stream {
				stream, err := client.GenerateStream(context.Background(), gReq)
				if err != nil {
					ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
					return
				}

				ctx.Response.Header.Set("Content-Type", "text/event-stream")
				ctx.Response.Header.Set("Cache-Control", "no-cache")

				ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
					for {
						res, err := stream.Recv()
						if err != nil {
							fmt.Fprintf(w, "data: [DONE]\n\n")
							_ = w.Flush()
							return
						}
						payload, _ := json.Marshal(map[string]any{
							"choices": []map[string]any{
								{
									"delta": map[string]string{
										"content": res.OutputText,
									},
								},
							},
						})
						fmt.Fprintf(w, "data: %s\n\n", payload)
						_ = w.Flush()

						if res.Eos {
							fmt.Fprintf(w, "data: [DONE]\n\n")
							_ = w.Flush()
							return
						}
					}
				})
				return
			}

			// non-streaming
			res, err := client.Generate(context.Background(), gReq)
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}

			reply := map[string]any{
				"choices": []map[string]any{
					{
						"message":       map[string]string{"role": "assistant", "content": res.OutputText},
						"finish_reason": "stop",
						"index":         0,
					},
				},
			}
			body, _ := json.Marshal(reply)
			ctx.Response.Header.SetContentType("application/json")
			ctx.SetBody(body)

		// ---------- Embeddings ----------

		case "/v1/embeddings":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			var in struct {
				Input string `json:"input"`
			}
			if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
				ctx.Error("bad request", fasthttp.StatusBadRequest)
				return
			}
			if embSvc == nil {
				ctx.Error("embedding service unavailable", fasthttp.StatusInternalServerError)
				return
			}
			vec, err := embSvc.Embed(in.Input)
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}
			reply := map[string]any{"data": []map[string]any{{"embedding": vec}}}
			body, _ := json.Marshal(reply)
			ctx.Response.Header.SetContentType("application/json")
			ctx.SetBody(body)

		default:
			ctx.Error("not found", fasthttp.StatusNotFound)
		}
	}

	// ---------- start server ----------

	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8100"
	}
	if p, err := strconv.Atoi(port); err == nil && !portutil.IsFree(p) {
		log.Fatalf("port %d busy", p)
	}
	log.Printf("OpenAI-compatible API listening on :%s", port)
	if err := fasthttp.ListenAndServe(":"+port, h); err != nil {
		log.Fatal(err)
	}
}
