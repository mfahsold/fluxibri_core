package video

import (
	"context"
)

type simpleDecoder struct {
	mode   string
	decode DecodeFunc
}

func newDecoder(mode string, fn DecodeFunc) Decoder {
	return simpleDecoder{mode: mode, decode: fn}
}

func (d simpleDecoder) Mode() string { return d.mode }

func (d simpleDecoder) Decode(ctx context.Context, ids []int) (map[int][2]float32, error) {
	if d.decode == nil {
		return nil, nil
	}
	return d.decode(ctx, ids)
}
