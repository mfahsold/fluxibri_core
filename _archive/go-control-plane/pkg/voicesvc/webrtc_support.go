// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voicesvc

// HasWebRTC reports whether the binary was compiled with WebRTC support.
func HasWebRTC() bool {
	return compiledWithWebRTC
}
