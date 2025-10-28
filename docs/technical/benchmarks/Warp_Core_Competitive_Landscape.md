*A swift hummingbird spies new flights in the distance.*

This page expands our market intelligence around video-compressed
embeddings and √N retrieval trees. It distils recent research into a
single snapshot so we can plan our own wingspan.

# # 1  Technological Background

  -----------------------------------------------------------------------
  Solution                Status                  Relevance
  ----------------------- ----------------------- -----------------------
  **Memvid** -- store     Open-source PoC         Core precursor to our
  1536‑D embeddings in                            MP4 approach
  YUV MP4                                         

  **Weaviate PQ**         Production              Only static PQ, no
                                                  video or GPU decode

  **Pinecone              Production              Hybrid search, lacks
  Sparse‑Dense**                                  YCbCr split

  **Milvus OPQ**          Production              Flat ANN, on-disk OPQ

  **Qdrant ScalarQuant**  Dev note                Bit-packed scalar
                                                  quantisation
  -----------------------------------------------------------------------

GPU decode via **nvJPEG** and **cuFFT** keeps latency under 3 ms per
batch. Neo4j and other GraphRAG projects integrate graphs but no video
compression. Theory like Williams' √N simulation hints at our context
tree strategy.

# # 2  Competitive Matrix

  Feature               Memvid   PQ/OPQ DBs   Warp-core
  --------------------- -------- ------------ -----------
  Video-based storage   ✓        ✗            ✓
  YCbCr split           ✗        ✗            ✓
  GPU decode            ✗        ✗            ✓
  √N context tree       ✗        ✗            ✓
  Energy metrics        ✗        ✗            ✓

# # 3  Takeaway

No public project unifies video-compressed embeddings with a √N context
tree and power-aware GPU decode. This leaves Warp‑core in a unique
position---provided we move quickly and document the advantage.
