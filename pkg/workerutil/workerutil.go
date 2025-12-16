// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerutil

import (
	"context"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// LatentAdvice contains steering guidance for latent reasoning.
// See docs/2_how-to/guides/Latent_Reasoning_System.md for details.
type LatentAdvice struct {
	LayerStart int       `json:"layer_start"` // First layer to steer (e.g., 16)
	LayerEnd   int       `json:"layer_end"`   // Last layer to steer (e.g., 31)
	Gain       float32   `json:"gain"`        // Steering strength (e.g., 0.15)
	Vec        []float32 `json:"vec"`         // Steering vector (length = hidden_size)
	Vector     []float32 `json:"vector"`      // Alias for Vec for compatibility
	Confidence float32   `json:"confidence"`  // Confidence score (0-1)
	Reason     string    `json:"reason"`      // Why this advice (e.g., "mathematical_content")
}

const (
	defaultHeartbeat = 30 * time.Second
	defaultHWUpdate  = 5 * time.Minute
)

// WorkerThreadCount resolves the thread count from envVar (e.g. WORKER_THREADS)
// and applies ENERGY_MODE caps when the thread count was not explicitly set.
// It returns the resolved thread count alongside a flag indicating whether the
// user provided an explicit value.
func WorkerThreadCount(envVar string) (threads int, explicit bool) {
	threads = runtime.NumCPU()
	if envVar != "" {
		if v := strings.TrimSpace(cfgpkg.GetEnvDirect(envVar)); v != "" {
			if t, err := strconv.Atoi(v); err == nil {
				explicit = true
				threads = t
			}
		}
	}
	if threads <= 0 {
		threads = runtime.NumCPU()
	}
	threads = CapThreadsByEnergyMode(threads, explicit)
	if threads < 1 {
		threads = 1
	}
	return threads, explicit
}

// CapThreadsByEnergyMode enforces eco/balanced ENERGY_MODE caps when the user
// did not request an explicit WORKER_THREADS count.
func CapThreadsByEnergyMode(threads int, explicit bool) int {
	profile := energy.FromEnv()
	return profile.CapThreads(threads, runtime.NumCPU(), explicit)
}

// ApplyThreadHints propagates the resolved thread count to Go and native
// backend hints so CPU bound backends behave predictably.
func ApplyThreadHints(threads int) {
	if threads <= 0 {
		threads = runtime.NumCPU()
	}
	if runtime.GOMAXPROCS(0) != threads {
		runtime.GOMAXPROCS(threads)
	}
	val := strconv.Itoa(threads)
	if cfgpkg.GetEnvDirect("OMP_NUM_THREADS") != val {
		_ = os.Setenv("OMP_NUM_THREADS", val)
	}
	if cfgpkg.GetEnvDirect("GGML_N_THREADS") != val {
		_ = os.Setenv("GGML_N_THREADS", val)
	}
	// Provide sensible OpenMP defaults to improve CPU utilisation and reduce
	// cross‑core migration on NUMA/SMP systems. These are safe no‑ops on
	// platforms without OpenMP runtimes.
	if cfgpkg.GetEnvDirect("OMP_PROC_BIND") == "" {
		_ = os.Setenv("OMP_PROC_BIND", "close")
	}
	if cfgpkg.GetEnvDirect("OMP_PLACES") == "" {
		_ = os.Setenv("OMP_PLACES", "cores")
	}
}

// ExponentialBackoff helps throttle retries without hammering Redis when
// transient errors occur.
type ExponentialBackoff struct {
	base time.Duration
	max  time.Duration
	cur  time.Duration
}

// NewExponentialBackoff creates a retry helper with the given base/max bounds.
// Zero or negative inputs fall back to sensible defaults (200ms base).
func NewExponentialBackoff(base, max time.Duration) *ExponentialBackoff {
	if base <= 0 {
		base = 200 * time.Millisecond
	}
	if max <= 0 || max < base {
		max = base
	}
	return &ExponentialBackoff{base: base, max: max}
}

// Next returns the next backoff duration and advances the internal state.
func (b *ExponentialBackoff) Next() time.Duration {
	if b.cur == 0 {
		b.cur = b.base
		return b.cur
	}
	next := b.cur * 2
	if next > b.max {
		next = b.max
	}
	b.cur = next
	return b.cur
}

// Reset clears the internal state so the next call to Next returns the base
// delay again.
func (b *ExponentialBackoff) Reset() {
	b.cur = 0
}

// EnvDuration returns a duration based on the given environment variable.
// The value is interpreted as seconds and falls back to def on error or when
// unset.
func EnvDuration(key string, def time.Duration) time.Duration {
	if v := cfgpkg.GetEnvDirect(key); v != "" {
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
	resolve := func(k string) string {
		if v := strings.TrimSpace(viper.GetString(k)); v != "" {
			return v
		}
		return strings.TrimSpace(cfgpkg.GetEnvDirect(k))
	}
	if cert != nil && *cert == "" {
		if val := resolve("TLS_CERT"); val != "" {
			*cert = val
		}
	}
	if key != nil && *key == "" {
		if val := resolve("TLS_KEY"); val != "" {
			*key = val
		}
	}
	if ca != nil && *ca == "" {
		if val := resolve("CA_CERT"); val != "" {
			*ca = val
		}
	}
}

// DetectIP returns the preferred outbound IP address.
// Set IP_DETECT_HOST to a reachable "host:port" pair for custom detection.
// Use "0" to disable the probe and always return 127.0.0.1.
func DetectIP() string {
	host := strings.TrimSpace(viper.GetString("IP_DETECT_HOST"))
	if host == "" {
		host = strings.TrimSpace(cfgpkg.GetEnvDirect("IP_DETECT_HOST"))
	}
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
	// Cache across calls while PATH stays the same to avoid repeated shell probes.
	if names := cachedGPUNames(); names != nil {
		return names
	}
	// NVIDIA GPUs
	if out, err := exec.Command("nvidia-smi", "--query-gpu=name", "--format=csv,noheader").CombinedOutput(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) > 0 && !(len(lines) == 1 && lines[0] == "") {
			setCachedGPUNames(lines)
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
			setCachedGPUNames(names)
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
	setCachedGPUNames(names)
	return names
}

var (
	gpuCache     []string
	gpuCachePATH string
)

func cachedGPUNames() []string {
	if cfgpkg.GetEnvDirect("PATH") == gpuCachePATH && gpuCache != nil {
		return gpuCache
	}
	return nil
}

func setCachedGPUNames(names []string) {
	if len(names) == 0 {
		return
	}
	// copy slice to avoid aliasing caller memory
	cp := make([]string, len(names))
	copy(cp, names)
	gpuCache = cp
	gpuCachePATH = cfgpkg.GetEnvDirect("PATH")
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
