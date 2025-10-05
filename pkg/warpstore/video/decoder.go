package video

import "context"

// DecodeFunc retrieves Cb/Cr residual pairs for the provided vector IDs.
type DecodeFunc func(ctx context.Context, ids []int) (map[int][2]float32, error)

// Decoder abstracts the residual decoding mechanism (CPU/GPU).
type Decoder interface {
	Mode() string
	Decode(ctx context.Context, ids []int) (map[int][2]float32, error)
}

// Options describe the available decoding strategies for a store instance.
type Options struct {
	ForceCPU   bool
	Preferred  string
	CPUDecode  DecodeFunc
	GPUDecodes map[string]DecodeFunc // keyed by backend label (e.g. "cuda", "vulkan")
}

// Select returns the best decoder based on the provided options.
func Select(opts Options) Decoder {
	if opts.CPUDecode == nil {
		return noopDecoder{}
	}
	if opts.ForceCPU || len(opts.GPUDecodes) == 0 {
		return newDecoder("cpu", opts.CPUDecode)
	}
	preferred := opts.Preferred
	if preferred != "" {
		if decode, ok := opts.GPUDecodes[preferred]; ok {
			return newDecoder(preferred, decode)
		}
	}
	// Fallback to first GPU option
	for mode, decode := range opts.GPUDecodes {
		return newDecoder(mode, decode)
	}
	return newDecoder("cpu", opts.CPUDecode)
}

type noopDecoder struct{}

func (noopDecoder) Mode() string { return "" }
func (noopDecoder) Decode(context.Context, []int) (map[int][2]float32, error) {
	return nil, nil
}
