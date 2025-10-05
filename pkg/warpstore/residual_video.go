// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later
//lint:file-ignore U1000 Residual decode helpers remain unused until video caches are enabled

package warpstore

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/memvid"
	"github.com/spf13/viper"
)

// residualVideoMeta captures how Cb/Cr values were quantised into NV12 frames.
type residualVideoMeta struct {
	FrameWidth  int
	FrameHeight int
	CbScale     float32
	CrScale     float32
	Count       int
}

func quantiseResiduals(pairs [][2]float32) ([]byte, residualVideoMeta) {
	meta := residualVideoMeta{Count: len(pairs)}
	if len(pairs) == 0 {
		return nil, meta
	}
	var maxAbsCb, maxAbsCr float32
	for _, pair := range pairs {
		cb := float32(math.Abs(float64(pair[0])))
		cr := float32(math.Abs(float64(pair[1])))
		if cb > maxAbsCb {
			maxAbsCb = cb
		}
		if cr > maxAbsCr {
			maxAbsCr = cr
		}
	}
	if maxAbsCb == 0 {
		maxAbsCb = 1
	}
	if maxAbsCr == 0 {
		maxAbsCr = 1
	}
	meta.CbScale = maxAbsCb
	meta.CrScale = maxAbsCr
	buf := make([]byte, len(pairs)*2)
	for i, pair := range pairs {
		buf[i*2] = quantiseComponent(pair[0], maxAbsCb)
		buf[i*2+1] = quantiseComponent(pair[1], maxAbsCr)
	}
	return buf, meta
}

func quantiseComponent(val float32, scale float32) byte {
	if scale == 0 {
		return 128
	}
	ratio := float64(val) / float64(scale)
	if ratio > 1 {
		ratio = 1
	} else if ratio < -1 {
		ratio = -1
	}
	q := math.Round(ratio*127.0 + 128.0)
	if q < 0 {
		q = 0
	}
	if q > 255 {
		q = 255
	}
	return byte(q)
}

func dequantiseComponent(q byte, scale float32) float32 {
	if scale == 0 {
		return 0
	}
	return float32(((float64(q) - 128.0) / 127.0) * float64(scale))
}

func layoutNV12Frame(meta *residualVideoMeta, quantised []byte) []byte {
	if meta.Count == 0 {
		meta.FrameWidth = 2
		meta.FrameHeight = 2
		return []byte{16, 16, 16, 16, 128, 128}
	}
	blocksPerRow := int(math.Ceil(math.Sqrt(float64(meta.Count))))
	if blocksPerRow <= 0 {
		blocksPerRow = 1
	}
	blockRows := int(math.Ceil(float64(meta.Count) / float64(blocksPerRow)))
	width := nearestEven(blocksPerRow * 2)
	height := nearestEven(blockRows * 2)
	if width == 0 {
		width = 2
	}
	if height == 0 {
		height = 2
	}
	meta.FrameWidth = width
	meta.FrameHeight = height
	ySize := width * height
	uvSize := ySize / 2
	frame := make([]byte, ySize+uvSize)
	for i := 0; i < ySize; i++ {
		frame[i] = 16
	}
	uv := frame[ySize:]
	for i := range uv {
		uv[i] = 128
	}
	if len(quantised) == 0 {
		return frame
	}
	blocksPerUVRow := width / 2
	for idx := 0; idx < meta.Count; idx++ {
		row := idx / blocksPerUVRow
		col := idx % blocksPerUVRow
		offset := row*width + col*2
		if offset+1 >= len(uv) {
			continue
		}
		uv[offset] = quantised[idx*2]
		uv[offset+1] = quantised[idx*2+1]
	}
	return frame
}

func nearestEven(v int) int {
	if v%2 == 0 {
		return v
	}
	return v + 1
}

func encodeResidualVideo(ctx context.Context, frame []byte, meta residualVideoMeta, out string) error {
	if len(frame) == 0 {
		return nil
	}
	encoder := strings.TrimSpace(viper.GetString("WARP_MEMVID_ENCODER"))
	if encoder == "" {
		encoder = "libx264"
	}
	frames := [][]byte{frame}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return memvid.EncodeMemvidShard(ctx, frames, meta.FrameWidth, meta.FrameHeight, 1, encoder, out)
}

func decodeResidualBytes(quantised []byte, idx int, meta residualVideoMeta) ([2]float32, error) {
	if idx < 0 || idx >= meta.Count {
		return [2]float32{}, fmt.Errorf("warpstore: residual %d out of range (n=%d)", idx, meta.Count)
	}
	pos := idx * 2
	if pos+1 >= len(quantised) {
		return [2]float32{}, fmt.Errorf("warpstore: residual %d payload truncated", idx)
	}
	cb := dequantiseComponent(quantised[pos], meta.CbScale)
	cr := dequantiseComponent(quantised[pos+1], meta.CrScale)
	return [2]float32{cb, cr}, nil
}

const residualEncoderHint = "nv12-420"

func loadResidualVideoMeta(count int, cbScale, crScale float32, width, height int) residualVideoMeta {
	return residualVideoMeta{Count: count, CbScale: cbScale, CrScale: crScale, FrameWidth: width, FrameHeight: height}
}

var encoderConfig residualEncoderConfig

type residualEncoderConfig struct {
	OverrideEncoder string
}

func setResidualEncoderForTests(name string) {
	encoderConfig.OverrideEncoder = name
}

func encodeResidualVideoWithConfig(ctx context.Context, frame []byte, meta residualVideoMeta, out string) error {
	encoder := encoderConfig.OverrideEncoder
	if encoder == "" {
		return encodeResidualVideo(ctx, frame, meta, out)
	}
	frames := [][]byte{frame}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return memvid.EncodeMemvidShard(ctx, frames, meta.FrameWidth, meta.FrameHeight, 1, encoder, out)
}

func parseResidualEncoderEnv() (string, bool) {
	strict := false
	encoder := strings.TrimSpace(viper.GetString("WARP_MEMVID_ENCODER"))
	if v := strings.TrimSpace(viper.GetString("WARP_MEMVID_ENCODER_STRICT")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			strict = b
		}
	}
	return encoder, strict
}

func logResidualEncoding(meta residualVideoMeta, encoder string) {
	logging.Logger.Sugar().Infow("warpstore residual encoding",
		"encoder", encoder,
		"width", meta.FrameWidth,
		"height", meta.FrameHeight,
		"entries", meta.Count,
		"cb_scale", meta.CbScale,
		"cr_scale", meta.CrScale,
	)
}
