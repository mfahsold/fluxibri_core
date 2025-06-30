---
title: ONNX Pipeline Plan
summary: Steps to turn the ONNX backend into a full prompt-to-answer implementation.
updated: 2026-07-30
---

# ONNX Pipeline Plan

A hummingbird chirps with meaning when every token flows in tune.

This concept sketches the work required to run Phi-3 or similar models through ONNX Runtime and generate real answers.

## Pseudocode outline

```go
func initSession(path string, threads int) (*ort.DynamicAdvancedSession, error) {
    if err := ort.InitializeEnvironment(); err != nil { return nil, err }
    opts, _ := ort.NewSessionOptions()
    opts.SetIntraOpNumThreads(threads)
    return ort.NewDynamicAdvancedSession(path,
        []string{"input_ids", "attention_mask"},
        []string{"logits"}, opts)
}

// tokenize will rely on the official tokenizer.json once bundled with the model.
func tokenize(text string) []int64 {
    return enc.Encode(text) // pseudocode for whichever tokenizer library we adopt
}

func generate(sess *ort.DynamicAdvancedSession, prompt string, max int) (string, error) {
    ids := tokenize(prompt)
    past := initPast(len(sess.InputNames)-2) // allocate past_key_values tensors
    var out strings.Builder
    for i := 0; i < max; i++ {
        logits := forward(sess, ids, past)
        id := sampleGreedy(logits)
        word := decode(id)
        out.WriteString(word)
        ids = []int64{id}
        updatePast(past, logits)
    }
    return out.String(), nil
}
```

## Installation notes

Follow the [official ONNX Runtime installation guide](https://onnxruntime.ai/docs/install/#cccwinml-installs)
to install the native library. The helper script `scripts/setup_onnxruntime.sh`
uses these instructions as a baseline and falls back to a Python wheel when no
system package is available. Source `scripts/onnx_env.sh` after installation so
`LD_LIBRARY_PATH` points at the runtime.

## Next steps

1. **Tokenizer integration** – evaluate a Go port or CGO binding to decode and encode tokens for Phi‑3.
2. **Sampling strategy** – start with greedy decoding, then add nucleus or top‑k sampling.
3. **Past key reuse** – keep `past_key_values` between iterations to speed up generation.
4. **Add tests** – extend `onnx_generate_test.go` with realistic prompts and verify deterministic output.
5. **Update docs** – adjust Quickstart and Troubleshooting once the ONNX backend returns real text.

## Takeaway

With a proper tokenizer and decoding loop, the ONNX backend lets Fluxibri answer questions on lightweight hardware without echoing the prompt back.
