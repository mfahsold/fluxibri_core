// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gpu

import (
	"bufio"
	"os/exec"
	"strconv"
	"strings"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
)

type cudaBackend struct {
	devices []deviceInfo
}

func (b *cudaBackend) Name() string        { return "cuda" }
func (b *cudaBackend) Vendor() GPUVendor   { return VendorNVIDIA }
func (b *cudaBackend) Available() bool     { return len(b.devices) > 0 }
func (b *cudaBackend) GetDeviceCount() int { return len(b.devices) }

func (b *cudaBackend) GetDeviceInfo(index int) (string, int64, error) {
	if index < 0 || index >= len(b.devices) {
		return "", 0, ErrCUDAUnavailable
	}
	info := b.devices[index]
	return info.name, info.memory, nil
}

func (b *cudaBackend) CreateDevice(index int) (GPUDevice, error) {
	if index < 0 || index >= len(b.devices) {
		return nil, ErrCUDAUnavailable
	}
	info := b.devices[index]
	info.compute = "CUDA"
	return newGenericGPUDevice(info, VendorNVIDIA), nil
}

func detectCUDABackend() GPUBackend {
	devices := make([]deviceInfo, 0)

	if path, err := exec.LookPath("nvidia-smi"); err == nil {
		out, err := exec.Command(path, "--query-gpu=name,memory.total", "--format=csv,noheader,nounits").Output()
		if err == nil {
			scanner := bufio.NewScanner(strings.NewReader(string(out)))
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if line == "" {
					continue
				}
				parts := strings.Split(line, ",")
				name := strings.TrimSpace(parts[0])

				var memBytes int64
				if len(parts) > 1 {
					if mb, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
						memBytes = int64(mb) * 1024 * 1024
					}
				}
				devices = append(devices, deviceInfo{name: name, memory: memBytes, compute: "CUDA"})
			}
		}
	}

	if len(devices) == 0 {
		if vis := strings.TrimSpace(cfgpkg.GetEnvDirect("CUDA_VISIBLE_DEVICES")); vis != "" && vis != "none" {
			indices := strings.Split(vis, ",")
			for _, idx := range indices {
				idx = strings.TrimSpace(idx)
				if idx == "" {
					continue
				}
				devices = append(devices, deviceInfo{name: "CUDA GPU " + idx, memory: 0, compute: "CUDA"})
			}
		}
	}

	if len(devices) == 0 {
		return nil
	}

	return &cudaBackend{devices: devices}
}
