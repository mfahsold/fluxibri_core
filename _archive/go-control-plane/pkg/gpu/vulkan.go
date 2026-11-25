// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build gpu_vulkan

package gpu

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// detectVulkanBackend checks if Vulkan is available and properly configured.
func detectVulkanBackend() *VulkanBackend {
	logger := logging.Logger.Sugar()

	icdPaths := []string{
		"/usr/share/vulkan/icd.d",
		"/etc/vulkan/icd.d",
		"/usr/local/share/vulkan/icd.d",
	}

	var infos []deviceInfo

	for _, icdPath := range icdPaths {
		if _, err := os.Stat(icdPath); err == nil {
			files, err := filepath.Glob(filepath.Join(icdPath, "*.json"))
			if err == nil && len(files) > 0 {
				logger.Debugf("found Vulkan ICD files in %s: %v", icdPath, files)
				for _, file := range files {
					if data, err := os.ReadFile(file); err == nil {
						content := strings.ToLower(string(data))
						if strings.Contains(content, "adreno") ||
							strings.Contains(content, "qualcomm") ||
							strings.Contains(content, "freedreno") ||
							strings.Contains(content, "turnip") {
							logger.Infof("detected Adreno/Qualcomm Vulkan driver: %s", file)
							infos = append(infos, deviceInfo{compute: "Vulkan"})
							break
						}
					}
				}
			}
		}
	}

	if len(infos) == 0 && viper.GetString("VULKAN_ADRENO_DETECTED") == "1" {
		infos = append(infos, deviceInfo{compute: "Vulkan"})
	}

	if len(infos) == 0 {
		logger.Debug("Vulkan ICD files not found")
		return nil
	}

	for i := range infos {
		name := "Adreno GPU"
		if model := viper.GetString("ADRENO_MODEL"); model != "" {
			name = fmt.Sprintf("Adreno %s", model)
		}
		mem := int64(4 * 1024 * 1024 * 1024)
		if memStr := viper.GetString("ADRENO_MEMORY_MB"); memStr != "" {
			if mb, err := strconv.Atoi(memStr); err == 0 {
				mem = int64(mb) * 1024 * 1024
			}
		}
		infos[i].name = name
		infos[i].memory = mem
		infos[i].compute = "Vulkan"
	}

	return &VulkanBackend{
		available: true,
		devices:   infos,
	}
}

// VulkanBackend implements GPUBackend for Vulkan Compute
type VulkanBackend struct {
	available bool
	devices   []deviceInfo
}

func (b *VulkanBackend) Name() string      { return "vulkan" }
func (b *VulkanBackend) Vendor() GPUVendor { return VendorQualcomm }
func (b *VulkanBackend) Available() bool   { return b.available }
func (b *VulkanBackend) GetDeviceCount() int {
	return len(b.devices)
}

func (b *VulkanBackend) GetDeviceInfo(index int) (string, int64, error) {
	if index < 0 || index >= len(b.devices) {
		return "", 0, ErrGPUUnavailable
	}
	info := b.devices[index]
	return info.name, info.memory, nil
}

func (b *VulkanBackend) CreateDevice(index int) (GPUDevice, error) {
	if index < 0 || index >= len(b.devices) {
		return nil, ErrGPUUnavailable
	}
	info := b.devices[index]
	logger := logging.Logger.Sugar()
	logger.Infof("initialized Vulkan device %d: %s (%d MB)", index, info.name, info.memory/1024/1024)
	return newGenericGPUDevice(info, VendorQualcomm), nil
}
