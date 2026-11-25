// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package platform

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// PlatformInfo contains comprehensive platform and hardware information
type PlatformInfo struct {
	// Operating System
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Architecture string `json:"architecture"`

	// CPU Information
	CPUModel    string `json:"cpu_model"`
	CPUCores    int    `json:"cpu_cores"`
	CPUSockets  int    `json:"cpu_sockets"`
	BaseFreqMHz int    `json:"base_freq_mhz"`
	MaxFreqMHz  int    `json:"max_freq_mhz"`

	// Memory Information
	TotalMemoryGB     int `json:"total_memory_gb"`
	AvailableMemoryGB int `json:"available_memory_gb"`

	// SIMD Support
	SIMDSupport SIMDSupport `json:"simd_support"`

	// GPU Information
	GPUInfo []GPUInfo `json:"gpu_info"`

	// Storage Information
	StorageInfo []StorageInfo `json:"storage_info"`

	// Network Information
	NetworkInfo NetworkInfo `json:"network_info"`

	// Power Management
	PowerInfo PowerInfo `json:"power_info"`

	// Compatibility Assessment
	Compatibility CompatibilityInfo `json:"compatibility"`
}

// SIMDSupport contains SIMD capability information
type SIMDSupport struct {
	AVX512 bool `json:"avx512"`
	AVX2   bool `json:"avx2"`
	AVX    bool `json:"avx"`
	SSE42  bool `json:"sse42"`
	NEON   bool `json:"neon"` // ARM
}

// GPUInfo contains GPU device information
type GPUInfo struct {
	Index       int    `json:"index"`
	Name        string `json:"name"`
	Driver      string `json:"driver"`
	MemoryGB    int    `json:"memory_gb"`
	CUDAVersion string `json:"cuda_version,omitempty"`
	ROCMVersion string `json:"rocm_version,omitempty"`
}

// StorageInfo contains storage device information
type StorageInfo struct {
	Device      string `json:"device"`
	Type        string `json:"type"`
	SizeGB      int    `json:"size_gb"`
	AvailableGB int    `json:"available_gb"`
}

// NetworkInfo contains network capability information
type NetworkInfo struct {
	Interfaces []string `json:"interfaces"`
	RDMA       bool     `json:"rdma"`
	Infiniband bool     `json:"infiniband"`
}

// PowerInfo contains power management information
type PowerInfo struct {
	Battery           bool   `json:"battery"`
	PowerMode         string `json:"power_mode"`
	ACPI              bool   `json:"acpi"`
	ThermalThrottling bool   `json:"thermal_throttling"`
}

// CompatibilityInfo contains compatibility assessment
type CompatibilityInfo struct {
	Score             float64  `json:"score"`
	Issues            []string `json:"issues"`
	Recommendations   []string `json:"recommendations"`
	SupportedBackends []string `json:"supported_backends"`
}

// Detector provides platform detection capabilities
type Detector struct {
	cache     *PlatformInfo
	cacheTime time.Time
	cacheTTL  time.Duration
}

// NewDetector creates a new platform detector
func NewDetector() *Detector {
	return &Detector{
		cacheTTL: 5 * time.Minute, // Cache for 5 minutes
	}
}

// DetectPlatform performs comprehensive platform detection
func (d *Detector) DetectPlatform(ctx context.Context) (*PlatformInfo, error) {
	// Check cache first
	if d.cache != nil && time.Since(d.cacheTime) < d.cacheTTL {
		logging.Logger.Sugar().Debug("Using cached platform information")
		return d.cache, nil
	}

	logging.Logger.Sugar().Info("Performing comprehensive platform detection")

	info := &PlatformInfo{
		OS:           runtime.GOOS,
		Architecture: runtime.GOARCH,
	}

	// Detect kernel version
	if kernel, err := d.detectKernel(); err == nil {
		info.Kernel = kernel
	} else {
		logging.Logger.Sugar().Warnw("Failed to detect kernel version", "error", err)
	}

	// Detect CPU information
	if cpuInfo, err := d.detectCPU(); err == nil {
		info.CPUModel = cpuInfo.model
		info.CPUCores = cpuInfo.cores
		info.CPUSockets = cpuInfo.sockets
		info.BaseFreqMHz = cpuInfo.baseFreq
		info.MaxFreqMHz = cpuInfo.maxFreq
	} else {
		logging.Logger.Sugar().Warnw("Failed to detect CPU information", "error", err)
	}

	// Detect memory information
	if memInfo, err := d.detectMemory(); err == nil {
		info.TotalMemoryGB = memInfo.totalGB
		info.AvailableMemoryGB = memInfo.availableGB
	} else {
		logging.Logger.Sugar().Warnw("Failed to detect memory information", "error", err)
	}

	// Detect SIMD support
	info.SIMDSupport = d.detectSIMD()

	// Detect GPU information
	if gpuInfo, err := d.detectGPU(); err == nil {
		info.GPUInfo = gpuInfo
	} else {
		logging.Logger.Sugar().Warnw("Failed to detect GPU information", "error", err)
	}

	// Detect storage information
	if storageInfo, err := d.detectStorage(); err == nil {
		info.StorageInfo = storageInfo
	} else {
		logging.Logger.Sugar().Warnw("Failed to detect storage information", "error", err)
	}

	// Detect network information
	if netInfo, err := d.detectNetwork(); err == nil {
		info.NetworkInfo = netInfo
	} else {
		logging.Logger.Sugar().Warnw("Failed to detect network information", "error", err)
	}

	// Detect power information
	if powerInfo, err := d.detectPower(); err == nil {
		info.PowerInfo = powerInfo
	} else {
		logging.Logger.Sugar().Warnw("Failed to detect power information", "error", err)
	}

	// Assess compatibility
	info.Compatibility = d.assessCompatibility(info)

	// Cache the result
	d.cache = info
	d.cacheTime = time.Now()

	logging.Logger.Sugar().Infow("Platform detection completed",
		"cpu_cores", info.CPUCores,
		"memory_gb", info.TotalMemoryGB,
		"gpu_count", len(info.GPUInfo),
		"compatibility_score", info.Compatibility.Score,
	)

	return info, nil
}

// detectKernel detects the kernel version
func (d *Detector) detectKernel() (string, error) {
	cmd := exec.Command("uname", "-r")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to run uname: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

// cpuInfo contains CPU detection results
type cpuInfo struct {
	model    string
	cores    int
	sockets  int
	baseFreq int
	maxFreq  int
}

// detectCPU detects CPU information
func (d *Detector) detectCPU() (*cpuInfo, error) {
	info := &cpuInfo{}

	// Read /proc/cpuinfo
	content, err := exec.Command("cat", "/proc/cpuinfo").Output()
	if err != nil {
		return nil, fmt.Errorf("failed to read cpuinfo: %w", err)
	}

	lines := strings.Split(string(content), "\n")
	var physicalIDs []string
	freqs := make(map[string]int)

	for _, line := range lines {
		parts := strings.Split(line, ":")
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		switch key {
		case "model name":
			info.model = value
		case "cpu family":
			// Track unique physical IDs for socket count
			if !contains(physicalIDs, value) {
				physicalIDs = append(physicalIDs, value)
			}
		case "cpu MHz":
			if freq, err := strconv.Atoi(strings.Split(value, ".")[0]); err == nil {
				freqs[value] = freq
			}
		case "siblings":
			if cores, err := strconv.Atoi(value); err == nil {
				info.cores = cores
			}
		}
	}

	info.sockets = len(physicalIDs)

	// Calculate frequency range
	if len(freqs) > 0 {
		minFreq := int(^uint(0) >> 1) // max int
		maxFreq := 0
		for _, freq := range freqs {
			if freq < minFreq {
				minFreq = freq
			}
			if freq > maxFreq {
				maxFreq = freq
			}
		}
		info.baseFreq = minFreq
		info.maxFreq = maxFreq
	}

	return info, nil
}

// detectMemory detects memory information
func (d *Detector) detectMemory() (*struct{ totalGB, availableGB int }, error) {
	content, err := exec.Command("cat", "/proc/meminfo").Output()
	if err != nil {
		return nil, fmt.Errorf("failed to read meminfo: %w", err)
	}

	var totalKB, availableKB int
	lines := strings.Split(string(content), "\n")

	for _, line := range lines {
		parts := strings.Split(line, ":")
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		if key == "MemTotal" {
			if kb, err := strconv.Atoi(strings.Fields(value)[0]); err == nil {
				totalKB = kb
			}
		}
		if key == "MemAvailable" {
			if kb, err := strconv.Atoi(strings.Fields(value)[0]); err == nil {
				availableKB = kb
			}
		}
	}

	// Fallback to free command if MemAvailable not available
	if availableKB == 0 {
		cmd := exec.Command("free", "-k")
		output, err := cmd.Output()
		if err == nil {
			lines := strings.Split(string(output), "\n")
			for _, line := range lines {
				if strings.HasPrefix(line, "Mem:") {
					fields := strings.Fields(line)
					if len(fields) >= 7 {
						if kb, err := strconv.Atoi(fields[6]); err == nil {
							availableKB = kb
						}
					}
				}
			}
		}
	}

	return &struct{ totalGB, availableGB int }{
		totalGB:     totalKB / 1024 / 1024,
		availableGB: availableKB / 1024 / 1024,
	}, nil
}

// detectSIMD detects SIMD support
func (d *Detector) detectSIMD() SIMDSupport {
	support := SIMDSupport{}

	// Check for AVX-512
	if d.hasFeature("avx512") {
		support.AVX512 = true
	}

	// Check for AVX2
	if d.hasFeature("avx2") {
		support.AVX2 = true
	}

	// Check for AVX
	if d.hasFeature("avx") {
		support.AVX = true
	}

	// Check for SSE4.2
	if d.hasFeature("sse4_2") {
		support.SSE42 = true
	}

	// Check for NEON (ARM)
	if runtime.GOARCH == "arm64" {
		if d.hasFeature("neon") || d.hasFeature("asimd") {
			support.NEON = true
		}
	}

	return support
}

// hasFeature checks if a CPU feature is available
func (d *Detector) hasFeature(feature string) bool {
	cmd := exec.Command("grep", "-q", feature, "/proc/cpuinfo")
	return cmd.Run() == nil
}

// detectGPU detects GPU information
func (d *Detector) detectGPU() ([]GPUInfo, error) {
	var gpus []GPUInfo

	// Detect NVIDIA GPUs
	if nvidiaInfo, err := d.detectNVIDIA(); err == nil {
		gpus = append(gpus, nvidiaInfo...)
	}

	// Detect AMD GPUs
	if amdInfo, err := d.detectAMD(); err == nil {
		gpus = append(gpus, amdInfo...)
	}

	// Detect Intel GPUs
	if intelInfo, err := d.detectIntel(); err == nil {
		gpus = append(gpus, intelInfo...)
	}

	return gpus, nil
}

// detectNVIDIA detects NVIDIA GPUs
func (d *Detector) detectNVIDIA() ([]GPUInfo, error) {
	var gpus []GPUInfo

	cmd := exec.Command("nvidia-smi", "--query-gpu=index,name,driver_version,memory.total", "--format=csv,noheader,nounits")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi failed: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		fields := strings.Split(line, ", ")
		if len(fields) >= 4 {
			memoryGB, _ := strconv.Atoi(strings.TrimSpace(fields[3]))

			gpu := GPUInfo{
				Index:    i,
				Name:     strings.TrimSpace(fields[1]),
				Driver:   strings.TrimSpace(fields[2]),
				MemoryGB: memoryGB,
			}

			// Get CUDA version
			if cudaCmd := exec.Command("nvidia-smi", "--query-gpu=driver_version", "--format=csv,noheader,nounits"); cudaCmd.Run() == nil {
				if cudaOutput, err := cudaCmd.Output(); err == nil {
					gpu.CUDAVersion = strings.TrimSpace(string(cudaOutput))
				}
			}

			gpus = append(gpus, gpu)
		}
	}

	return gpus, nil
}

// detectAMD detects AMD GPUs
func (d *Detector) detectAMD() ([]GPUInfo, error) {
	var gpus []GPUInfo

	// Check for ROCm
	cmd := exec.Command("rocm-smi", "--showproductname", "--showmeminfo", "vram")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("rocm-smi failed: %w", err)
	}

	// Parse ROCm output (this is a simplified parser)
	lines := strings.Split(string(output), "\n")
	for i, line := range lines {
		if strings.Contains(line, "GPU") && strings.Contains(line, "VRAM") {
			// Extract GPU name and memory info
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				gpu := GPUInfo{
					Index:    i,
					Name:     fmt.Sprintf("AMD GPU %d", i),
					Driver:   "ROCm",
					MemoryGB: 0, // Would need more sophisticated parsing
				}

				// Try to get ROCm version
				if versionCmd := exec.Command("rocm-smi", "--showversion"); versionCmd.Run() == nil {
					if versionOutput, err := versionCmd.Output(); err == nil {
						gpu.ROCMVersion = strings.TrimSpace(string(versionOutput))
					}
				}

				gpus = append(gpus, gpu)
			}
		}
	}

	return gpus, nil
}

// detectIntel detects Intel GPUs
func (d *Detector) detectIntel() ([]GPUInfo, error) {
	var gpus []GPUInfo

	// Check for Intel GPU detection
	cmd := exec.Command("lspci", "-v")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("lspci failed: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for i, line := range lines {
		if strings.Contains(line, "VGA") && strings.Contains(line, "Intel") {
			gpu := GPUInfo{
				Index:  i,
				Name:   "Intel Integrated Graphics",
				Driver: "i915", // Common Intel driver
			}
			gpus = append(gpus, gpu)
			break // Only one integrated GPU typically
		}
	}

	return gpus, nil
}

// detectStorage detects storage information
func (d *Detector) detectStorage() ([]StorageInfo, error) {
	var storage []StorageInfo

	cmd := exec.Command("df", "-BG", "-x", "tmpfs", "-x", "devtmpfs")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("df failed: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines[1:] { // Skip header
		fields := strings.Fields(line)
		if len(fields) >= 4 {
			size, _ := strconv.Atoi(strings.TrimSuffix(fields[1], "G"))
			available, _ := strconv.Atoi(strings.TrimSuffix(fields[3], "G"))

			storageInfo := StorageInfo{
				Device:      fields[0],
				SizeGB:      size,
				AvailableGB: available,
			}

			// Determine storage type
			if strings.Contains(fields[0], "nvme") {
				storageInfo.Type = "NVMe SSD"
			} else if strings.Contains(fields[0], "sd") {
				storageInfo.Type = "SATA SSD/HDD"
			} else {
				storageInfo.Type = "Other"
			}

			storage = append(storage, storageInfo)
		}
	}

	return storage, nil
}

// detectNetwork detects network information
func (d *Detector) detectNetwork() (NetworkInfo, error) {
	info := NetworkInfo{}

	// Get network interfaces
	cmd := exec.Command("ip", "link", "show")
	output, err := cmd.Output()
	if err != nil {
		return info, fmt.Errorf("ip link failed: %w", err)
	}

	interfaces := strings.FieldsFunc(string(output), func(r rune) bool {
		return r == '\n' || r == '\t'
	})

	var interfaceNames []string
	for _, iface := range interfaces {
		if strings.Contains(iface, ":") && !strings.Contains(iface, "lo:") {
			parts := strings.Split(iface, ":")
			if len(parts) > 0 {
				interfaceNames = append(interfaceNames, strings.TrimSpace(parts[0]))
			}
		}
	}

	info.Interfaces = interfaceNames

	// Check for RDMA support
	if d.hasFeature("rdma") || d.checkCommand("ibstat") {
		info.RDMA = true
	}

	// Check for InfiniBand
	if d.checkCommand("ibstat") {
		info.Infiniband = true
	}

	return info, nil
}

// detectPower detects power management information
func (d *Detector) detectPower() (PowerInfo, error) {
	info := PowerInfo{}

	// Check for battery
	if _, err := exec.Command("cat", "/sys/class/power_supply/BAT*/capacity").Output(); err == nil {
		info.Battery = true
	}

	// Check ACPI support
	if _, err := exec.Command("test", "-d", "/sys/firmware/acpi").Output(); err == nil {
		info.ACPI = true
	}

	// Check thermal throttling
	if _, err := exec.Command("cat", "/sys/devices/system/cpu/cpu*/thermal_throttle/*").Output(); err == nil {
		info.ThermalThrottling = true
	}

	// Determine power mode (simplified)
	if info.Battery {
		info.PowerMode = "battery"
	} else {
		info.PowerMode = "ac_power"
	}

	return info, nil
}

// assessCompatibility assesses platform compatibility for Fluxibri
func (d *Detector) assessCompatibility(info *PlatformInfo) CompatibilityInfo {
	compat := CompatibilityInfo{
		Score:             1.0,
		SupportedBackends: []string{"llama.cpp"},
	}

	var issues []string
	var recommendations []string

	// CPU assessment
	if info.CPUCores < 2 {
		issues = append(issues, "Insufficient CPU cores")
		compat.Score -= 0.3
		recommendations = append(recommendations, "Consider using a system with at least 4 CPU cores")
	}

	// Memory assessment
	if info.TotalMemoryGB < 4 {
		issues = append(issues, "Insufficient memory")
		compat.Score -= 0.3
		recommendations = append(recommendations, "Consider using a system with at least 8GB RAM")
	} else if info.TotalMemoryGB < 8 {
		recommendations = append(recommendations, "Consider upgrading to 16GB+ RAM for better performance")
	}

	// GPU assessment
	if len(info.GPUInfo) > 0 {
		compat.SupportedBackends = append(compat.SupportedBackends, "vllm", "sglang")
	} else {
		recommendations = append(recommendations, "Consider adding GPU support for better AI performance")
	}

	// SIMD assessment
	if !info.SIMDSupport.AVX2 && !info.SIMDSupport.NEON {
		issues = append(issues, "Limited SIMD support may impact performance")
		compat.Score -= 0.1
		recommendations = append(recommendations, "Modern CPU with AVX2/NEON support recommended")
	}

	// Kernel compatibility
	if strings.Contains(info.Kernel, "6.14") || strings.Contains(info.Kernel, "6.15") {
		issues = append(issues, "Kernel version may have regressions")
		compat.Score -= 0.1
		recommendations = append(recommendations, "Consider using kernel 6.6 LTS for better stability")
	}

	// Storage assessment
	hasFastStorage := false
	for _, storage := range info.StorageInfo {
		if storage.Type == "NVMe SSD" && storage.AvailableGB > 10 {
			hasFastStorage = true
			break
		}
	}
	if !hasFastStorage {
		recommendations = append(recommendations, "NVMe SSD recommended for model loading performance")
	}

	compat.Issues = issues
	compat.Recommendations = recommendations

	// Ensure score is between 0 and 1
	if compat.Score < 0 {
		compat.Score = 0
	}
	if compat.Score > 1 {
		compat.Score = 1
	}

	return compat
}

// checkCommand checks if a command exists
func (d *Detector) checkCommand(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

// contains checks if a slice contains a string
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// GetPlatformInfo returns cached platform information or detects it if needed
func (d *Detector) GetPlatformInfo(ctx context.Context) (*PlatformInfo, error) {
	return d.DetectPlatform(ctx)
}

// IsCompatible checks if the platform is compatible with Fluxibri requirements
func (d *Detector) IsCompatible(ctx context.Context) (bool, []string, error) {
	info, err := d.DetectPlatform(ctx)
	if err != nil {
		return false, nil, err
	}

	compatible := info.Compatibility.Score >= 0.7
	return compatible, info.Compatibility.Recommendations, nil
}

// GetRecommendedBackends returns recommended backends for this platform
func (d *Detector) GetRecommendedBackends(ctx context.Context) ([]string, error) {
	info, err := d.DetectPlatform(ctx)
	if err != nil {
		return []string{"llama.cpp"}, err
	}

	return info.Compatibility.SupportedBackends, nil
}
