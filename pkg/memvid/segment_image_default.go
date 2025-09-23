// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_native

package memvid

import "image"

func segmentImage(seg string) image.Image { return segmentImageFallback(seg) }

func decodeImage(img image.Image) string { return decodeImageFallback(img) }
