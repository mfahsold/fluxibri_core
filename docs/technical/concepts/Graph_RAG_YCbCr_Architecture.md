---
title: "Graph-RAG YCbCr MVP"
summary: MVP architecture for YCbCr-compressed embeddings with Memvid storage
updated: 2027-08-30
---
*A nimble hummingbird hovers over a vibrant mosaic of video frames.*

The MVP prototype combines PCA-driven YCbCr compression, MP4-based storage and GPU accelerated retrieval. This page outlines the architecture, key pseudocode and proposed benchmarks.

## Architecture

```mermaid
flowchart LR
    subgraph Encoding-Pipeline
        A[Source Chunks] --> B[Embeddings \u2192 PCA]
        B --> C[Y channel]
        B --> D[Residual vectors]
        D --> E[4:2:0 downsample & DCT]
        E --> F[MP4 frames]
    end

    subgraph Retrieval-Pipeline
        Q[User query] --> R[Query embedding]
        R --> G[ANN search on Y]
        G --> H[Top-K IDs]
        H --> I{Load Cb/Cr?}
        I -->|Yes| J[nvJPEG + cuFFT]
        I -->|No| K[Y only]
        J --> L[Re-rank]
        K --> L
        L --> M[LLM Answer]
    end

    subgraph LLM-Context
        CAG[CAG/MCP preload] -.-> N[Y channel KV cache]
        G -.-> O[Memgraph with Y nodes]
        N --> Dec[Decoder]
    end
```

## Pseudocode

```python
# Encode embeddings with PCA
PC1, PC2, PC3 = train_pca(E)         # principal axes
Y  = E @ PC1                         # luminance
Cb = downsample2x2((E @ PC2).reshape(H,W))
Cr = downsample2x2((E @ PC3).reshape(H,W))
Cb_dct = block_dct(Cb)
Cr_dct = block_dct(Cr)
video = encode_mp4(Y, Cb_dct, Cr_dct)

# Decode on GPU
Y_hat, Cb_hat, Cr_hat = nvjpeg_decode(frame)
Cb_res = cufft_idct(Cb_hat)
Cr_res = cufft_idct(Cr_hat)
embedding = Y_hat[:,None]*PC1 + Cb_res[:,None]*PC2 + Cr_res[:,None]*PC3
```

## Test Benchmarks
- Use open-domain QA datasets such as **NaturalQuestions** and **HotpotQA**.
- Measure **Recall@K**, **latency (P90)** and **tokens per joule** during retrieval.
- Record raw GPU power draw via NVML while decoding with nvJPEG and cuFFT.

**Takeaway:** This MVP stores compressed embeddings in a video container and rebuilds them on the GPU for rapid RAG queries. Early benchmarks will confirm how much space and energy the approach saves compared with a classic vector DB.
