// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_bindings

package memvid

import "fmt"

// ffmpegBindings uses libav* via cgo. CTX-24 intends to replace the CLI encoder
// with this implementation once feature-complete.
type ffmpegBindings struct{}

func (ffmpegBindings) check(*Store) error { return nil }
func (ffmpegBindings) encodeSegments(*Store, []string) error {
	return fmt.Errorf("ffmpeg bindings not implemented")
}
func (ffmpegBindings) decodeSegments(*Store) ([]string, error) {
	return nil, fmt.Errorf("ffmpeg bindings not implemented")
}
func (ffmpegBindings) decodeFrame(*Store, int) (string, error) {
	return "", fmt.Errorf("ffmpeg bindings not implemented")
}
