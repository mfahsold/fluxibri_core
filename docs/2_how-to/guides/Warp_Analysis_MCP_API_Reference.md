---
title: "Warp-Core Analysis MCP - API Reference"
updated: 2026-01-09
---

# Warp-Core Analysis MCP - API Reference

# # Overview

The Warp-Core Analysis MCP provides a comprehensive gRPC-based API for
analyzing Warp-Core vector store implementations. The service exposes
**8 tools** across three categories:

1.  **Static Tools (1-3)**: Offline analysis of roadmap, energy, and
    competition
2.  **Live Tools (4-6)**: Query live Warp-Core instances for metrics
3.  **Hybrid Tools (7-8)**: Combine static patterns with live metrics

------------------------------------------------------------------------

# # Service Definition

``` protobuf
service Analysis {
  // Static tools (1-3): Offline analysis
  rpc AnalyzeImplementationRoadmap(RoadmapRequest) returns (RoadmapResponse);
  rpc ValidateEnergyModel(EnergyValidationRequest) returns (EnergyValidationResponse);
  rpc CompetitiveAnalysis(CompetitiveAnalysisRequest) returns (CompetitiveAnalysisResponse);

  // Live tools (4-6): Query Warp-Core instance
  rpc QueryVectorStore(QueryVectorStoreRequest) returns (QueryVectorStoreResponse);
  rpc EmbedDocuments(EmbedDocumentsRequest) returns (EmbedDocumentsResponse);
  rpc InspectStoreMetrics(InspectStoreMetricsRequest) returns (InspectStoreMetricsResponse);

  // Hybrid tools (7-8): Combine static + live
  rpc OptimizeRetrievalPipeline(OptimizeRetrievalRequest) returns (OptimizeRetrievalResponse);
  rpc ValidateContextQuality(ValidateContextRequest) returns (ValidateContextResponse);
}
```

------------------------------------------------------------------------

# # Tool 1: AnalyzeImplementationRoadmap

**Category**: Static Analysis **Purpose**: Analyze Warp-Core
implementation tasks, status, and effort estimates **Latency**: \<500ms
(local analysis)

# ## Request

``` protobuf
message RoadmapRequest {
  repeated string filter = 1;           // ["pending", "in_progress", "completed"]
  bool include_metrics = 2;             // Compute aggregate metrics
  bool estimate_effort = 3;             // Include effort estimates
  bool include_dependencies = 4;        // Include task dependencies
}
```

# ## Response

``` protobuf
message RoadmapResponse {
  repeated RoadmapTask tasks = 1;
  RoadmapMetrics metrics = 2;
  string analysis_date = 3;
  string data_source = 4;               // "git_history" | "codebase" | "combined"
}

message RoadmapTask {
  string id = 1;
  string title = 2;
  string description = 3;
  string status = 4;                    // "pending", "in_progress", "completed"
  float completion_percent = 5;
  int32 estimated_days = 6;
  repeated string dependencies = 7;
  string risk_level = 8;                // "low", "medium", "high"
  string risk_notes = 9;
}

message RoadmapMetrics {
  float overall_completion_percent = 1;
  int32 total_tasks = 2;
  int32 completed_tasks = 3;
  int32 in_progress_tasks = 4;
  int32 pending_tasks = 5;
  int32 total_estimated_days = 6;
  int32 days_completed = 7;
}
```

# ## Example

``` bash
grpcurl -plaintext -d '{
  "filter": ["pending"],
  "include_metrics": true
}' localhost:9095 warpanalysis.Analysis/AnalyzeImplementationRoadmap
```

------------------------------------------------------------------------

# # Tool 2: ValidateEnergyModel

**Category**: Static Analysis **Purpose**: Validate energy cost
assumptions per hardware profile **Latency**: \<1s (with Prometheus),
\<500ms (without)

# ## Request

``` protobuf
message EnergyValidationRequest {
  string hardware_profile = 1;          // "arm64", "x86", "gpu"
  int32 test_vectors = 2;               // Default: 10000
  map<string, double> assumed_costs = 3; // e.g. "gpu_decode_uj": 10.0
  bool validate_against_telemetry = 4;  // Query Prometheus
  string prometheus_url = 5;            // e.g. "http://prometheus:9090"
}
```

# ## Response

``` protobuf
message EnergyValidationResponse {
  repeated EnergyMeasurement measurements = 1;
  EnergyBreakdown breakdown = 2;
  double confidence_interval_lower = 3;
  double confidence_interval_upper = 4;
  repeated string calibration_recommendations = 5;
  bool all_assumptions_valid = 6;
  string validation_date = 7;
}

message EnergyBreakdown {
  double gpu_decode_energy = 1;         // µJ
  double cpu_refinement_energy = 2;     // µJ
  double memory_access_energy = 3;      // µJ
  double total_energy = 4;              // µJ
}
```

# ## Key Claims

-   **GPU Decode Elimination**: 100% via Product Quantization (PQ)
-   **Memory Compression**: 128× (10MB → 79KB)
-   **Total Energy Reduction**: 4,760× (30.7 mJ → 0.006 mJ)
-   **Confidence**: ±10% with telemetry, ±30% without

# ## Example

``` bash
grpcurl -plaintext -d '{
  "hardware_profile": "arm64",
  "test_vectors": 10000,
  "validate_against_telemetry": false
}' localhost:9095 warpanalysis.Analysis/ValidateEnergyModel
```

------------------------------------------------------------------------

# # Tool 3: CompetitiveAnalysis

**Category**: Static Analysis **Purpose**: Analyze Warp-Core positioning
vs competitors **Latency**: \<200ms (static data)

# ## Request

``` protobuf
message CompetitiveAnalysisRequest {
  string analysis_type = 1;             // "compare_qps" | "compare_memory" | "compare_market_fit" | "full"
  repeated string competitors = 2;      // ["faiss", "scann", "hnsw", "diskann"]
  bool include_details = 3;             // Include detailed specs
}
```

# ## Response

``` protobuf
message CompetitiveAnalysisResponse {
  ComparisonMatrix comparison = 1;
  repeated MarketFitAnalysis market_fit = 2;
  repeated string key_findings = 3;
  string analysis_date = 4;
}

message ComparisonMatrix {
  repeated CompetitorSpec specs = 1;
  repeated string metric_names = 2;
  map<string, string> warp_core_position = 3; // e.g. "qps": "moderate", "memory": "excellent"
}

message MarketFitAnalysis {
  string use_case = 1;                  // "edge", "cloud", "mobile", "embedded"
  map<string, float> competitor_scores = 2;
  float warp_core_score = 3;
  repeated string reasoning = 4;
}
```

# ## Competitors (7 Total)

  Name        QPS    Memory    Compression   Energy Focus   Best For
  ----------- ------ --------- ------------- -------------- ------------------
  Warp-Core   8.4k   500MB     50×           YES            Edge AI, Mobile
  FAISS       50k    7500MB    1×            No             General search
  ScaNN       100k   6000MB    8×            No             High-performance
  HNSW        10k    12000MB   1×            No             Dynamic updates
  DiskANN     5k     2000MB    5×            No             Hybrid storage
  Milvus      30k    8000MB    4×            No             Enterprise
  Weaviate    20k    6000MB    2×            No             Semantic search

# ## Example

``` bash
grpcurl -plaintext -d '{
  "analysis_type": "full",
  "competitors": ["faiss", "scann"],
  "include_details": true
}' localhost:9095 warpanalysis.Analysis/CompetitiveAnalysis
```

------------------------------------------------------------------------

# # Tool 4: QueryVectorStore

**Category**: Live Query **Purpose**: Query a live Warp-Core vector
store instance **Latency**: 5-50ms (network + query)

# ## Request

``` protobuf
message QueryVectorStoreRequest {
  string instance_addr = 1;             // "/path/to/store" or "host:port"
  repeated float query_vector = 2;      // Query embedding (float32)
  int32 k = 3;                          // Top-k results
  bool include_distances = 4;           // Return distance scores
  string refinement_mode = 5;           // "y_only", "pq", "avq", "exact"
}
```

# ## Response

``` protobuf
message QueryVectorStoreResponse {
  repeated VectorResult results = 1;
  int32 total_candidates_examined = 2;
  double query_latency_ms = 3;
  string status = 4;                    // "success", "partial", "failed"
  string error_message = 5;
}

message VectorResult {
  int32 id = 1;
  float score = 2;                      // Cosine similarity [0, 1]
  float distance = 3;                   // Raw distance metric
  string metadata = 4;
}
```

# ## Error Handling

-   `instance_addr` not found: Returns error
-   Empty query_vector: Returns error
-   k \<= 0: Returns error
-   Query timeout (default 5s): Returns error with timeout message

# ## Example

``` bash
grpcurl -plaintext -d '{
  "instance_addr": "/data/warp.store",
  "query_vector": [0.1, 0.2, 0.3],
  "k": 10,
  "refinement_mode": "pq"
}' localhost:9095 warpanalysis.Analysis/QueryVectorStore
```

------------------------------------------------------------------------

# # Tool 5: EmbedDocuments

**Category**: Live Embedding **Purpose**: Vectorize text documents using
embedding service **Latency**: \<100ms per document (cached), \<1s first
embedding

# ## Request

``` protobuf
message EmbedDocumentsRequest {
  repeated string texts = 1;            // Documents to vectorize (max 10000)
  string model = 2;                     // "default", "minilm", etc
  bool normalize = 3;                   // L2 normalization
  string instance_addr = 4;             // Embedding service address
}
```

# ## Response

``` protobuf
message EmbedDocumentsResponse {
  repeated EmbeddingVector embeddings = 1;
  int32 total_tokens_used = 2;
  double total_latency_ms = 3;
  string model_used = 4;
  int32 embedding_dimension = 5;
}

message EmbeddingVector {
  repeated float values = 1;            // Float32 embedding
  int32 tokens_used = 2;
  string text_hash = 3;                 // SHA256 hash for caching
}
```

# ## Caching

-   **Cache Key**: SHA256(text)
-   **TTL**: 15 minutes
-   **Max Size**: 10,000 entries with LRU eviction
-   **Hit Latency**: \<1ms

# ## Token Counting

-   **Heuristic**: words / 0.75 (standard English tokenizer ratio)
-   **Example**: 10 words ≈ 13 tokens

# ## Example

``` bash
grpcurl -plaintext -d '{
  "texts": ["hello world", "test document"],
  "model": "default",
  "normalize": true
}' localhost:9095 warpanalysis.Analysis/EmbedDocuments
```

------------------------------------------------------------------------

# # Tool 6: InspectStoreMetrics

**Category**: Live Metrics **Purpose**: Fetch health metrics from live
Warp-Core instance **Latency**: \<100ms (lightweight inspection)

# ## Request

``` protobuf
message InspectStoreMetricsRequest {
  string instance_addr = 1;             // Path to store metadata
  bool include_breakdown = 2;           // Include cluster stats
  bool include_cluster_info = 3;        // Include per-cluster metrics
}
```

# ## Response

``` protobuf
message InspectStoreMetricsResponse {
  StoreMetrics metrics = 1;
  double query_latency_ms = 2;
  string status = 3;                    // "healthy", "degraded", "unhealthy"
  repeated string warnings = 4;
}

message StoreMetrics {
  int64 total_vectors = 1;
  int32 memory_used_mb = 2;
  float compression_ratio = 3;
  int32 index_size_mb = 4;
  float recent_qps = 5;
  float avg_recall_at_10 = 6;
  float energy_per_query_uj = 7;
  string storage_backend = 8;           // "memory", "memvid", "hybrid"
  int64 last_rebuild_time = 9;
  int32 active_queries = 10;
  float avg_query_latency_ms = 11;
  repeated ClusterInfo cluster_breakdown = 12;
}

message ClusterInfo {
  int32 cluster_id = 1;
  int32 vector_count = 2;
  float avg_distance_to_centroid = 3;
  float cluster_utilization_pct = 4;
}
```

# ## Health Status

-   **healthy**: Store operational, good metrics
-   **degraded**: Some warnings, degraded performance
-   **unhealthy**: Store empty or critical issues

# ## Example

``` bash
grpcurl -plaintext -d '{
  "instance_addr": "/data/warp.store",
  "include_breakdown": true
}' localhost:9095 warpanalysis.Analysis/InspectStoreMetrics
```

------------------------------------------------------------------------

# # Tool 7: OptimizeRetrievalPipeline

**Category**: Hybrid Analysis **Purpose**: Recommend parameters to
optimize for latency, energy, or recall **Latency**: \<2s (combines
static + live)

# ## Request

``` protobuf
message OptimizeRetrievalRequest {
  string instance_addr = 1;             // Live store for metrics
  string constraint = 2;                // "latency", "energy", "recall"
  float target = 3;                     // Target value (e.g., 50.0 for ms)
  int32 sample_size = 4;                // Benchmark sample size (default 100)
}
```

# ## Response

``` protobuf
message OptimizeRetrievalResponse {
  StoreMetrics current_performance = 1;
  repeated OptimizationRecommendation recommendations = 2;
  EstimatedImpact aggregate_impact = 3;
  string strategy = 4;                  // "aggressive", "balanced", "conservative"
  string analysis_date = 5;
}

message OptimizationRecommendation {
  string parameter = 1;                 // "nprobe", "gpu_threshold", "compression_mode"
  string current_value = 2;
  string recommended_value = 3;
  string rationale = 4;
  EstimatedImpact estimated_impact = 5;
  float confidence_score = 6;           // [0, 1]
}

message EstimatedImpact {
  float recall_delta = 1;               // Expected change
  float energy_delta_uj = 2;
  float qps_delta = 3;
  float latency_delta_ms = 4;
}
```

# ## Optimization Strategies

**Aggressive**: Large impact changes (\>15ms latency improvement,
\>0.05µJ energy reduction) **Balanced**: Trade-off optimizations (\<3%
recall loss) **Conservative**: Minimal recalls loss, smaller
improvements

# ## Recommendation Parameters

  Parameter          Values              Impact
  ------------------ ------------------- --------------------------
  nprobe             8, 16, 32, 64       Latency/recall trade-off
  gpu_threshold      0.5-1.0             Energy vs latency
  compression_mode   pq, pq_avq, avq     Quality vs speed
  gpu_refine         enabled, disabled   Energy vs latency

# ## Example

``` bash
grpcurl -plaintext -d '{
  "instance_addr": "/data/warp.store",
  "constraint": "latency",
  "target": 50.0
}' localhost:9095 warpanalysis.Analysis/OptimizeRetrievalPipeline
```

------------------------------------------------------------------------

# # Tool 8: ValidateContextQuality

**Category**: Hybrid Analysis **Purpose**: Validate search quality
against gold-standard documents **Latency**: \<5s (5-10 sample queries)

# ## Request

``` protobuf
message ValidateContextRequest {
  string instance_addr = 1;             // Live store
  repeated string sample_queries = 2;   // Test queries (5-10 recommended)
  repeated string gold_standard_docs = 3; // Expected top results
  bool include_detailed_analysis = 4;
}
```

# ## Response

``` protobuf
message ValidateContextResponse {
  QueryQualityMetrics metrics = 1;
  float overall_quality_score = 2;      // [0, 1], 0.7+ is good
  repeated QualityIssue issues = 3;
  string index_freshness = 4;           // "X days old"
  string recommendation = 5;            // "ready", "needs_refresh", "needs_rebuild"
  string analysis_date = 6;
}

message QueryQualityMetrics {
  float recall_at_1 = 1;
  float recall_at_5 = 2;
  float recall_at_10 = 3;
  float ndcg_at_10 = 4;                 // Normalized DCG
  float mrr = 5;                        // Mean Reciprocal Rank
  float map = 6;                        // Mean Average Precision
  int32 missing_gold_documents = 7;
  int32 duplicate_documents_found = 8;
  float avg_position_of_gold = 9;
}

message QualityIssue {
  string issue_type = 1;                // "low_recall", "duplicates", "stale", "skew"
  int32 severity = 2;                   // [1, 5] (5 = critical)
  string description = 3;
  repeated string affected_queries = 4;
  string recommendation = 5;
}
```

# ## Quality Benchmarks

  Metric          Good     Acceptable   Poor
  --------------- -------- ------------ -------
  Recall@10       \>0.85   0.7-0.85     \<0.7
  NDCG@10         \>0.9    0.7-0.9      \<0.7
  MRR             \>0.8    0.5-0.8      \<0.5
  Overall Score   \>0.8    0.7-0.8      \<0.7

# ## Recommendations

-   **ready**: Quality \> 0.8, no critical issues
-   **needs_refresh**: Quality 0.7-0.8, moderate issues
-   **needs_rebuild**: Quality \< 0.7, critical issues detected

# ## Example

``` bash
grpcurl -plaintext -d '{
  "instance_addr": "/data/warp.store",
  "sample_queries": ["query1", "query2", "query3"],
  "gold_standard_docs": ["doc_0", "doc_1"],
  "include_detailed_analysis": true
}' localhost:9095 warpanalysis.Analysis/ValidateContextQuality
```

------------------------------------------------------------------------

# # Error Handling

# ## Common Errors

  ---------------------------------------------------------------------------
  Error                   Cause               Resolution
  ----------------------- ------------------- -------------------------------
  `cannot be nil`         Nil request         Provide valid request message

  `cannot be empty`       Empty list          Provide at least one item

  `must be positive`      k \<= 0 or target   Use positive values
                          \<= 0               

  `cannot access store`   File not found      Verify store path

  `query timeout`         Query exceeded 5s   Increase timeout or check
                                              network

  `too many texts`        \>10000 embeddings  Use batch processing
  ---------------------------------------------------------------------------

# ## Graceful Degradation

-   Live components fail gracefully when store unavailable
-   Returns reasonable defaults with `status: "degraded"`
-   Static tools continue even if live instance down
-   Logging provides diagnostic information

------------------------------------------------------------------------

# # Performance Targets

  Operation             Target Latency
  --------------------- ----------------------------------------
  AnalyzeRoadmap        \<500ms
  ValidateEnergy        \<1s (with metrics), \<500ms (without)
  CompetitiveAnalysis   \<200ms
  QueryVectorStore      5-50ms
  EmbedDocuments        \<100ms (cached), \<1s (first)
  InspectMetrics        \<100ms
  OptimizeRetrieval     \<2s
  ValidateQuality       \<5s (5 queries)

------------------------------------------------------------------------

# # Configuration

# ## Environment Variables

``` bash
# Core
LOG_LEVEL=info
WARP_ANALYSIS_GRPC_PORT=9095

# Live Components
WARP_CORE_STORE_PATH=/data/warp.store
EMBEDDING_SERVICE_ADDR=localhost:9002

# Monitoring
PROMETHEUS_URL=http://prometheus:9090
EMBEDDING_MODEL=default
```

# ## Timeout Configuration

``` bash
# In code or via env
QUERY_TIMEOUT=5s
CONNECTION_TIMEOUT=10s
CACHE_TTL=15m
```

------------------------------------------------------------------------

# # Next Steps

1.  **Explore Examples**: See `examples/warp-analysis/` for working
    scripts
2.  **Run Tests**: `go test ./pkg/warpanalysis/...`
3.  **Deploy**: Docker Compose integration available
4.  **Monitor**: Prometheus metrics exported
5.  **Integrate**: Use with Claude/Ollama for LLM analysis
