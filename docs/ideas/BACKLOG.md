---
title: "Fluxibri Technical Backlog & Ideas"
summary: "Extracted concepts from archive analysis - implementation-ready ideas for the stack"
updated: 2026-03-08
---

# Technical Backlog & Ideas

> **Source:** Systematic archive analysis (2026-03-08)  
> **Purpose:** Preserve valuable technical concepts from deprecated implementations

---

## 🔋 Energy & Resource Management

### Adaptive Resource Quotas (Issue 3337)

**Source:** `docs/7_archive/2026-01-26-ADAPTIVE_RESOURCES_QUOTAS_CONCEPT.md`

**Concept:** Dynamic Kubernetes ResourceQuotas based on cluster energy mode (Eco/Balanced/Performance).

**Problem:**
- Static ResourceQuotas don't account for energy mode transitions
- Underutilization in Performance mode, power budget exceedance in Eco mode
- Batch jobs (e.g., Montage-AI) need adaptive resource allocation

**Implementation Approach:**
1. **Quota Templates:** Define mode-specific resource tiers per namespace
   ```yaml
   # Example for montage-ai namespace
   Eco:        2 CPUs,  4Gi, 1 GPU
   Balanced:   8 CPUs, 16Gi, 2 GPUs
   Performance: 32 CPUs, 64Gi, 8 GPUs
   ```

2. **Controller Extension:** Extend `cmd/energy-scheduler/main.go`
   - Add K8s client for quota management
   - Implement `ApplyAdaptiveQuotas(mode string)`
   - Trigger on steering decision (via Kepler metrics)

3. **Namespace Tagging:** Label namespaces for adaptive behavior
   ```yaml
   fluxibri.ai/adaptive-quota: "true"
   ```

**Priority:** High  
**Effort:** 8-12 hours (Phase 1-3)  
**Dependencies:** energy-scheduler (deployed ✅)

---

### Energy-Aware Orchestration Endpoint

**Source:** `docs/7_archive/deprecated_architecture/ENERGY_ORCHESTRATION_COMPLETE.md`

**Concept:** Single OpenAI-compatible endpoint with integrated energy signal processing.

**Architecture:**
```
Energy Signals (Solar/Battery/Price)
         ↓
  Single Endpoint (api_server:8100)
    ├─ Energy Signal Receiver (HTTP Headers + Env)
    ├─ Optimization Engine (Heuristics + Forecasting)
    └─ Intelligent Orchestrator (Query + Energy + Hardware)
         ↓
  llama-box Stack (Eco/Performance/Distributed)
```

**Key Features:**
- Energy signal ingestion (PV battery, spot prices, hardware status)
- Heuristic-based tier selection
- Forecasting integration (predict power availability)
- OpenAI-compatible API (drop-in replacement)

**Status:** Partially implemented (energy-scheduler exists, endpoint integration missing)

**Next Steps:**
1. Define energy signal HTTP header schema
2. Integrate forecasting model (solar production prediction)
3. Extend Orchestrator gRPC API with energy context
4. Add energy-aware tier selection logic

**Priority:** Medium  
**Effort:** 20-30 hours

---

## 🖥️ Hardware Optimization

### Node-Specific Tuning Profiles

**Source:** `docs/7_archive/NODE_HARMONIZATION_RESEARCH_2026-01-26.md`

**Concept:** Per-node optimization strategies for heterogeneous cluster hardware.

**Implementation Matrix:**

| Node Type | Optimization Target | Key Settings |
|-----------|---------------------|--------------|
| **Raspberry Pi 5** | CPU throughput, I/O | Overclock to 2.8 GHz, PCIe Gen 3, active cooling at 55°C |
| **Snapdragon X Elite** | Sustained ARM64 perf | P-state governor=performance, minimize core switching |
| **NVIDIA Jetson** | Stable GPU clocks | nvpmodel -m 0, jetson_clocks on boot, disable zram |
| **AMD 7800X3D** | Ultra-low latency | PBO enabled, governor=performance, 4GB Hugepages, IRQ binding |

**Implementation Approach:**
1. Create Ansible playbook for node-specific tuning
2. Deploy as DaemonSet with node-selector labels
3. Monitor thermal/power impact via Kepler
4. Document baseline performance improvements

**Priority:** Medium  
**Effort:** 12-16 hours  
**Dependencies:** Existing host-baseline DaemonSet (deployed ✅)

---

### Hybrid Laptop Workflow

**Source:** `docs/7_archive/claude-consolidation-2026-01-27/HYBRID_LAPTOP_WORKFLOW.md`

**Concept:** Developer laptop switching between "Cluster Worker" and "Local Master" modes.

**Use Case:**
- **At home/office:** Laptop joins K3s cluster as worker node (contribute GPU/RAM)
- **On the road:** Laptop runs standalone Fluxibri stack (local development)

**Implementation:**
```bash
# Mode A: Cluster Worker (Connected)
sudo systemctl start k3s-agent
# → Laptop appears in `kubectl get nodes`
# → Runs llama-box-worker pods via cluster scheduler

# Mode B: Local Master (Disconnected)
sudo systemctl stop k3s-agent
./scripts/ops/start-local-llm.sh
# → Docker Compose stack (llama-box, open-webui, litellm)
# → Standalone development island
```

**Status:** Script stubs exist, full automation missing

**Next Steps:**
1. Create `make laptop-cluster` / `make laptop-local` targets
2. Handle port conflicts (8080, 4000) gracefully
3. Auto-detect network connectivity (is control-plane reachable?)
4. Document GPU device plugin behavior (Adreno) in both modes

**Priority:** Low  
**Effort:** 4-6 hours

---

## 🔧 Service Lifecycle & Reliability

### Graceful Shutdown Pattern

**Source:** `docs/7_archive/legacy_memory_docs_2026-03-05/Latent_Reasoner_Graceful_Shutdown_Implementation.md`

**Concept:** Standard pattern for graceful shutdown in Go gRPC services.

**Problem:**
- Services block on `server.Serve()` without signal handling
- SIGTERM/SIGINT ignored → requires `kill -9`
- In-flight RPC aborts, resource leaks (unclosed gRPC clients)

**Solution Template:**
```go
// 1. Signal context
ctx, stop := signal.NotifyContext(context.Background(), 
    os.Interrupt, syscall.SIGTERM)
defer stop()

// 2. Graceful server shutdown
go func() {
    <-ctx.Done()
    logger.Info("Shutdown signal received, draining...")
    
    server.GracefulStop() // Wait for in-flight RPCs (max 30s)
    
    // Close external connections
    if retrieverClient != nil {
        retrieverClient.Close()
    }
}()

// 3. Serve
if err := server.Serve(listener); err != nil {
    logger.Fatalf("Failed to serve: %v", err)
}
```

**Apply To:**
- `cmd/orchestrator/main.go` ✅ (check if implemented)
- `cmd/energy-scheduler/main.go` ✅ (check if implemented)
- `cmd/api_server/main.go` (new service)
- Any future gRPC services

**Priority:** High (Production readiness)  
**Effort:** 2-4 hours (audit + fix remaining services)

---

## 📊 Performance Baselines

### Cluster Benchmark Data (2026-01-26)

**Source:** `docs/7_archive/benchmarks/benchmark_report_final_2026-03-07.md`

**Purpose:** Historical performance baseline for comparison after optimizations.

**Key Metrics:**

| Metric | Value | Notes |
|--------|-------|-------|
| **Inference TTFT (Eco)** | 0.095s | Qwen 0.5B CPU |
| **Inference TPS (Eco)** | 26.83 tok/s | Low-power tier |
| **Inference TTFT (Performance)** | 0.153s | Qwen 2B-VL GPU |
| **Inference TPS (Performance)** | 4.54 tok/s | Vision model overhead |
| **Node Thermal (codeai-worker-amd64)** | 74°C | Thermal throttling risk |
| **Network Bandwidth (raspillm↔pi-worker)** | 941 Mbps | Excellent LAN connectivity |
| **Disk IOPS (NVMe nodes)** | 4500-15700 R/W | NVMe vs SD card (300) huge gap |

**Action Items:**
1. Re-run post-harmonization (2026-03-08) for delta comparison
2. Monitor `codeai-worker-amd64` thermal mitigation (workload moved to esprimo ✅)
3. Investigate Performance tier TPS regression (expected ~15-20 tok/s for 2B model)

**Priority:** Low (monitoring)  
**Effort:** 1-2 hours (re-run benchmark script)

---

## 🗑️ Implementation Status

- [ ] Adaptive Resource Quotas (Issue 3337)
- [ ] Energy Orchestration Endpoint Integration
- [ ] Node-Specific Tuning Playbook
- [ ] Hybrid Laptop Workflow Automation
- [ ] Graceful Shutdown Audit (all services)
- [ ] Benchmark Re-run (2026-03-08)

---

## 📝 Notes

**Archive Cleanup:**
- This backlog was extracted during systematic archive cleanup (2026-03-08)
- Original sources remain in `docs/7_archive/` for historical reference
- Obsolete implementations (Exo, deprecated features) deleted separately

**Maintenance:**
- Update status checkboxes as items are implemented
- Archive completed items to `docs/7_archive/implemented/` with date suffix
- Link to GitHub Issues where applicable

