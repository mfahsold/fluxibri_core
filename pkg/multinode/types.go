package multinode

import "time"

// HardwareStatus contains current system metrics
type HardwareStatus struct {
	// Identification
	NodeID    string
	Timestamp time.Time
	UpSince   time.Time

	// CPU
	CPUUsage     float64 // 0-100 overall average
	CPUCount     int
	CPUModel     string
	CPUFrequency float64 // GHz

	// Memory
	MemoryTotal   uint64  // Bytes
	MemoryUsed    uint64  // Bytes
	MemoryFree    uint64  // Bytes
	MemoryPercent float64 // 0-100

	// Disk
	DiskTotal   uint64  // Bytes
	DiskUsed    uint64  // Bytes
	DiskFree    uint64  // Bytes
	DiskPercent float64 // 0-100

	// Temperature
	CPUTemp        int // Celsius, 0 if unavailable
	HasThermalInfo bool

	// GPU (if available)
	GPUAvailable bool
	GPUType      string  // "NVIDIA", "AMD", "Intel", "Metal"
	GPUUsage     float64 // 0-100
	GPUMemTotal  uint64  // Bytes
	GPUMemUsed   uint64  // Bytes
	GPUTemp      int     // Celsius, 0 if unavailable

	// Network
	NetworkInterfaces []NetworkInterface

	// Active processes (LLM-related)
	LLMProcesses []ProcessInfo
}

// NetworkInterface describes a network device
type NetworkInterface struct {
	Name      string
	IPAddress string
	BytesRecv uint64
	BytesSent uint64
}

// ProcessInfo describes a running process
type ProcessInfo struct {
	PID         int32
	Name        string
	CPUPercent  float64
	MemoryBytes uint64
}

// HealthStatus represents node health evaluation
type HealthStatus struct {
	Healthy         bool
	Degraded        bool
	Issues          []string // ["High CPU", "Running out of memory", etc]
	RecommendedTier string   // "big", "small", "micro"
}
