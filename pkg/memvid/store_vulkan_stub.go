// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_vulkan

package memvid

import "fmt"

func (s *Store) SegmentsVulkan(ids []int) ([]string, error) {
	return nil, fmt.Errorf("memvid: vulkan decode unavailable (build without memvid_vulkan)")
}
