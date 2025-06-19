package main

import (
	"fmt"
	json "github.com/goccy/go-json"
	"net"
	"os"
	"os/exec"
	"strings"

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

func main() {
	hostInfo, err := host.Info()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	cpuInfo, err := cpu.Info()
	if err != nil || len(cpuInfo) == 0 {
		fmt.Fprintln(os.Stderr, "cpu info not available")
		os.Exit(1)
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
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(b))
}
