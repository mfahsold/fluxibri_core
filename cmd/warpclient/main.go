package main

import (
    "context"
    "flag"
    "fmt"
    "os"
    "time"

    pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

func main() {
    var (
        addr = flag.String("addr", "127.0.0.1:9001", "retriever gRPC address")
        q    = flag.String("q", "warp core prototype", "query text")
        k    = flag.Int("k", 5, "top K")
        to   = flag.Duration("timeout", 5*time.Second, "request timeout")
    )
    flag.Parse()

    ctx, cancel := context.WithTimeout(context.Background(), *to)
    defer cancel()

    conn, err := grpc.DialContext(ctx, *addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        fmt.Fprintln(os.Stderr, "dial:", err)
        os.Exit(1)
    }
    defer conn.Close()

    cli := pb.NewRetrieverClient(conn)
    resp, err := cli.Retrieve(ctx, &pb.RetrievalRequest{QueryText: *q, TopK: int32(*k)})
    if err != nil {
        fmt.Fprintln(os.Stderr, "retrieve:", err)
        os.Exit(1)
    }
    for i, d := range resp.GetResults() {
        fmt.Printf("%d. id=%s\n", i+1, d.GetDocId())
    }
}

