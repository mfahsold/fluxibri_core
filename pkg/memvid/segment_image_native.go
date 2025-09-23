// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_native

package memvid

/*
#cgo CFLAGS: -std=c11
#cgo LDFLAGS: -lqrencode -lzbar
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <qrencode.h>
#include <zbar.h>

typedef struct {
	int width;
	int height;
	uint8_t *pixels;
} qr_bitmap;

static int encode_qr_text(const char *text, qr_bitmap *out) {
	if (!text || !out) {
		return -1;
	}
	QRcode *code = QRcode_encodeString8bit(text, 0, QR_ECLEVEL_M);
	if (!code) {
		return -2;
	}
	const int border = 4;
	const int scale = 4;
	int dim = code->width + border * 2;
	int width = dim * scale;
	int height = dim * scale;
	uint8_t *buffer = (uint8_t *)malloc((size_t)width * (size_t)height);
	if (!buffer) {
		QRcode_free(code);
		return -3;
	}
	memset(buffer, 255, (size_t)width * (size_t)height);
	for (int y = 0; y < code->width; y++) {
		for (int x = 0; x < code->width; x++) {
			unsigned char module = code->data[y * code->width + x] & 0x01;
			if (!module) {
				continue;
			}
			int baseX = (x + border) * scale;
			int baseY = (y + border) * scale;
			for (int dy = 0; dy < scale; dy++) {
				uint8_t *row = buffer + (size_t)(baseY + dy) * (size_t)width;
				memset(row + baseX, 0, (size_t)scale);
			}
		}
	}
	QRcode_free(code);
	out->width = width;
	out->height = height;
	out->pixels = buffer;
	return 0;
}

static void free_qr_bitmap(qr_bitmap *bmp) {
	if (!bmp || !bmp->pixels) {
		return;
	}
	free(bmp->pixels);
	bmp->pixels = NULL;
}

static int decode_qr_bytes(const uint8_t *data, int width, int height, int stride, char **out_text) {
	if (!data || !out_text || width <= 0 || height <= 0) {
		return -1;
	}
	zbar_image_scanner_t *scanner = zbar_image_scanner_create();
	if (!scanner) {
		return -2;
	}
	zbar_image_scanner_set_config(scanner, ZBAR_NONE, ZBAR_CFG_ENABLE, 1);
	zbar_image_t *image = zbar_image_create();
	if (!image) {
		zbar_image_scanner_destroy(scanner);
		return -3;
	}
	unsigned long fmt = zbar_fourcc('Y','8','0','0');
	zbar_image_set_format(image, fmt);
	zbar_image_set_size(image, width, height);
	size_t sz = (size_t)width * (size_t)height;
	uint8_t *copy = (uint8_t *)malloc(sz);
	if (!copy) {
		zbar_image_destroy(image);
		zbar_image_scanner_destroy(scanner);
		return -4;
	}
	for (int y = 0; y < height; y++) {
		memcpy(copy + (size_t)y * (size_t)width, data + (size_t)y * (size_t)stride, (size_t)width);
	}
	zbar_image_set_data(image, copy, sz, zbar_image_free_data);
	int n = zbar_scan_image(scanner, image);
	if (n <= 0) {
		zbar_image_destroy(image);
		zbar_image_scanner_destroy(scanner);
		return -5;
	}
	const zbar_symbol_t *sym = zbar_image_first_symbol(image);
	if (!sym) {
		zbar_image_destroy(image);
		zbar_image_scanner_destroy(scanner);
		return -6;
	}
	const char *payload = zbar_symbol_get_data(sym);
	if (!payload) {
		zbar_image_destroy(image);
		zbar_image_scanner_destroy(scanner);
		return -7;
	}
	*out_text = strdup(payload);
	zbar_image_destroy(image);
	zbar_image_scanner_destroy(scanner);
	return *out_text ? 0 : -8;
}

*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"unsafe"
)

func segmentImage(seg string) image.Image {
	frame, err := encodeQRFrame(seg)
	if err != nil {
		return segmentImageFallback(seg)
	}
	return frame.toImage()
}

func encodeQRFrame(seg string) (qrFrame, error) {
	if seg == "" {
		img := segmentImageFallback(seg)
		return frameFromImage(img), nil
	}
	cText := C.CString(seg)
	if cText == nil {
		return qrFrame{}, errors.New("memvid: allocation failed")
	}
	defer C.free(unsafe.Pointer(cText))
	var bmp C.qr_bitmap
	if rc := C.encode_qr_text(cText, &bmp); rc != 0 {
		return qrFrame{}, fmt.Errorf("memvid: encode qr error %d", int(rc))
	}
	defer C.free_qr_bitmap(&bmp)
	width := int(bmp.width)
	height := int(bmp.height)
	sz := width * height
	if sz <= 0 {
		return qrFrame{}, errors.New("memvid: invalid qr size")
	}
	buf := C.GoBytes(unsafe.Pointer(bmp.pixels), C.int(sz))
	return qrFrame{width: uint16(width), height: uint16(height), data: buf}, nil
}

func decodeImage(img image.Image) string {
	gray := toGray(img)
	text, err := decodeQR(gray)
	if err != nil {
		return decodeImageFallback(img)
	}
	return text
}

func decodeQR(img *image.Gray) (string, error) {
	if len(img.Pix) == 0 {
		return "", errors.New("memvid: empty image")
	}
	var out *C.char
	rc := C.decode_qr_bytes((*C.uint8_t)(unsafe.Pointer(&img.Pix[0])), C.int(img.Bounds().Dx()), C.int(img.Bounds().Dy()), C.int(img.Stride), &out)
	if rc != 0 || out == nil {
		return "", fmt.Errorf("memvid: decode qr error %d", int(rc))
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out), nil
}

func toGray(img image.Image) *image.Gray {
	if g, ok := img.(*image.Gray); ok {
		return g
	}
	gray := image.NewGray(img.Bounds())
	draw.Draw(gray, img.Bounds(), img, img.Bounds().Min, draw.Src)
	return gray
}

func extractTight(gray *image.Gray) []byte {
	b := gray.Bounds()
	data := make([]byte, b.Dx()*b.Dy())
	for y := 0; y < b.Dy(); y++ {
		row := gray.Pix[y*gray.Stride : y*gray.Stride+b.Dx()]
		copy(data[y*b.Dx():(y+1)*b.Dx()], row)
	}
	return data
}

func grayFromData(width, height int, data []byte) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		copy(img.Pix[y*img.Stride:y*img.Stride+width], data[y*width:(y+1)*width])
	}
	return img
}
