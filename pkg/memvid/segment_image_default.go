//go:build !memvid_native

package memvid

import "image"

func segmentImage(seg string) image.Image { return segmentImageFallback(seg) }

func decodeImage(img image.Image) string { return decodeImageFallback(img) }
