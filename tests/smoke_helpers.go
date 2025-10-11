// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type jobPayload struct {
	JobID         string `json:"job_id"`
	Prompt        string `json:"prompt"`
	PreferBackend string `json:"prefer_backend,omitempty"`
}

type queuedJob struct {
	Payload jobPayload
}

func redisAddr() string {
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	return host + ":" + port
}

func fakeIPFor(name string) string {
	sum := 0
	for _, r := range name {
		sum = (sum*31 + int(r)) & 0xffff
	}
	octet := 10 + (sum % 200)
	return fmt.Sprintf("127.0.0.%d", octet)
}

func fakeMACFor(name string) string {
	sum := 0
	for _, r := range name {
		sum = (sum*33 + int(r)) & 0xffffff
	}
	return fmt.Sprintf("02:00:%02x:%02x:%02x:%02x", (sum>>24)&0xff, (sum>>16)&0xff, (sum>>8)&0xff, sum&0xff)
}

func waitForWorkers(addr string, names ...string) error {
	want := make(map[string]struct{}, len(names))
	for _, n := range names {
		if n != "" {
			want[n] = struct{}{}
		}
	}
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	client := pb.NewNodeRegistryClient(conn)
	deadline := time.Now().Add(15 * time.Second)
	for {
		if time.Now().After(deadline) {
			return context.DeadlineExceeded
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		resp, err := client.ActiveSince(ctx, &pb.ActiveSinceRequest{Seconds: 120})
		cancel()
		if err == nil {
			have := make(map[string]struct{}, len(resp.GetNodes()))
			for _, n := range resp.GetNodes() {
				have[n.GetName()] = struct{}{}
			}
			all := true
			for name := range want {
				if _, ok := have[name]; !ok {
					all = false
					break
				}
			}
			if all {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitForQueueGroup(queue, group string, timeout time.Duration) error {
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr()})
	defer rdb.Close()
	deadline := time.Now().Add(timeout)
	for {
		if time.Now().After(deadline) {
			return context.DeadlineExceeded
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		groups, err := rdb.XInfoGroups(ctx, queue).Result()
		cancel()
		if err == nil {
			for _, g := range groups {
				if g.Name == group {
					return nil
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func dequeueNextJob(queue, group string, timeout time.Duration) (*queuedJob, error) {
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr()})
	defer rdb.Close()
	deadline := time.Now().Add(timeout)
	for {
		if time.Now().After(deadline) {
			return nil, context.DeadlineExceeded
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		streams, err := rdb.XRead(ctx, &redis.XReadArgs{Streams: []string{queue, "0"}, Count: 1}).Result()
		cancel()
		if err == nil && len(streams) > 0 && len(streams[0].Messages) > 0 {
			msg := streams[0].Messages[0]
			payloadStr, _ := msg.Values["data"].(string)
			var payload jobPayload
			if payloadStr != "" {
				_ = json.Unmarshal([]byte(payloadStr), &payload)
			}
			if payload.JobID == "" {
				payload.JobID = msg.ID
			}
			if group != "" {
				_ = rdb.XAck(context.Background(), queue, group, msg.ID).Err()
			}
			_ = rdb.XDel(context.Background(), queue, msg.ID).Err()
			return &queuedJob{Payload: payload}, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func pushResult(jobID, output string) error {
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr()})
	defer rdb.Close()
	res := fmt.Sprintf(`{"output":"%s"}`, output)
	return rdb.RPush(context.Background(), "result:"+jobID, res).Err()
}

func publishTokens(jobID string, tokens []string) error {
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr()})
	defer rdb.Close()
	for _, tok := range tokens {
		if err := rdb.Publish(context.Background(), "stream:"+jobID, tok).Err(); err != nil {
			return err
		}
	}
	return nil
}

func completeNextJob(queue, group, output string, timeout time.Duration) error {
	job, err := dequeueNextJob(queue, group, timeout)
	if err != nil {
		return err
	}
	return pushResult(job.Payload.JobID, output)
}

func ensureTestWorker(addr, name, queue string) error {
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	nrClient := pb.NewNodeRegistryClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ip := fakeIPFor(name)
	mac := fakeMACFor(name)
	tier := strings.ToLower(strings.TrimSpace(queue))
	if strings.HasPrefix(tier, "jobs.") {
		tier = strings.TrimPrefix(tier, "jobs.")
	}
	if idx := strings.LastIndex(tier, "."); idx != -1 {
		tier = tier[idx+1:]
	}
	if tier == "" {
		if cut := strings.LastIndex(name, "_"); cut != -1 && cut+1 < len(name) {
			tier = strings.ToLower(name[cut+1:])
		}
	}
	if _, err := nrClient.RegisterNode(ctx, &pb.RegisterNodeRequest{Name: name, Ip: ip, Mac: mac, Tier: tier, Backends: []string{"llama"}}); err != nil {
		return err
	}
	info := &pb.HardwareInfo{Cores: 4, MemoryGb: 8, HasGpu: false}
	if _, err := nrClient.UpdateHardwareInfo(ctx, &pb.UpdateHardwareInfoRequest{Name: name, Info: info}); err != nil {
		return err
	}
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr()})
	defer rdb.Close()
	ttl := cfgpkg.NodeTTL()
	if err := workerregistry.Register(context.Background(), rdb, name, workerregistry.Worker{Addr: ip}, ttl); err != nil {
		return err
	}
	if err := workerregistry.Heartbeat(context.Background(), rdb, name, ttl); err != nil {
		return err
	}
	group := "wrk-" + strings.TrimPrefix(name, "worker_")
	if _, err := rdb.XGroupCreateMkStream(context.Background(), queue, group, "0").Result(); err != nil {
		if !strings.Contains(err.Error(), "BUSYGROUP") {
			return err
		}
	}
	return nil
}
