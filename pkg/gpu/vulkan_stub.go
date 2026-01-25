// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !gpu_vulkan

package gpu

type VulkanBackend struct{}

func (b *VulkanBackend) Available() bool     { return false }
func (b *VulkanBackend) Name() string        { return "vulkan" }
func (b *VulkanBackend) Vendor() GPUVendor   { return VendorQualcomm }
func (b *VulkanBackend) GetDeviceCount() int { return 0 }
func (b *VulkanBackend) GetDeviceInfo(int) (string, int64, error) {
	return "", 0, ErrVulkanUnavailable
}
func (b *VulkanBackend) CreateDevice(int) (GPUDevice, error) { return nil, ErrVulkanUnavailable }

func detectVulkanBackend() *VulkanBackend {
	return nil
}
