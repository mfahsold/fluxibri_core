// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gpu

import (
	"bufio"
	"os/exec"
	"strconv"
	"strings"
)

type rocmBackend struct {
	devices []deviceInfo
}

func (b *rocmBackend) Name() string        { return "rocm" }
func (b *rocmBackend) Vendor() GPUVendor   { return VendorAMD }
func (b *rocmBackend) Available() bool     { return len(b.devices) > 0 }
func (b *rocmBackend) GetDeviceCount() int { return len(b.devices) }

func (b *rocmBackend) GetDeviceInfo(index int) (string, int64, error) {
	if index < 0 || index >= len(b.devices) {
		return "", 0, ErrGPUUnavailable
	}
	info := b.devices[index]
	return info.name, info.memory, nil
}

func (b *rocmBackend) CreateDevice(index int) (GPUDevice, error) {
	if index < 0 || index >= len(b.devices) {
		return nil, ErrGPUUnavailable
	}
	info := b.devices[index]
	info.compute = "ROCm"
	return newGenericGPUDevice(info, VendorAMD), nil
}

func detectROCmBackend() GPUBackend {
	path, err := exec.LookPath("rocm-smi")
	if err != nil {
		return nil
	}

	out, err := exec.Command(path, "--showproductname", "--csv").Output()
	if err != nil {
		return nil
	}

	names := parseROCmCSV(out)
	if len(names) == 0 {
		return nil
	}

	memOut, err := exec.Command(path, "--showmeminfo", "vram", "--csv").Output()
	memories := parseROCmMemory(memOut)

	devices := make([]deviceInfo, 0, len(names))
	for idx, name := range names {
		info := deviceInfo{name: name, compute: "ROCm"}
		if memBytes, ok := memories[idx]; ok {
			info.memory = memBytes
		}
		devices = append(devices, info)
	}

	if len(devices) == 0 {
		return nil
	}

	return &rocmBackend{devices: devices}
}

func parseROCmCSV(data []byte) []string {
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	results := make([]string, 0)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(strings.ToLower(line), "gpu") || strings.HasPrefix(strings.ToLower(line), "device") {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}
		name := strings.TrimSpace(parts[len(parts)-1])
		if name != "" {
			results = append(results, name)
		}
	}
	return results
}

func parseROCmMemory(data []byte) map[int]int64 {
	results := make(map[int]int64)
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(strings.ToLower(line), "gpu") || strings.HasPrefix(strings.ToLower(line), "device") {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			continue
		}
		idxStr := strings.TrimSpace(parts[0])
		memStr := strings.TrimSuffix(strings.TrimSpace(parts[len(parts)-1]), "MB")
		memStr = strings.TrimSpace(memStr)
		gpuIdx, errIdx := strconv.Atoi(idxStr)
		memMB, errMem := strconv.ParseFloat(memStr, 64)
		if errIdx == nil && errMem == nil {
			results[gpuIdx] = int64(memMB * 1024 * 1024)
		}
	}
	return results
}
