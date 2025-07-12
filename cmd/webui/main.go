package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/valyala/fasthttp"
)

func RunE() error {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	if err := logging.Init(level); err != nil {
		return err
	}
	defer logging.Logger.Sync()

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
			logging.Logger.Sugar().Info("start stack (stub)")
			ctx.Write([]byte("start requested"))
		case "/api/stop":
			logging.Logger.Sugar().Info("stop stack (stub)")
			ctx.Write([]byte("stop requested"))
		case "/api/status":
			ctx.Write([]byte("running"))
		default:
			fsHandler := fs.NewRequestHandler()
			fsHandler(ctx)
		}
	}

	logging.Logger.Sugar().Infof("web UI listening on :%s", port)
	if err := fasthttp.ListenAndServe(":"+port, handler); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
