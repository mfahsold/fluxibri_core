// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"

	"github.com/mfahsold/fluxibri_core/pkg/envutil"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

func parseWorkers(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var workers []string
	re := regexp.MustCompile(`^(worker_[^:]+):`)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if m := re.FindStringSubmatch(line); m != nil {
			workers = append(workers, strings.TrimSuffix(m[1], ":"))
		}
	}
	return workers, scanner.Err()
}

func readEnergy() int64 {
	data, err := os.ReadFile("/sys/class/powercap/intel-rapl:0/energy_uj")
	if err != nil {
		return -1
	}
	var val int64
	fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &val)
	return val
}

func runBenchmark(addr, prompt string) (float64, float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	keep := keepalive.ClientParameters{Time: 5 * time.Minute, Timeout: 20 * time.Second}
	creds, err := grpcutil.ClientTransportCredentials(addr)
	if err != nil {
		return 0, 0, err
	}
	dialOpts := grpcutil.DefaultDialOptions(creds,
		grpc.WithKeepaliveParams(keep),
		grpc.WithBlock(),
	)
	conn, err := grpc.DialContext(ctx, addr, dialOpts...)
	if err != nil {
		return 0, 0, err
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)
	ctx, cancel = context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	stream, err := client.GenerateStream(ctx, &pb.GenerateRequest{Prompt: prompt})
	if err != nil {
		return 0, 0, err
	}
	start := time.Now()
	var first time.Time
	tokens := 0
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, 0, err
		}
		if resp.GetEos() {
			break
		}
		if first.IsZero() {
			first = time.Now()
		}
		tokens++
	}
	end := time.Now()
	latency := 0.0
	if !first.IsZero() {
		latency = first.Sub(start).Seconds()
	}
	elapsed := end.Sub(start).Seconds()
	tps := 0.0
	if elapsed > 0 {
		tps = float64(tokens) / elapsed
	}
	return tps, latency, nil
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		defer logging.Shutdown()
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	prompt := "Benchmark"
	if len(os.Args) > 1 {
		prompt = os.Args[1]
	}
	orchHost := envutil.Get("ORCHESTRATOR_HOST", "localhost")
	orchPort := envutil.Get("ORCHESTRATOR_GRPC_PORT", "9000")
	addr := fmt.Sprintf("%s:%s", orchHost, orchPort)

	workers, err := parseWorkers(filepath.Join("infra", "nodes.yaml"))
	if err != nil || len(workers) == 0 {
		return fmt.Errorf("no workers found in infra/nodes.yaml")
	}

	fmt.Println("worker,tokens_per_s,first_token_s,energy_mJ")
	for _, w := range workers {
		fmt.Fprintln(os.Stderr, "Running benchmark on", w)
		startEnergy := readEnergy()
		tps, latency, err := runBenchmark(addr, prompt)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Benchmark error:", err)
			continue
		}
		endEnergy := readEnergy()
		energy := "N/A"
		if startEnergy >= 0 && endEnergy >= startEnergy {
			energy = fmt.Sprintf("%d", (endEnergy-startEnergy)/1000)
		}
		fmt.Printf("%s,%.2f,%.2f,%s\n", w, tps, latency, energy)
		time.Sleep(time.Second)
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
