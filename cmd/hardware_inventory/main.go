// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	json "github.com/goccy/go-json"
	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/redis/go-redis/v9"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

type info struct {
	System        string   `json:"system"`
	Hostname      string   `json:"hostname"`
	IPAddress     string   `json:"ip_address"`
	Processor     string   `json:"processor"`
	CPUCount      int      `json:"cpu_count"`
	TotalMemoryGB float64  `json:"total_memory_gb"`
	DiskTotalGB   float64  `json:"disk_total_gb"`
	DiskFreeGB    float64  `json:"disk_free_gb"`
	GPU           []string `json:"gpu"`
}

func redisClientFromEnv() *redis.Client {
	host := viper.GetString("REDIS_HOST")
	if host == "" {
		return nil
	}
	port := viper.GetString("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	db := 0
	if v := viper.GetString("REDIS_DB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			db = n
		}
	}
	return redis.NewClient(&redis.Options{
		Addr:        host + ":" + port,
		DB:          db,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
}

func nvidiaGPUNames() []string {
	out, err := exec.Command("nvidia-smi", "--query-gpu=name", "--format=csv,noheader").CombinedOutput()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

func RunE() error {
	config.Load()
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	hostInfo, err := host.Info()
	if err != nil {
		return err
	}

	cpuInfo, err := cpu.Info()
	if err != nil || len(cpuInfo) == 0 {
		return fmt.Errorf("cpu info not available")
	}
	cpuCount, _ := cpu.Counts(false)
	vm, _ := mem.VirtualMemory()
	du, _ := disk.Usage("/")

	ip := ""
	if addrs, err := net.LookupIP(hostInfo.Hostname); err == nil && len(addrs) > 0 {
		ip = addrs[0].String()
	}

	data := info{
		System:        hostInfo.OS,
		Hostname:      hostInfo.Hostname,
		IPAddress:     ip,
		Processor:     cpuInfo[0].ModelName,
		CPUCount:      cpuCount,
		TotalMemoryGB: float64(vm.Total) / (1024 * 1024 * 1024),
		DiskTotalGB:   float64(du.Total) / (1024 * 1024 * 1024),
		DiskFreeGB:    float64(du.Free) / (1024 * 1024 * 1024),
		GPU:           nvidiaGPUNames(),
	}

	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))

	if rdb := redisClientFromEnv(); rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		key := "hardware:" + data.Hostname
		if err := rdb.Set(ctx, key, b, 0).Err(); err != nil {
			fmt.Fprintln(os.Stderr, "redis set:", err)
		}
		cancel()
		_ = rdb.Close()
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
