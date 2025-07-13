package lora

// MetaMix merges the base model weights with one or more LoRA adapters.
// The adapters are first mixed using the provided weights and then added
// element-wise to the base slice. Missing values are ignored.
func MetaMix(base Adapter, adapters []Adapter, weights []float32) Adapter {
	out := make(Adapter, len(base))
	copy(out, base)
	if len(adapters) == 0 {
		return out
	}
	mix := MixAdapters(adapters, weights)
	if len(mix) > len(out) {
		tmp := make(Adapter, len(mix))
		copy(tmp, out)
		out = tmp
	}
	for i := range mix {
		out[i] += mix[i]
	}
	return out
}
