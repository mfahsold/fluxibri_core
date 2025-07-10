package main

import (
	"fmt"
	"log"
	"os"

	"github.com/valyala/fasthttp"
)

func RunE() error {
	port := os.Getenv("WEBUI_PORT")
	if port == "" {
		port = "8080"
	}

	fs := &fasthttp.FS{
		Root:       "webui/static",
		IndexNames: []string{"index.html"},
	}
	handler := func(ctx *fasthttp.RequestCtx) {
		switch string(ctx.Path()) {
		case "/api/ping":
			ctx.Write([]byte("pong"))
		case "/api/start":
			log.Println("start stack (stub)")
			ctx.Write([]byte("start requested"))
		case "/api/stop":
			log.Println("stop stack (stub)")
			ctx.Write([]byte("stop requested"))
		case "/api/status":
			ctx.Write([]byte("running"))
		default:
			fsHandler := fs.NewRequestHandler()
			fsHandler(ctx)
		}
	}

	log.Printf("web UI listening on :%s", port)
	if err := fasthttp.ListenAndServe(":"+port, handler); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		log.Fatal(err)
	}
}
