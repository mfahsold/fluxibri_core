// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerutil

import (
	"context"
	"github.com/mfahsold/llm_local/pkg/logging"
	"go.uber.org/zap"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

const (
	defaultHeartbeat = 30 * time.Second
	defaultHWUpdate  = 5 * time.Minute
)

// EnvDuration returns a duration based on the given environment variable.
// The value is interpreted as seconds and falls back to def on error or when
// unset.
func EnvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			return time.Duration(sec) * time.Second
		}
	}
	return def
}

// ApplyTLSFlags populates TLS related flag values from the environment when they
// are unset. It checks TLS_CERT, TLS_KEY and CA_CERT and only overwrites the
// provided pointers when the corresponding flag value is empty.
func ApplyTLSFlags(cert, key, ca *string) {
	if cert != nil && *cert == "" {
		if v := os.Getenv("TLS_CERT"); v != "" {
			*cert = v
		}
	}
	if key != nil && *key == "" {
		if v := os.Getenv("TLS_KEY"); v != "" {
			*key = v
		}
	}
	if ca != nil && *ca == "" {
		if v := os.Getenv("CA_CERT"); v != "" {
			*ca = v
		}
	}
}

// DetectIP returns the preferred outbound IP address.
// Set IP_DETECT_HOST to a reachable "host:port" pair for custom detection.
// Use "0" to disable the probe and always return 127.0.0.1.
func DetectIP() string {
	host := os.Getenv("IP_DETECT_HOST")
	if host == "0" {
		return "127.0.0.1"
	}
	if host == "" {
		host = "8.8.8.8:80"
	}
	conn, err := net.Dial("udp", host)
	if err != nil {
		return "127.0.0.1"
	}
	defer conn.Close()
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return addr.IP.String()
	}
	return "127.0.0.1"
}

// DetectMAC returns the first non-loopback MAC address in upper case.
func DetectMAC() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "00:00:00:00:00:00"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || len(iface.HardwareAddr) == 0 {
			continue
		}
		return strings.ToUpper(iface.HardwareAddr.String())
	}
	return "00:00:00:00:00:00"
}

// GPUNames returns a slice of GPU names detected on the system.
// It first checks `nvidia-smi`, then `rocm-smi --showproductname` and
// finally falls back to parsing `lspci` output for common GPU strings.
func GPUNames() []string {
	// NVIDIA GPUs
	if out, err := exec.Command("nvidia-smi", "--query-gpu=name", "--format=csv,noheader").CombinedOutput(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) > 0 && !(len(lines) == 1 && lines[0] == "") {
			return lines
		}
	}

	// AMD GPUs
	if out, err := exec.Command("rocm-smi", "--showproductname").CombinedOutput(); err == nil {
		var names []string
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if i := strings.Index(line, ":"); i != -1 {
				name := strings.TrimSpace(line[i+1:])
				if name != "" && !strings.HasPrefix(name, "Failed") {
					names = append(names, name)
				}
			}
		}
		if len(names) > 0 {
			return names
		}
	}

	// Generic PCI lookup
	out, err := exec.Command("lspci").CombinedOutput()
	if err != nil {
		return nil
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		lower := strings.ToLower(line)
		if strings.Contains(lower, " vga ") || strings.Contains(lower, " 3d ") || strings.Contains(lower, " display ") {
			parts := strings.SplitN(line, ":", 3)
			name := strings.TrimSpace(parts[len(parts)-1])
			if idx := strings.Index(name, "("); idx != -1 {
				name = strings.TrimSpace(name[:idx])
			}
			if name != "" {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	return names
}

// CollectHardwareInfo gathers CPU count, memory and GPU presence.
func CollectHardwareInfo() *pb.HardwareInfo {
	cpuCount, _ := cpu.Counts(false)
	vm, _ := mem.VirtualMemory()
	return &pb.HardwareInfo{
		Cores:    int32(cpuCount),
		MemoryGb: int32(vm.Total / (1024 * 1024 * 1024)),
		HasGpu:   len(GPUNames()) > 0,
	}
}

// StartHardwareUpdate periodically sends hardware info updates.
func StartHardwareUpdate(ctx context.Context, client pb.NodeRegistryClient, name string, d time.Duration) {
	if d <= 0 {
		d = EnvDuration("HW_UPDATE_INTERVAL_SEC", defaultHWUpdate)
	}
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				c, cancel := context.WithTimeout(ctx, 10*time.Second)
				client.UpdateHardwareInfo(c, &pb.UpdateHardwareInfoRequest{
					Name: name,
					Info: CollectHardwareInfo(),
				})
				cancel()
			case <-ctx.Done():
				return
			}
		}
	}()
}

// StartHeartbeat starts the heartbeat goroutine for the node.
func StartHeartbeat(ctx context.Context, client pb.NodeRegistryClient, name string, d time.Duration) {
	if d <= 0 {
		d = EnvDuration("HEARTBEAT_INTERVAL_SEC", defaultHeartbeat)
	}
	go func() {
		ticker := time.NewTicker(d)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				c, cancel := context.WithTimeout(ctx, 10*time.Second)
				_, err := client.Heartbeat(c, &pb.NodeHeartbeatRequest{Name: name})
				cancel()
				if err != nil {
					logging.Logger.Error("heartbeat", zap.Error(err))
				}
			case <-ctx.Done():
				return
			}
		}
	}()
}
