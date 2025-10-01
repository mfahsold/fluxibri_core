// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
)

// segmentImageFallback converts text into an RGB image by packing up to three
// bytes into a single pixel. This mirrors the pre-existing Go implementation and
// remains available for builds that do not opt into the native QR pipeline.
func segmentImageFallback(seg string) image.Image {
	data := []byte(seg)
	width := 64
	height := (len(data)+2)/3/width + 1
	if height%2 != 0 {
		height++
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.Black}, image.Point{}, draw.Src)
	for i := 0; i < len(data); i += 3 {
		r := data[i]
		g := byte(0)
		b := byte(0)
		if i+1 < len(data) {
			g = data[i+1]
		}
		if i+2 < len(data) {
			b = data[i+2]
		}
		x := (i / 3) % width
		y := (i / 3) / width
		img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
	}
	return img
}

// decodeImageFallback reverses segmentImageFallback and reconstructs the raw
// bytes from the packed RGB pixels.
func decodeImageFallback(img image.Image) string {
    b := make([]byte, 0, img.Bounds().Dx()*img.Bounds().Dy()*3)
    for y := 0; y < img.Bounds().Dy(); y++ {
        for x := 0; x < img.Bounds().Dx(); x++ {
            r, g, b2, _ := img.At(x, y).RGBA()
            b = append(b, byte(r>>8), byte(g>>8), byte(b2>>8))
        }
    }
    b = bytes.TrimRight(b, "\x00")
    // Ensure valid UTF-8 for downstream protobuf string fields
    cleaned := bytes.ToValidUTF8(b, []byte(" "))
    return string(cleaned)
}
