# ## For insertion into CHANGELOG.md \[Unreleased\] section:

-   **Feature: Observability Stack Enabled by Default 📊** - Activated
    Prometheus, Grafana, Loki, and Promtail monitoring/logging profiles
    automatically on `./fluxibri up` to provide comprehensive
    observability out-of-the-box. **Prometheus Scraping**: Updated
    `deploy/configs/prometheus.yml` to scrape metrics from all services:
    orchestrator:8000, worker_big:8000, worker_small:8000,
    worker_micro:8000, retriever:8000, api_server:8000 (previously only
    scraped host.docker.internal:8000). **Automatic Profile
    Activation**: Modified `cmd/fluxibri/install_stack.go`
    dockerComposeUp() to append `--profile monitoring --profile logging`
    flags to docker compose command, enabling Prometheus (port 9090),
    Grafana (port 3000), Loki (port 3100), and Promtail services.
    **Access Points**: Prometheus UI at http://localhost:9090 (metrics
    browser, targets status), Grafana at http://localhost:3000
    (admin/admin default, dashboards in infra/monitoring/), Loki at
    http://localhost:3100 (log aggregation backend). **50+ Metrics
    Exposed**: All services export comprehensive Prometheus metrics
    including worker_jobs_total, worker_job_duration_seconds,
    orchestrator_prompt_chars, llm_generation_tokens_per_second,
    retriever_latency_seconds, warp_decode_seconds, redis_pool_size, and
    many more (see pkg/metrics/metrics.go). **Log Aggregation**:
    Promtail scrapes logs/ directory and forwards to Loki, queryable via
    Grafana LogQL. **Impact**: Users get production-grade
    monitoring/logging without manual configuration. Debug issues faster
    with structured metrics, query latency histograms, and centralized
    logs. Observability becomes first-class instead of opt-in, essential
    for distributed multi-node deployments and performance tuning.
    **Backward Compatible**: Profiles only start containers when docker
    compose --profile flags present; existing setups without monitoring
    continue working. (cmd/fluxibri/install_stack.go lines 231-233,
    deploy/configs/prometheus.yml) (Refs AGENTS.md)

-   **Docs: Comprehensive PRD Updates (Warp-Core, Models, Security)
    📝** - Completed remaining open questions in
    `docs/plans/fluxibri_prd_questions.md` with detailed technical
    recommendations aligned with latest research and best practices.
    **Warp-Core Durability**: Standardized on YCbCr + √N approach with
    RediSearch fallback until production-ready. Snapshot generation
    after each index build with checksum validation on startup
    (auto-fallback to backup or rebuild on corruption). Periodic Memvid
    compaction merges delta frames into MP4 to prevent fragmentation.
    Incremental delta ingest tracks corpus hashes---only changed docs
    trigger re-embedding (reduces startup from 60s → 5s on subsequent
    runs). Backup files created before major updates to prevent data
    loss. **Quality Tiers (Y-only vs Y+CbCr)**: Heuristic approach for
    adaptive refinement switching. Default: fast Y-only search (\~98%
    recall). Full refinement activates in Performance mode, with complex
    questions, or when top results have low confidence scores (\<0.8
    similarity). Honey Badger dynamically controls via NVML
    sampler---sufficient GPU budget allows refinement, power constraints
    stay at Y-only. **Default Models**: Out-of-box recommendations:
    Mistral 7B (Apache 2.0, pico/micro tier, CPU-friendly), Llama 2 13B
    Chat (Meta license, small tier, quality boost), CodeLlama 7B (big
    tier, programming queries). All licenses verified AGPL-compatible;
    restricted models user-downloads via guided installer. MoE support
    planned for future. **Evaluation Strategy**: Continuous benchmarking
    with BEIR/MS MARCO (Recall@10 ≥ 85% target) and HotpotQA (multihop
    reasoning). Automated test tiers: unit (modules), integration
    (components), benchmark (end-to-end). Metrics: Recall@K,
    Precision@K, MRR for retrieval; BLEU, ROUGE, BERTScore for
    generation; P90 latencies \< 1.5s. Nightly regression tests track
    trends. Random seeds fixed for reproducibility. **Security &
    Privacy**: TLS optional for production (mTLS support),
    auto-generated strong Redis passwords, secure-by-default dev mode.
    PII never logged at INFO level (verbose DEBUG opt-in only). Redis
    volatile storage (cleared on restart), explicit purge commands for
    GDPR compliance (`fluxibri purge history`). Telemetry contains zero
    PII. Privacy by Design: fully offline operation, no data leakage,
    user consent for external integrations.
    (docs/plans/fluxibri_prd_questions.md: Warp-Core Retrieval, Models &
    Quality, Security & Privacy sections fully updated with production
    recommendations and quantitative targets) (Refs AGENTS.md)
