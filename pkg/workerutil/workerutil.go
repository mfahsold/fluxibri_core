package workerutil

import (
	"context"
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

var (
	netDial        = net.Dial
	netInterfaces  = net.Interfaces
	interfaceAddrs = func(iface net.Interface) ([]net.Addr, error) { return iface.Addrs() }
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

// DetectIP returns the preferred outbound IP address.
func DetectIP() string {
	if v := os.Getenv("NODE_IP"); v != "" {
		return v
	}
	conn, err := netDial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			return addr.IP.String()
		}
	}
	ifaces, err := netInterfaces()
	if err != nil {
		return "127.0.0.1"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := interfaceAddrs(iface)
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			switch v := addr.(type) {
			case *net.IPNet:
				if ip := v.IP.To4(); ip != nil {
					return ip.String()
				}
			case *net.IPAddr:
				if ip := v.IP.To4(); ip != nil {
					return ip.String()
				}
			}
		}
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

// GPUNames returns a slice with GPU names detected via nvidia-smi.
func GPUNames() []string {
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
				client.UpdateHardwareInfo(ctx, &pb.UpdateHardwareInfoRequest{
					Name: name,
					Info: CollectHardwareInfo(),
				})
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
				_, err := client.Heartbeat(ctx, &pb.NodeHeartbeatRequest{Name: name})
				if err != nil {
					// caller logs errors
				}
			case <-ctx.Done():
				return
			}
		}
	}()
}
