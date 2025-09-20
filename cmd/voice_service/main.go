package main

import (
    "flag"
    "fmt"
    "net"
    "os"
    "os/signal"
    "syscall"

    "github.com/mfahsold/llm_local/pkg/voicesvc"
)

func main() {
    addrFlag := flag.String("addr", "", "listen address (overrides VOICE_SERVICE_ADDR)")
    flag.Parse()

    addr := *addrFlag
    if addr == "" {
        addr = voicesvc.AddrFromEnv()
    }
    lis, err := net.Listen("tcp", addr)
    if err != nil {
        fmt.Fprintf(os.Stderr, "failed to listen on %s: %v\n", addr, err)
        os.Exit(1)
    }
    srv := voicesvc.NewServer()

    // Graceful shutdown on SIGINT/SIGTERM.
    done := make(chan os.Signal, 1)
    signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)

    go func() {
        if err := srv.Serve(lis); err != nil {
            fmt.Fprintf(os.Stderr, "serve error: %v\n", err)
            os.Exit(1)
        }
    }()

    fmt.Printf("[voice_service] listening on %s\n", lis.Addr())
    <-done
    fmt.Println("[voice_service] shutting down")
}

