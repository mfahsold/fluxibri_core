// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerutil

import (
    "context"
    "errors"
    "fmt"
    "runtime"
    "testing"
    "time"

    "github.com/mfahsold/llm_local/pkg/logging"
    pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
    "go.uber.org/zap"
    // zapcore removed; observer provides a Core for zap.New
    "go.uber.org/zap/zaptest/observer"
    "google.golang.org/grpc"
)

type errClient struct{}

func (errClient) RegisterNode(context.Context, *pb.RegisterNodeRequest, ...grpc.CallOption) (*pb.RegisterNodeReply, error) {
	return nil, nil
}
func (errClient) ListNodes(context.Context, *pb.ListNodesRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (errClient) Heartbeat(context.Context, *pb.NodeHeartbeatRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, errors.New("boom")
}
func (errClient) ActiveSince(context.Context, *pb.ActiveSinceRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (errClient) UpdateHardwareInfo(context.Context, *pb.UpdateHardwareInfoRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, nil
}
func (errClient) GetHardwareInfo(context.Context, *pb.GetHardwareInfoRequest, ...grpc.CallOption) (*pb.HardwareInfo, error) {
	return nil, nil
}
func (errClient) ListHardwareInfo(context.Context, *pb.ListHardwareInfoRequest, ...grpc.CallOption) (*pb.ListHardwareInfoReply, error) {
	return nil, nil
}
func (errClient) DeleteNode(context.Context, *pb.DeleteNodeRequest, ...grpc.CallOption) (*pb.DeleteNodeReply, error) {
	return nil, nil
}

func TestStartHeartbeatLogs(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())

    if err := logging.Init("debug"); err != nil {
        t.Fatalf("init logging: %v", err)
    }
    core, recorded := observer.New(zap.DebugLevel)
    logging.Logger = zap.New(core)

    StartHeartbeat(ctx, errClient{}, "n1", 10*time.Millisecond)
    time.Sleep(40 * time.Millisecond)
    logging.Logger.Sync()

    found := false
    for _, entry := range recorded.All() {
        if entry.Message != "heartbeat" {
            continue
        }
        for _, f := range entry.Context {
            if f.Key == "error" {
                // zap.Error stores error in Interface; fall back to String for safety
                if fmt.Sprint(f.Interface) == "boom" || f.String == "boom" {
                    found = true
                    break
                }
            }
        }
        if found {
            break
        }
    }
    if !found {
        t.Fatalf("expected heartbeat log with error")
    }
    // stop the heartbeat goroutine before restoring the logger to avoid races
    cancel()
    time.Sleep(20 * time.Millisecond)
    logging.Logger.Sync()
}

func TestWorkerThreadCountEnergyMode(t *testing.T) {
	defaultCPU := runtime.NumCPU()
	if defaultCPU < 2 {
		t.Skip("requires >=2 CPUs to evaluate eco cap")
	}
	t.Setenv("ENERGY_MODE", "eco")
	t.Setenv("WORKER_THREADS", "")
	threads, explicit := WorkerThreadCount("WORKER_THREADS")
	if explicit {
		t.Fatalf("expected implicit thread count when env is empty")
	}
	if threads > defaultCPU/2 && defaultCPU/2 > 0 {
		t.Fatalf("expected eco cap <= %d, got %d", defaultCPU/2, threads)
	}

	t.Setenv("WORKER_THREADS", "4")
	threads, explicit = WorkerThreadCount("WORKER_THREADS")
	if !explicit {
		t.Fatalf("expected explicit flag when env provided")
	}
	if threads != 4 {
		t.Fatalf("expected threads=4, got %d", threads)
	}

	t.Setenv("WORKER_THREADS", "0")
	threads, explicit = WorkerThreadCount("WORKER_THREADS")
	if !explicit {
		t.Fatalf("WORKER_THREADS=0 should still be explicit")
	}
	if threads != defaultCPU {
		t.Fatalf("expected runtime CPU count %d when WORKER_THREADS=0, got %d", defaultCPU, threads)
	}
}

func TestExponentialBackoff(t *testing.T) {
	b := NewExponentialBackoff(100*time.Millisecond, 400*time.Millisecond)
	delay1 := b.Next()
	if delay1 != 100*time.Millisecond {
		t.Fatalf("expected first delay 100ms, got %v", delay1)
	}
	delay2 := b.Next()
	if delay2 != 200*time.Millisecond {
		t.Fatalf("expected second delay 200ms, got %v", delay2)
	}
	delay3 := b.Next()
	if delay3 != 400*time.Millisecond {
		t.Fatalf("expected capped delay 400ms, got %v", delay3)
	}
	b.Reset()
	if resetDelay := b.Next(); resetDelay != 100*time.Millisecond {
		t.Fatalf("expected reset delay 100ms, got %v", resetDelay)
	}
}
