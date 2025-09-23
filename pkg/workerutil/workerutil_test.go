// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerutil

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/logging"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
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
	defer cancel()

	if err := logging.Init("debug"); err != nil {
		t.Fatalf("init logging: %v", err)
	}
	var buf bytes.Buffer
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = "timestamp"
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	core := zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.AddSync(&buf), zap.DebugLevel)
	old := logging.Logger
	logging.Logger = zap.New(core)
	defer func() { logging.Logger = old }()
	defer logging.Logger.Sync()

	StartHeartbeat(ctx, errClient{}, "n1", 10*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	logging.Logger.Sync()

	var entries []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err == nil {
			entries = append(entries, m)
		}
	}
	found := false
	for _, e := range entries {
		if e["msg"] == "heartbeat" && e["error"] == "boom" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected heartbeat log with error, got %q", buf.String())
	}
}
