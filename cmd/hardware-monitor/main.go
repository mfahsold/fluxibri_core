package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/multinode/monitor"
	"github.com/sirupsen/logrus"
)

func main() {
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)

	// Get node ID from environment or hostname
	nodeID := os.Getenv("FLUXIBRI_NODE_ID")
	if nodeID == "" {
		hostname, _ := os.Hostname()
		nodeID = hostname
	}

	logger.WithField("node_id", nodeID).Info("Starting hardware monitor CLI")

	// Create and start monitor
	hwMonitor := monitor.NewMonitor(nodeID, logger)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := hwMonitor.Start(ctx); err != nil {
		logger.WithError(err).Fatal("Failed to start monitor")
	}

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Print status every 5 seconds
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	fmt.Println("\n=== Fluxibri Hardware Monitor ===")
	fmt.Printf("Node ID: %s\n\n", nodeID)

	for {
		select {
		case <-sigChan:
			logger.Info("Shutdown signal received")
			return

		case <-ticker.C:
			status := hwMonitor.GetLatestStatus()
			if status == nil {
				continue
			}

			// Print formatted output
			printStatus(status)
		}
	}
}

func printStatus(status *multinode.HardwareStatus) {
	fmt.Print("\033[2J\033[H") // Clear screen

	fmt.Println("=== Fluxibri Hardware Monitor ===")
	fmt.Printf("Timestamp: %s\n\n", status.Timestamp.Format("15:04:05"))

	// CPU
	fmt.Printf("CPU: %d cores @ %.1f GHz\n", status.CPUCount, status.CPUFrequency)
	fmt.Printf("  Model: %s\n", status.CPUModel)
	fmt.Printf("  Usage: %.1f%%\n\n", status.CPUUsage)

	// Memory
	memTotalGB := float64(status.MemoryTotal) / (1024 * 1024 * 1024)
	memUsedGB := float64(status.MemoryUsed) / (1024 * 1024 * 1024)
	fmt.Printf("Memory: %.2f GB / %.2f GB (%.1f%%)\n\n", memUsedGB, memTotalGB, status.MemoryPercent)

	// Temperature
	if status.HasThermalInfo {
		fmt.Printf("Temperature: %d°C\n\n", status.CPUTemp)
	}

	// GPU
	if status.GPUAvailable {
		fmt.Printf("GPU: %s\n", status.GPUType)
		fmt.Printf("  Usage: %.1f%%\n", status.GPUUsage)
		gpuTotalGB := float64(status.GPUMemTotal) / (1024 * 1024 * 1024)
		gpuUsedGB := float64(status.GPUMemUsed) / (1024 * 1024 * 1024)
		fmt.Printf("  Memory: %.2f GB / %.2f GB\n\n", gpuUsedGB, gpuTotalGB)
	}

	// Recommendations
	health := status.EvaluateHealth()
	fmt.Printf("Recommended Tier: %s\n", health.RecommendedTier)
	fmt.Printf("Healthy: %v\n", health.Healthy)

	if len(health.Issues) > 0 {
		fmt.Println("\nIssues:")
		for _, issue := range health.Issues {
			fmt.Printf("  - %s\n", issue)
		}
	}

	// JSON export option
	if os.Getenv("FORMAT") == "json" {
		data, _ := json.MarshalIndent(status, "", "  ")
		fmt.Printf("\nJSON:\n%s\n", data)
	}
}

// Imported from pkg/multinode but shown for reference
type HardwareStatus struct {
	NodeID         string
	Timestamp      time.Time
	UpSince        time.Time
	CPUUsage       float64
	CPUCount       int
	CPUModel       string
	CPUFrequency   float64
	MemoryTotal    uint64
	MemoryUsed     uint64
	MemoryFree     uint64
	MemoryPercent  float64
	CPUTemp        int
	HasThermalInfo bool
	GPUAvailable   bool
	GPUType        string
	GPUUsage       float64
	GPUMemTotal    uint64
	GPUMemUsed     uint64
	GPUTemp        int
}

// Placeholder - import from pkg/multinode
func (h *HardwareStatus) EvaluateHealth() interface{} {
	return map[string]interface{}{
		"healthy":          true,
		"recommended_tier": "big",
		"issues":           []string{},
	}
}
