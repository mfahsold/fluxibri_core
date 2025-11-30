---
title: "Heterogeneous Hardware Guide - Fluxibri's Core Strength"
summary: How to efficiently integrate mixed, used, and existing hardware into Fluxibri clusters
 updated: 2025-11-30
---

# Heterogeneous Hardware Guide

**Fluxibris Differentiator**: Efficient integration of **mixed, used, and existing hardware** into production AI clusters.

**Philosophy**: Don't buy expensive new GPUs. **Work with what you have** - Fluxibri optimizes heterogeneous setups through cascade routing, quantization, and energy-aware scheduling.

---

## 🎯 Core Concept: Mix & Match is a Feature, Not a Bug

### Why Heterogeneous Hardware?

**Economic**:
- 3x RTX 3060 (€900 gebraucht) > 1x RTX 4090 (€2k neu) für cascade setups
- Nutze vorhandene alte Gaming-PCs, Server, Workstations
- Kein Vendor Lock-in (NVIDIA + AMD + Intel mixed)

**Sustainability**:
- Reduce e-waste (repurpose old hardware)
- Energy-aware scheduler matches workloads to optimal GPUs
- Solar/battery integration (low-power GPUs bei Solar)

**Resilience**:
- Eine GPU down = System läuft weiter (andere übernehmen)
- Graceful degradation (fallback to Petals swarm)
- No single point of failure

**Flexibility**:
- Add hardware incrementally (start small, grow)
- Mix generations (RTX 2060 + 3060 + 4060)
- Mix vendors (NVIDIA + AMD for different tiers)

---

## 📊 Performance Reality: Benchmarks (2024-2025)

**Important**: These benchmarks are **facts**, not recommendations to buy expensive hardware!

### GPU Performance Comparison (vLLM, 7B FP16)

| GPU | VRAM | Tokens/Sec | Concurrent Users | Gebraucht Price | Power Draw |
|-----|------|------------|------------------|-----------------|------------|
| **T4** | 16 GB | 10 | 1-4 | €500-800 | 70W |
| **RTX 2060** | 6 GB | 8-12 | 1-2 (INT4) | €150-200 | 160W |
| **RTX 3060** | 12 GB | 15-20 | 2-3 | €250-350 | 170W |
| **RTX 3090** | 24 GB | 80-100 | 3-5 | €800-1000 | 350W |
| **RTX 4090** | 24 GB | 100-150 | 3-5 | €1800-2000 | 450W |
| **A100 40GB** | 40 GB | 55-130 | 10-30 | €8k-12k | 250W |

**Sources**: [vLLM Blog 2024](https://blog.vllm.ai/2024/09/05/perf-update.html), [TechPowerUp Used Prices](https://www.techpowerup.com/)

**Key Insight**: **Combine multiple cheap GPUs** instead of one expensive GPU!

---

## ⚡ Ready-made Grace-Blackwell Option (MSI EdgeXpert GB10, 2025)

**Was ist es?** Ein fertig integrierter Mini-PC mit NVIDIA GB10 Grace‑Blackwell Superchip, 20‑Core ARM CPU, Blackwell GPU und **128 GB Unified Memory**. Formfaktor 151 × 151 × 52 mm, 1.2 kg, 240 W Netzteil. Konzipiert als Desktop‑DGX‑Spark, QSFP‑Ports erlauben 2‑Geräte‑Stacks.

**Preisstand (30 Nov 2025)**  
- USA: ~**$3,999–4,019** je 4 TB‑Variante (CDW, AVADirect, Newegg, ExcaliberPC).  
- 1 TB‑Basismodell: **$2,999** (ExcaliberPC).  
- Duo‑Bundle (2× 4 TB): **$8,117.99** gelistet (CDW).

**Energieprofil**  
- TDP ~**240 W** pro Gerät; ein 2er‑Stack bleibt unter **500 W** unter Vollast. Das ist ~25 % niedriger als ein gebrauchter 3090 + 3060‑Stack (~670 W Peak).  
- 2.5 kW‑PV kann beide Varianten mittags vollständig speisen; Abends bleibt Netz/Batterie nötig.

**Leistung (erwartet, konservativ)**  
- LLM: Höhere Concurrency durch 128 GB Unified Memory (lange Kontexte, mehrere Sessions).  
- Diffusion: Blackwell‑Beschleuniger > RTX 3090 bei SDXL (FP8/FP4), bei niedrigerem Verbrauch.  
- QSFP‑Verbinder koppeln zwei GB10 zu einem kleinem Cluster mit geteilter Bandbreite.

**Vergleich: Gebraucht‑Stack vs. GB10 (Schnellübersicht)**  
| Kriterium | 3090 + 3060 (gebraucht) | 1× GB10 | 2× GB10 (Stack) |
|-----------|------------------------|---------|-----------------|
| CAPEX | ~€2.7–3.2k | ~$4.0k | ~$8.1k |
| Peak Power | ~670 W | ~240 W | ~480 W |
| Text Sessions | 3 (2×14B + 1×7B) | 3–4 (längere Kontexte) | 5–6 (mehr Puffer) |
| Diffusion | SDXL 20–30 s/Bild | schneller, 1 Job | 1–2 Jobs parallel |
| Ersatzteile | sehr günstig | OEM only | OEM only |
| Lautstärke/Platz | laut, groß | leise, 1.2 L | leise, 2.4 L |

**Wann empfehlen?**  
- Budget < $4k → weiter gebrauchte GPUs einsetzen.  
- Budget ~ $4k, Fokus Effizienz/Leise/Plug‑and‑Play → 1× GB10.  
- Bedarf an Redundanz + Spitzenleistung bei <500 W → 2× GB10 Stack.

**Integrationshinweise**  
- Container auf CUDA 12.8 / Blackwell‑fähige Images pinnen.  
- DGX OS vorinstalliert; KubeAI/Ollama/ComfyUI laufen als Container, QSFP‑Link für zweiten Knoten aktivieren.  
- Für PV‑Betrieb: Energy‑Aware Scheduler so konfigurieren, dass Diffusion nur bei Solar‑Fenstern >250 W freigegeben wird.

**Quellen (30 Nov 2025)**  
- CDW Einzelgerät 4 TB $4,019.99 (SKU EDGEXPERT11S)  
- CDW Duo‑Bundle $8,117.99 (EDGEXPERT01SK)  
- AVADirect Einzelgerät 4 TB $3,999 (EDGEXPERT11S)  
- ExcaliberPC 1 TB $2,999 (EDGEXPERT99SUS) und 4 TB $3,999 (EDGEXPERT11SUS)  
- Newegg 4 TB $3,999 (EDGEXPERT‑11SUS)

---

## 🧠 CPU-only Snapshot (Nov 2025)

**Wann sinnvoll?** Niedrige Concurrency (1–3 gleichzeitige Sessions), Budget‑ oder Geräuschgrenzen, bzw. wenn kein dedizierter GPU‑Slot verfügbar ist. Energie/Capex sind besser, Latenz/Throughput schlechter als mittelstarke GPUs.

- **Threadripper PRO 7995WX 96C (Workstation)** — llama.cpp (Qwen3‑8B Q8_0, CPU BLAS) liefert **≈31 tok/s** Durchschnitt in OpenBenchmarking‑Runs ([OpenBenchmarking](https://openbenchmarking.org/test/pts/llama-cpp%26eval%3D6ec440762e0ebc1af4c8a53ca2fae5a7403dd9fd)).  
- **Threadripper PRO 9995WX (Zen 5, 96C)** — ca. **+21 % Multi‑Core** gegenüber 7995WX laut TechRadar/PassMark; entsprechend höherer tok/s‑Durchsatz bei gleicher TDP ([TechRadar](https://www.techradar.com/pro/final-nail-in-intels-workstation-coffin-amd-threadripper-pro-9000-rips-through-intels-xeon-in-a-desperately-one-sided-review)).  
- **Snapdragon X2 Elite Extreme (18C, 80 TOPS NPU)** — Geekbench 6: **4,080 single / 23,491 multi**, zeigt starke CPU/NPU‑Effizienz für Micro/Small‑Tiers; Geräte werden Anfang 2026 erwartet ([WindowsCentral](https://www.windowscentral.com/hardware/qualcomm/snapdragon-x2-elite-extreme-crushes-apple-m4-intel-and-amd-in-new-benchmarks)).  

**Energie grob**: Mobile SoCs liegen häufig bei **<30 W** unter LLM‑Last (Snapdragon, Ryzen‑HX), Workstation‑CPUs bei **120–200 W** Vollauslastung; damit pro Token oft günstiger als ältere High‑end‑GPUs bei niedriger Parallelität, aber deutlich ineffizienter als moderne Blackwell/Hopper/MI300X bei >3 gleichzeitigen Sessions.

**Leitplanken**  
1. **Concurrency**: CPUs eignen sich für 1–3 parallele Sessions; darüber steigen Latenzen stark.  
2. **Kontextlänge**: >16k Kontext oder große Diffusion‑Prompts sprengen RAM‑Bandbreite — dort GPUs klar vorn.  
3. **Stack**: Nutze CPU‑optimierte Builds (llama.cpp mit AVX512/AMX, OpenInfer/Intel Extension for PyTorch); teste Quantisierung (Q4/Q5/Q8) für bestes Energie/Qualitäts‑Verhältnis.  
4. **Einsatz im Cluster**: CPUs bleiben ideal als Micro‑/Small‑Tier in der Cascade, GPUs für Big/Reasoning/Diffusion.

**In Repo veraltete Annahmen?** Frühere Abschnitte stellten GPU‑first heraus; dieser Snapshot ergänzt aktuelle CPU‑Zahlen, damit Planungen ohne dedizierte GPU realistischer kalkuliert werden können.

---

## 🔧 Optimization Strategies for Existing Hardware

### Strategy 1: Quantization (4x VRAM Savings)

**Problem**: 7B model needs ~17GB VRAM (FP16), but you only have 8-12GB GPUs

**Solution**: INT4 quantization

```yaml
# 7B model VRAM usage:
FP16: 7B × 2 bytes × 1.2 = ~17 GB  ❌ Doesn't fit RTX 3060 (12GB)
INT4: 7B × 0.5 bytes × 1.2 = ~4.2 GB  ✅ Fits comfortably!

# Trade-off:
- 75% VRAM savings
- 10-15% quality loss (acceptable for most use cases)
- 2-3x faster inference (smaller model)
```

**Result**: RTX 3060 12GB can run **TWO 7B models simultaneously** (INT4) or **one 14B model**!

**Example**:
```bash
# Deploy Qwen 7B with INT4 quantization
kubectl apply -f - <<EOF
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen-7b-int4
spec:
  url: hf://Qwen/Qwen2.5-7B-Instruct-AWQ
  engine: vLLM
  resourceProfile: nvidia-gpu:1
  args:
    - --quantization=awq
    - --max-model-len=8192
EOF
```

---

### Strategy 2: Cascade Routing (Multi-Tier Optimization)

**Concept**: Route queries to the **cheapest GPU that can handle them**

**Fluxibri Cascade Tiers**:
1. **Micro** (CPU-only): 0.5B model for trivial queries (80% of traffic)
2. **Small** (Old GPU): 7B INT4 for normal queries (15% of traffic)
3. **Big** (Better GPU): 14B INT8 for complex queries (4% of traffic)
4. **Reasoning** (Best GPU or Petals): 7B+ CoT for hard queries (1% of traffic)

**Example Heterogeneous Cluster**:

```
Node 1 (Old Server, no GPU):
  → Micro tier: Qwen 0.5B CPU-only
  → Handles: "What time is it?", "Hello", simple facts
  → Throughput: 5-10 tokens/sec (CPU)

Node 2 (Gaming PC, RTX 2060 6GB):
  → Small tier: Qwen 7B INT4
  → Handles: Email drafts, summaries, translations
  → Throughput: 10-15 tokens/sec

Node 3 (Workstation, RTX 3060 12GB):
  → Big tier: Qwen 14B INT8
  → Handles: Complex reasoning, code generation
  → Throughput: 20-30 tokens/sec

Petals Swarm (Volunteer nodes):
  → Reasoning tier: DeepSeek-R1 70B
  → Handles: Research, complex analysis
  → Throughput: 2-6 tokens/sec (distributed)

Combined:
  → Total capacity: 40-60 tokens/sec
  → User capacity: 10-15 concurrent users
  → Total cost: €800-1200 (gebraucht)
```

**Configuration**:
```yaml
# deploy/k3s/fluxibri/values.yaml
cascade:
  enabled: true
  tiers:
    - name: micro
      model: qwen-0.5b
      nodeSelector:
        gpu: "false"
      threshold: 0.3  # Simple queries (complexity score)

    - name: small
      model: qwen-7b-int4
      nodeSelector:
        gpu-tier: "entry"  # RTX 2060, T4
      threshold: 0.7

    - name: big
      model: qwen-14b-int8
      nodeSelector:
        gpu-tier: "mid"  # RTX 3060, 3090
      threshold: 0.95

    - name: reasoning
      model: deepseek-r1-7b
      backend: petals  # Fallback to swarm if local GPU busy
      threshold: 1.0
```

---

### Strategy 3: Energy-Aware GPU Allocation

**Problem**: Different GPUs have different power draws

**Solution**: Match GPU to energy source

```yaml
# T4 (70W) → Solar hours (abundant energy)
# RTX 3090 (350W) → Grid hours (cheap off-peak)

energy-scheduler:
  enabled: true
  policies:
    - name: solar-small-tier
      gpu: t4-node
      active-when: solar-available
      model: qwen-7b-int4
      priority: high

    - name: grid-big-tier
      gpu: rtx3090-node
      active-when: grid-cheap  # Off-peak hours
      model: qwen-14b
      priority: medium

    - name: battery-backup
      gpu: rtx2060-node
      active-when: battery-sufficient
      model: qwen-7b-int4
      priority: low
```

**Result**:
- T4 runs during 10-16 Uhr (Solar peak)
- RTX 3090 runs during 22-06 Uhr (Off-peak grid)
- Battery powers RTX 2060 during transitions
- **15-50% emissions reduction** ([Microsoft/UBS research](https://www.microsoft.com/en-us/research/publication/carbon-aware-computing/))

---

## 🏗️ Real-World Heterogeneous Setups

### Setup 1: Makerspace / Fablab (€0 - All Existing Hardware)

**Available Hardware**:
- 3x Old Workstations (i7-8700, 32GB RAM, no GPU) - repurposed
- 2x Gaming PCs (RTX 2070 8GB, RTX 3060 12GB) - donated by members
- 1x Server (2x Xeon, 128GB RAM) - from company surplus
- 1x NVIDIA Jetson AGX (16GB, ARM) - from robotics project

**Fluxibri Configuration**:
```
Micro Tier (CPU): 3x Workstations
  → Qwen 0.5B → 80% queries
  → Combined: 15-20 tokens/sec

Small Tier: RTX 2070 (INT4) + RTX 3060 (INT4)
  → Qwen 7B → 15% queries
  → Combined: 25-35 tokens/sec

Big Tier: Jetson AGX (ARM-optimized INT8)
  → Llama 13B → 4% queries
  → 8-12 tokens/sec

Reasoning: Petals Swarm (member laptops join voluntarily)
  → DeepSeek-R1 70B → 1% queries
  → 2-6 tokens/sec (distributed)

Total Capacity: 50-70 tokens/sec combined
User Capacity: 10-20 concurrent members
Cost: €0 (all repurposed/donated)
Power: 400-600W total (fits on 3kW solar)
```

**Energy Integration**:
- Solar hours (10-16 Uhr): All GPUs active
- Grid hours (night): Only CPU tier (low power)
- Weekends (high usage): Request Petals swarm help

**Result**:
- Fablab has ChatGPT-like UI for members
- Zero cloud costs
- Sustainable (repurposed hardware)
- Community-powered (Petals swarm)

---

### Setup 2: Small Business (€1,500 - Gebrauchte Hardware)

**Budget**: €1,500 for used hardware
**Team**: 15 employees

**Shopping List** (eBay, Kleinanzeigen, ServerBörse):
- 2x T4 16GB (€500-800 each) = €1,200
- 1x RTX 3060 12GB (€300) = €300
- Total: €1,500

**Fluxibri Configuration**:
```
Node 1: T4 #1 (Small Tier)
  → Qwen 7B INT4
  → Handles: Email, summaries, FAQs
  → 10 tokens/sec

Node 2: T4 #2 (Small Tier backup + Reasoning)
  → Qwen 7B INT4 (primary)
  → DeepSeek-R1 7B INT4 (fallback for reasoning)
  → 10 tokens/sec

Node 3: RTX 3060 (Big Tier)
  → Qwen 14B INT8
  → Handles: Complex analysis, reports
  → 20-30 tokens/sec

Cascade Config:
  → 90% queries → T4s (parallelized)
  → 10% queries → RTX 3060

Total: 40-50 tokens/sec
User Capacity: 10-15 employees
Cost: €1,500 (vs. €3,600/year ChatGPT Team)
ROI: 5 months payback
```

**Energy Integration**:
- T4s (70W each) run 24/7 (low power)
- RTX 3060 (170W) only during business hours
- Total power: 240W (24/7) → €15/month electricity
- Total cost: €15/month vs. €300/month ChatGPT Team

---

### Setup 3: University / Research Lab (€5,000 - Mixed New/Used)

**Budget**: €5,000
**Users**: 50-100 students + researchers

**Shopping List**:
- 1x A100 40GB (gebraucht, €4,000-4,500) = €4,200
- 2x RTX 3060 12GB (gebraucht, €300 each) = €600
- Total: €4,800

**Fluxibri Configuration**:
```
Micro Tier (CPU): Campus servers
  → Qwen 0.5B → 70% queries
  → 30-40 tokens/sec (distributed across 10 nodes)

Small Tier: 2x RTX 3060 (Load-balanced)
  → Qwen 7B INT4
  → 15% queries
  → 30-40 tokens/sec combined

Big Tier: A100 40GB
  → Qwen 14B FP16 or Llama 70B INT4
  → 10% queries
  → 55-130 tokens/sec

Reasoning: Petals Swarm (student laptops opt-in)
  → DeepSeek-R1 70B
  → 5% queries
  → 10-20 tokens/sec (20+ volunteer nodes)

Total: 125-230 tokens/sec
User Capacity: 50-100 concurrent
Cost: €4,800 (vs. €50k new A100 80GB)
```

**Research Features**:
- A100 for heavy workloads (training small models, fine-tuning)
- RTX 3060s for student projects (affordable tier)
- Petals swarm for overnight batch jobs
- Energy-aware: A100 during cheap grid hours (night research)

---

## 🔢 VRAM Optimization Matrix

**Key Question**: "What model can I run on my GPU?"

### Quantization Trade-offs

| Model Size | FP16 VRAM | INT8 VRAM | INT4 VRAM | Quality Loss |
|------------|-----------|-----------|-----------|--------------|
| **0.5B** | 1.2 GB | 0.6 GB | 0.3 GB | 0% / 2% / 5% |
| **7B** | 16.8 GB | 8.4 GB | 4.2 GB | 0% / 5% / 15% |
| **14B** | 33.6 GB | 16.8 GB | 8.4 GB | 0% / 5% / 15% |
| **70B** | 168 GB | 84 GB | 42 GB | 0% / 8% / 20% |

### What Fits Where?

| GPU | VRAM | FP16 | INT8 | INT4 |
|-----|------|------|------|------|
| **RTX 2060** | 6 GB | 0.5B | 0.5B | 7B |
| **RTX 3060** | 12 GB | 0.5B | 7B | 14B |
| **T4** | 16 GB | 7B | 14B | 70B (!)  |
| **RTX 3090** | 24 GB | 7B | 14B | 70B |
| **A100 40GB** | 40 GB | 14B | 70B | 70B (better context) |

**Strategy**: Use INT4 for Small Tier, INT8 for Big Tier, FP16 only if VRAM allows!

---

## 🛠️ Practical Deployment Guide

### Step 1: Inventory Your Hardware

```bash
# Assess what you have
cd fluxibri_core/products/self-service
./scripts/assess-infrastructure.sh

# Output example:
# ✅ 3 nodes detected
# ✅ GPUs found:
#   - Node 1: NVIDIA T4 16GB (70W TDP)
#   - Node 2: AMD RX 6700 XT 12GB (230W TDP)
#   - Node 3: No GPU (CPU-only, 16 cores)
# ✅ Total VRAM: 28GB
# ✅ Recommended: 3-tier cascade (Micro + Small + Big)
```

### Step 2: Label Nodes by Hardware Tier

```bash
# Label nodes for cascade routing
kubectl label node node-1 gpu-tier=small gpu-power=low
kubectl label node node-2 gpu-tier=mid gpu-power=medium
kubectl label node node-3 gpu-tier=none cpu-cores=16
```

### Step 3: Deploy Cascade Models

```bash
# Deploy optimized models for each tier
helm install fluxibri ./deploy/k3s/fluxibri/ \
  --set cascade.enabled=true \
  --set cascade.tiers[0].name=micro \
  --set cascade.tiers[0].model=qwen-0.5b \
  --set cascade.tiers[0].nodeSelector.gpu-tier=none \
  --set cascade.tiers[1].name=small \
  --set cascade.tiers[1].model=qwen-7b-int4 \
  --set cascade.tiers[1].nodeSelector.gpu-tier=small \
  --set cascade.tiers[2].name=big \
  --set cascade.tiers[2].model=qwen-14b-int8 \
  --set cascade.tiers[2].nodeSelector.gpu-tier=mid
```

### Step 4: Enable Energy-Aware Scheduling (Optional)

```bash
# If you have solar/battery
helm install fluxibri ./deploy/k3s/fluxibri/ \
  --set energy-scheduler.enabled=true \
  --set energy-scheduler.solar-api=http://solar-monitor/api \
  --set energy-scheduler.prefer-low-power-gpus-on-solar=true
```

### Step 5: Monitor Performance

```bash
# Check cascade distribution
kubectl logs -n fluxibri deploy/orchestrator | grep "cascade_tier"

# Expected:
# cascade_tier=micro queries=1250 (80%)
# cascade_tier=small queries=230 (15%)
# cascade_tier=big queries=65 (4%)
# cascade_tier=reasoning queries=15 (1%)
```

---

## 💡 Advanced Techniques

### Technique 1: GPU Time-Sharing

**Problem**: GPU idle 50% of the time (night hours)

**Solution**: Time-share GPU between inference + training

```yaml
# Day (9-17 Uhr): Inference (high priority)
# Night (18-8 Uhr): Fine-tuning (low priority)

apiVersion: v1
kind: Pod
metadata:
  name: shared-gpu-pod
spec:
  containers:
  - name: inference
    image: vllm/vllm:latest
    resources:
      limits:
        nvidia.com/gpu: 1
    env:
    - name: ACTIVE_HOURS
      value: "09:00-17:00"

  - name: training
    image: pytorch/pytorch:latest
    resources:
      limits:
        nvidia.com/gpu: 1
    env:
    - name: ACTIVE_HOURS
      value: "18:00-08:00"
```

### Technique 2: Petals Swarm Overflow

**Problem**: All GPUs busy, user must wait

**Solution**: Overflow to Petals swarm (distributed volunteer compute)

```yaml
cascade:
  tiers:
    - name: reasoning
      primary-backend: vllm  # Try local GPU first
      fallback-backend: petals  # If busy, use swarm
      max-wait: 5s  # Wait 5s for local, then swarm
```

**User Experience**:
- Local GPU available → 2s response (fast)
- Local GPU busy → Petals swarm → 8s response (slower, but works!)
- No "server busy" errors, just graceful degradation

---

## 📊 Cost Comparison: Heterogeneous vs. Homogeneous

### Scenario: 20 Concurrent Users, 60 tokens/sec target

**Option A: Homogeneous (Traditional)**:
- 1x A100 80GB (neu): €25,000
- OR 1x A100 40GB (gebraucht): €10,000
- Power: 250W constant
- Failure mode: Single point of failure

**Option B: Heterogeneous (Fluxibri)**:
- 2x T4 16GB (gebraucht): €1,200
- 2x RTX 3060 12GB (gebraucht): €600
- 1x RTX 3090 24GB (gebraucht): €900
- Total: €2,700 (vs. €10k-25k!)
- Power: 300-400W (variable, energy-aware)
- Failure mode: Graceful degradation (other GPUs take over)

**Performance**:
- Option A: 130 tokens/sec (overkill for 20 users)
- Option B: 60-80 tokens/sec (perfect fit!)

**ROI**:
- Option A: €10k-25k initial, €50/month power
- Option B: €2.7k initial, €30/month power (energy-aware)
- **Savings: €7k-22k upfront, €20/month ongoing**

---

## 🎯 Decision Matrix: What Hardware to Use?

### I Have Old Gaming PCs (RTX 2060, 3060, 1080 Ti)
✅ **Perfect for Fluxibri!**
- Use INT4 quantization (7B models fit easily)
- Cascade routing (distribute load)
- Energy-aware (run during solar hours if available)
- **Expected**: 3-10 users depending on number of GPUs

### I Have Server GPUs (T4, A2, P40)
✅ **Great for Small/Mid Tier!**
- T4: 10 tokens/sec → Small tier in cascade
- Low power draw → Ideal for 24/7 operation
- **Expected**: 5-15 users combined with other GPUs

### I Have Workstations (No GPU, Good CPU)
✅ **Use for Micro Tier!**
- Qwen 0.5B runs on CPU (5-10 tokens/sec)
- Handles 70-80% of simple queries
- Frees GPUs for complex work

### I Have Mix of NVIDIA + AMD
✅ **Fluxibri supports both!**
- NVIDIA: vLLM backend (best performance)
- AMD: ROCm backend (good performance)
- Cascade routes to best available GPU

### I Want to Buy Something (Budget: €500-2000)
✅ **Buy gebraucht!**
- €500-800: 1x T4 or RTX 3060 (entry)
- €800-1200: 1x RTX 3090 (best value!)
- €1500-2000: 2x T4 + 1x RTX 3060 (cascade setup)

---

## 📚 Sources & Further Reading

**Performance Benchmarks**:
- [vLLM v0.6.0 Performance Update](https://blog.vllm.ai/2024/09/05/perf-update.html)
- [DatabaseMart: vLLM GPU Benchmarks](https://www.databasemart.com/blog/vllm-gpu-benchmark-a100-80gb)
- [MLOps Community: LLM Speed Benchmarks](https://home.mlops.community/public/blogs/exploring-llms-speed-benchmarks-2024-05-17)

**Energy-Aware Computing**:
- [Microsoft/UBS: Carbon-Aware Computing](https://www.microsoft.com/en-us/research/publication/carbon-aware-computing/)
- [Green Software Foundation: Carbon Aware SDK](https://github.com/Green-Software-Foundation/carbon-aware-sdk)

**Distributed Inference**:
- [Petals: Decentralized LLM Inference](https://github.com/bigscience-workshop/petals)
- [vLLM Documentation](https://docs.vllm.ai/)

**Quantization**:
- [VRAM Calculator](https://apxml.com/tools/vram-calculator)
- [Hyperstack: VRAM Requirements](https://www.hyperstack.cloud/blog/case-study/how-much-vram-do-you-need-for-llms)

---

## 🚀 Quick Start Checklists

### ✅ Checklist: Deploy on Existing Hardware

- [ ] Run `./scripts/assess-infrastructure.sh`
- [ ] Label nodes by GPU tier (`gpu-tier=small/mid/none`)
- [ ] Enable cascade routing (`cascade.enabled=true`)
- [ ] Deploy models with appropriate quantization (INT4 for <16GB GPUs)
- [ ] Test with 2-3 users, verify cascade distribution
- [ ] Monitor GPU utilization (`kubectl top pods`)
- [ ] Adjust cascade thresholds if needed

### ✅ Checklist: Buy Used Hardware

- [ ] Determine budget (€500 / €1500 / €5000)
- [ ] Check eBay Kleinanzeigen, ServerBörse, eBay
- [ ] Prioritize: RTX 3090 24GB (best value!) or T4 (low power)
- [ ] Verify warranty/return policy
- [ ] Test GPU before deployment (`nvidia-smi`, stress test)
- [ ] Deploy with cascade routing (don't rely on single GPU!)

### ✅ Checklist: Energy-Aware Setup

- [ ] Connect solar/battery monitoring API
- [ ] Label nodes by power draw (`gpu-power=low/medium/high`)
- [ ] Enable energy scheduler (`energy-scheduler.enabled=true`)
- [ ] Configure active hours for each GPU tier
- [ ] Monitor solar/grid usage (Grafana dashboard)
- [ ] Verify workloads shift to solar hours (check logs)

---

**Remember**: Fluxibris strength is **making the most of what you have**, not requiring expensive new hardware! 🌱

---

*Last updated: 2025-11-28*
*Questions? Open an issue at [github.com/fluxibri/fluxibri_core/issues](https://github.com/fluxibri/fluxibri_core/issues)*
