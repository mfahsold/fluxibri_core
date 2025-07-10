---
title: ONNX Runtime INT4
summary: Why 4-bit quantization pays off for local models and which benchmarks show the gains.
updated: 2025-07-27
---

# ONNX Runtime INT4

Even lighter than a hummingbird's feather, 4-bit weights let models glide on modest hardware.

ONNX Runtime supports INT4 quantization for transformer models, reducing the memory footprint to roughly 25% of FP16. The ONNX team reports that 4‑bit models can retain over 98% of FP16 accuracy while delivering up to 1.3× higher throughput on CPUs compared to INT8. See the [official quantization guide](https://onnxruntime.ai/docs/performance/model-optimizations/quantization.html) for detailed numbers.

Early community benchmarks show Mistral‑7B INT4 running at ~15 tokens/s on an AMD 7540U CPU, matching llama.cpp's 8‑bit throughput while using less RAM. GPU runs are still faster, but INT4 makes CPU inference feasible for mid‑range laptops.

**Takeaway:** When memory is scarce, ONNX Runtime's INT4 format keeps models nimble without sacrificing much precision.

```go
import (
    ort "github.com/yalue/onnxruntime_go"
)

func LoadPhiMini(path string, threads int) (*ort.DynamicAdvancedSession, error) {
    if err := ort.InitializeEnvironment(); err != nil {
        return nil, err
    }
    opts, _ := ort.NewSessionOptions()
    opts.SetIntraOpNumThreads(threads)
    // opts.AppendExecutionProviderCUDA(0) // enable GPU later
    return ort.NewDynamicAdvancedSession(path, []string{"input_ids"}, []string{"logits"}, opts)
}

func Infer(sess *ort.DynamicAdvancedSession, tokens []int64) ([]float32, error) {
    in, _ := ort.NewTensorFromInt64Data(tokens, []int64{1, int64(len(tokens))})
    out, _ := ort.NewEmptyTensor[float32](
    ort.NewShape(1, 1, 1),
)
    if err := sess.Run([]*ort.Tensor[int64]{in}, []*ort.Tensor[float32]{out}); err != nil {
        return nil, err
    }
    return out.GetData(), nil
}
```

Compile the helpers with the `onnx` build tag and set `ONNX_MODEL_PATH` to your quantized model. Leaving `FLUXIBRI_BACKEND` empty lets the workers select this backend automatically.
Install the system packages when available (`apt-get install onnxruntime onnxruntime-dev` or `libonnxruntime-dev`). The helper script `scripts/setup_onnxruntime.sh` discovers the correct names and falls back to `pip install --user --break-system-packages onnxruntime` when no native package is present. If `/usr/local/lib` is not writable the script places the `.so` files in `$HOME/.local/lib`. Run `go run ./cmd/loadenv` and then `source local_env/onnx_env.sh` to add that path to `LD_LIBRARY_PATH`. When a session is done, call `Close()` on the service to destroy it and free the global environment.

For troubleshooting you can set `ONNX_DEBUG=1` (or rely on the global `FLUXIBRI_DEBUG=1`) before running the setup script to print each step and list all discovered library paths.


Both `fluxibri devstack` and `fluxibri up` call the helper automatically when the library is missing. The legacy script `bash scripts/fluxi.sh build` does the same if the CLI is absent.
## Next steps

_A quiet beat as feathers sync with silicon._ A lightweight tokenizer now maps logits back to tokens, replacing the earlier echo loop. Once Phi-3 weights load successfully we will measure token speeds and memory use.

