# Fluxibri Multi-Node Architecture

# # Problem Statement

LocalAI has **Federated Mode** (P2P with libp2p) and **Worker Mode**
(model sharding), but: - ❌ No energy awareness (power consumption
signals) - ❌ No hardware status monitoring (GPU, CPU, memory,
temperature) - ❌ No intelligent cascade routing (big → small → micro
based on load + hardware) - ❌ No active node discovery with
capabilities - ❌ No latency prediction or tier selection based on
hardware

# # Solution: Fluxibri Enhancement Layer

**Key Insight**: Wrap LocalAI's P2P/Federated capabilities with:

    ┌─────────────────────────────────────────────────────────┐
    │   FLUXIBRI INTELLIGENCE LAYER                           │
    │   ├─ Energy Signal Detection (power, thermal)           │
    │   ├─ Hardware Status Monitor (GPU/CPU/Memory/Temp)      │
    │   ├─ Active Node Registry (with capabilities)           │
    │   ├─ Intelligent Cascade Router                         │
    │   └─ Latency Prediction Engine                          │
    └──────────────────┬──────────────────────────────────────┘
                       │ gRPC + Orchestrator Protocol
                       ↓
    ┌─────────────────────────────────────────────────────────┐
    │   LOCALAI P2P/FEDERATED LAYER                           │
    │   ├─ Federated Mode (all nodes see all requests)        │
    │   ├─ Worker Mode (model sharding)                       │
    │   ├─ libp2p Auto-Discovery                              │
    │   ├─ Shared Token Authentication                        │
    │   └─ Ledger-based Consensus                             │
    └──────────────────┬──────────────────────────────────────┘
                       │
             ┌─────────┼─────────┬──────────┐
             ↓         ↓         ↓          ↓
        [Node 1]   [Node 2]  [Node 3]  [Node N]
        (GPU)      (CPU)     (ARM64)    (Jetson)
        Energy:    Energy:   Energy:    Energy:
        Big        Small     Micro      Micro+GPU

------------------------------------------------------------------------

# # Architecture Deep Dive

# ## Layer 1: Hardware Status Monitor

**Purpose**: Collect real-time metrics from each node

**Metrics per Node**:

``` go
type HardwareStatus struct {
    NodeID           string
    CPUUsage         float64  // 0-100%
    MemoryUsage      float64  // 0-100%
    GPUUsage         float64  // 0-100% (if available)
    Temperature      int      // Celsius
    ActiveModels     []string // What models loaded
    AvailableMemory  uint64   // Bytes free
    Uptime           int64    // Seconds
    LastHeartbeat    time.Time
}
```

**Collection Method**: - Go system stats (runtime.MemStats, os/exec for
`lscpu`) - Container stats (docker stats API) - GPU monitoring
(nvidia-smi, rocm-smi, Metal diagnostics) - Thermal sensors (sysfs,
hwmon)

**Interval**: Every 5 seconds (configurable)

# ## Layer 2: Energy Signal Detection

**Purpose**: Identify power constraints and thermal throttling

**Energy Signals**:

``` go
type EnergySignal struct {
    Mode              string  // "turbo", "performance", "balanced", "eco", "thermal_throttle"
    PowerConsumption  float64 // Watts
    ThermalThrottle   bool    // Is CPU/GPU being throttled?
    BatteryLevel      int     // 0-100 (mobile devices)
    ACPower           bool    // Plugged in?
    RecommendedTier   string  // "big", "small", "micro" based on power
}
```

**Detection Logic**: - Turbo: Temp \< 60°C, Power \< 30W, Plugged in -
Performance: Temp \< 70°C, Power \< 50W - Balanced: Temp \< 80°C, Power
\< 100W - Eco: Temp \< 90°C, Power \< 150W, or on battery - Thermal
Throttle: Temp \> 95°C OR detected throttling

# ## Layer 3: Active Node Registry with Capabilities

**Purpose**: Track which nodes are available and what they can do

**Node Capabilities**:

``` go
type NodeCapabilities struct {
    NodeID              string
    Hostname            string
    IPAddress           string
    P2PAddress          string // libp2p multiaddr
    Tier                string // "big", "small", "micro"

    // Hardware capabilities
    HasGPU              bool
    GPUType             string // "NVIDIA", "AMD", "Intel", "Metal"
    MaxMemory           uint64 // Bytes
    CPUCores            int

    // Model support
    SupportedModels     []string // [gpt-3.5-turbo, qwen, etc]
    LoadedModels        []string // Currently loaded
    ModelLoadTime       map[string]int // ms to load each model

    // Performance characteristics
    TokensPerSecond     map[string]float64 // Per model
    AvgLatency          map[string]int     // ms per model
    MaxConcurrentReqs   int

    // Network
    Latency             int     // ms to this node
    Bandwidth           int     // Mbps estimate
    P2PConnected        bool

    // Status
    HealthStatus        string  // "healthy", "degraded", "unhealthy"
    EnergyMode          string  // "turbo", "balanced", "eco"
}
```

**Discovery**: - LocalAI reports nodes via P2P DHT - Fluxibri extends
with capability probes - Periodic health checks (30s heartbeat) -
Automatic deregistration on timeout

# ## Layer 4: Intelligent Cascade Router

**Purpose**: Route queries to optimal node based on energy + hardware +
load

**Cascade Decision Logic**:

    Query arrives:
      ├─ Check ENERGY MODE
      │  ├─ Turbo/Performance → Try BIG tier first
      │  ├─ Balanced → Try BIG, fallback to SMALL
      │  ├─ Eco → Try SMALL first
      │  └─ Thermal → Try MICRO only
      │
      ├─ Check HARDWARE STATUS
      │  ├─ CPU < 50% + Mem < 70% → Send to BIG
      │  ├─ CPU < 80% + Mem < 80% → Send to SMALL
      │  └─ CPU > 80% → Send to MICRO (or reject)
      │
      ├─ Check LATENCY PREDICTION
      │  ├─ Est response time < 2s → Send
      │  └─ Est response time > 5s → Try next tier
      │
      └─ FALLBACK CHAIN:
         BIG → SMALL → MICRO → Reject (overloaded)

**Cascade Visualization** (what we show in Web UI):

    Request: "What is AI?"
    ├─ Tier: BIG (attempted)
    │  ├─ Node-1 (Laptop GPU): CPU 65%, Mem 72%, Latency 45ms → ✅ SELECTED
    │  ├─ Node-2 (Workstation): CPU 88%, Mem 91%, Latency 50ms → ⚠️ DEGRADED
    │  └─ Node-3 (Server): CPU 95%, Mem 99%, Latency 100ms → ❌ OVERLOADED
    ├─ Fallback: SMALL
    │  └─ Node-4 (Jetson): CPU 40%, Mem 55%, Latency 200ms → 💾 BACKUP
    └─ Result: Node-1 responded in 1234ms (using turbo power mode)

# ## Layer 5: Latency Prediction Engine

**Purpose**: Estimate response time before routing

**Prediction Formula**:

    estimated_latency =
      base_latency_to_node +
      model_processing_time[model] +
      queue_wait_time +
      (cpu_saturation_penalty * current_cpu%) +
      (memory_pressure_penalty * current_mem%)

**Example**:

    Base latency to Node-1: 45ms
    Mistral-7B processing: 800ms (precomputed from history)
    Queue wait: 0ms (node not busy)
    CPU penalty: 0.65 * 65% = 42ms
    Memory penalty: 0.35 * 72% = 25ms
    ─────────────────────────────────
    Predicted total: 912ms (actual: 945ms ✓)

------------------------------------------------------------------------

# # Implementation Roadmap

# ## Phase 1: Hardware Status Monitor (Week 1)

**Code Structure**:

    pkg/multinode/
    ├─ hardware.go           # System metric collection
    ├─ hardware_unix.go      # Linux/Mac implementation
    ├─ hardware_windows.go   # Windows implementation
    ├─ gpu_monitor.go        # GPU-specific (nvidia/amd/intel)
    └─ thermal.go            # Temperature monitoring

**Key Functions**:

``` go
// Get current hardware status
func (m *Monitor) GetStatus() (*HardwareStatus, error)

// Continuous monitoring
func (m *Monitor) Start(ctx context.Context) error
func (m *Monitor) GetLatestStatus() *HardwareStatus
```

**Testing**: - Unit tests for metric collection - Integration tests with
real hardware - Mock tests for CI/CD (no hardware)

# ## Phase 2: Energy Signal Detection (Week 2)

**Code Structure**:

    pkg/multinode/
    ├─ energy_signals.go     # Energy detection logic
    ├─ thermal_profile.go    # Thermal models per hardware
    └─ power_profile.go      # Power consumption profiles

**Key Functions**:

``` go
// Analyze hardware status → energy mode
func (e *EnergyAnalyzer) AnalyzeMode(status *HardwareStatus) *EnergySignal

// Recommend tier based on energy
func (e *EnergyAnalyzer) RecommendTier() string // "big", "small", "micro"
```

# ## Phase 3: Node Registry & Discovery (Week 3)

**Code Structure**:

    pkg/multinode/
    ├─ registry.go           # Node registry with capabilities
    ├─ discovery.go          # Auto-discovery from LocalAI P2P
    ├─ health_check.go       # Periodic health probes
    └─ capability_probe.go   # Measure model performance

**Key Functions**:

``` go
// Register this node in the cluster
func (r *Registry) RegisterSelf(ctx context.Context) error

// Get all healthy nodes
func (r *Registry) GetHealthyNodes(tier string) []*NodeCapabilities

// Probe node capabilities (latency, throughput)
func (r *Registry) ProbeCapabilities(nodeID string) (*NodeCapabilities, error)
```

**Integration with LocalAI P2P**:

``` go
// Connect to LocalAI P2P network
func (r *Registry) ConnectToP2P(token string) error {
    // Use LocalAI's libp2p discovery
    // Automatically detect new nodes
    // Periodically probe capabilities
}
```

# ## Phase 4: Cascade Router (Week 4)

**Code Structure**:

    pkg/multinode/
    ├─ cascade_router.go     # Main routing logic
    ├─ decision_engine.go    # Cascade decisions
    └─ route_metrics.go      # Track routing performance

**Key Functions**:

``` go
// Route a query to optimal node
func (r *CascadeRouter) Route(ctx context.Context, query *Query) (*RouteDecision, error) {
    // 1. Check energy mode
    // 2. Filter by hardware status
    // 3. Predict latency
    // 4. Select best node
    // 5. Track metrics
}

// Get cascade visualization for Web UI
func (r *CascadeRouter) GetCascadeVisualization() *CascadeViz
```

**Integration with Orchestrator**:

``` go
// Before sending job to HTTP backend, check cascade logic
// If MultiNode enabled, route to best available node
// Otherwise, use existing LocalAI directly
```

# ## Phase 5: Web UI Dashboard (Weeks 3-4 parallel)

**New Pages**: - `/dashboard/cluster` - Node status, energy modes -
`/dashboard/cascade` - Cascade decisions in real-time -
`/dashboard/performance` - Per-node latency, throughput -
`/settings/multinode` - Enable/disable, configure

**Live Metrics**: - Node count (healthy/degraded/offline) - Average
latency per tier - Energy mode distribution - Cascade fallback rates

------------------------------------------------------------------------

# # Configuration

# ## .env Variables

``` bash
# Multi-node settings
FLUXIBRI_MULTINODE_ENABLED=1
FLUXIBRI_MULTINODE_TIER=small      # This node's tier
FLUXIBRI_MULTINODE_P2P_TOKEN=xxx   # LocalAI P2P token

# Hardware monitoring
FLUXIBRI_HW_MONITOR_INTERVAL=5s
FLUXIBRI_HW_MONITOR_GPU=1
FLUXIBRI_HW_MONITOR_THERMAL=1

# Energy settings
FLUXIBRI_ENERGY_MODE=balanced      # turbo/performance/balanced/eco
FLUXIBRI_THERMAL_LIMIT=85          # Celsius
FLUXIBRI_BATTERY_MODE=0            # 1 = on battery

# Cascade routing
FLUXIBRI_CASCADE_LATENCY_THRESHOLD=5000  # ms
FLUXIBRI_CASCADE_TIMEOUT=10000           # ms
FLUXIBRI_CASCADE_FALLBACK_CHAIN=big,small,micro

# Health checking
FLUXIBRI_HEALTH_CHECK_INTERVAL=30s
FLUXIBRI_HEALTH_CHECK_TIMEOUT=5s
```

------------------------------------------------------------------------

# # API Endpoints (for Web UI)

**New REST endpoints** (Orchestrator Status API extends):

``` bash
# Node Registry
GET  /api/multinode/nodes                 # All nodes
GET  /api/multinode/nodes/:id             # Specific node
GET  /api/multinode/nodes/tier/:tier      # Nodes by tier

# Hardware Status
GET  /api/multinode/hardware              # This node's hardware
GET  /api/multinode/hardware/:id          # Other node's hardware

# Energy Status
GET  /api/multinode/energy                # Energy signals (all nodes)
GET  /api/multinode/energy/:id            # Specific node

# Cascade Routing
GET  /api/multinode/cascade/decision/:query_id  # Cascade visualization
GET  /api/multinode/cascade/stats              # Cascade performance stats

# Cluster Health
GET  /api/multinode/health                # Cluster health summary
GET  /api/multinode/performance           # Performance metrics
```

------------------------------------------------------------------------

# # Data Flow Example

    User Query: "What is machine learning?"
    │
    ├─ Orchestrator receives at port 9000
    ├─ Checks: FLUXIBRI_MULTINODE_ENABLED = 1
    │
    ├─ CascadeRouter.Route() called:
    │  ├─ Energy Mode: "balanced" (CPU 45%, Temp 72°C)
    │  ├─ Hardware Status:
    │  │  ├─ Node-1: CPU 65%, Mem 72%, GPU avail → ✅ BIG tier
    │  │  ├─ Node-2: CPU 88%, Mem 91% → ⚠️ SMALL tier
    │  │  └─ Node-3: CPU 30%, Mem 45% → ✅ MICRO tier
    │  ├─ Latency Prediction:
    │  │  ├─ Node-1: 800ms + 45ms latency = 845ms est
    │  │  ├─ Node-2: 800ms + 200ms latency + penalty = 1200ms est
    │  │  └─ Node-3: 400ms + 400ms latency = 800ms est
    │  └─ Decision: "Send to Node-1 (BIG) - best latency & resources"
    │
    ├─ Query routed via LocalAI P2P to Node-1
    ├─ Node-1 processes with Mistral-7B
    │
    ├─ Response returned with metadata:
    │  {
    │    "text": "ML is...",
    │    "fluxibri_metadata": {
    │      "cascade": {
    │        "selected_tier": "big",
    │        "selected_node": "node-1-gpu-laptop",
    │        "latency_predicted_ms": 845,
    │        "latency_actual_ms": 923,
    │        "energy_mode": "balanced",
    │        "fallback_triggered": false
    │      }
    │    }
    │  }
    │
    └─ Web UI displays cascade visualization

------------------------------------------------------------------------

# # LocalAI P2P Integration Points

# ## How Fluxibri Extends LocalAI

    LocalAI P2P Features          Fluxibri Enhancement
    ─────────────────────────────────────────────────
    Federated Mode                → Intelligent cascade routing
      (distribute to any node)       (route based on energy/hw)

    Worker Mode                   → Energy-aware sharding
      (split weights)               (don't shard to thermal-throttled nodes)

    Auto-discovery                → Capability probing
      (find nodes)                  (measure performance)

    Shared Token Auth             → Multi-tier awareness
      (secure P2P)                 (track what tier each node is)

    Ledger-based Consensus        → Energy signal consensus
      (all nodes agree)            (agree on optimal routing)

# ## Configuration Example

``` bash
# Start LocalAI master with P2P
docker run -e LOCALAI_P2P=true -e LOCALAI_FEDERATED=true \
  -v ~/.fluxibri/token:/etc/localai/p2p.token \
  localai/localai:v3.1.0

# Get P2P token
FLUXIBRI_P2P_TOKEN=$(curl http://localhost:8080/p2p/token)

# Export to .env for Fluxibri nodes
echo "FLUXIBRI_MULTINODE_P2P_TOKEN=$FLUXIBRI_P2P_TOKEN" >> .env

# Each Fluxibri node connects automatically
docker-compose up
```

------------------------------------------------------------------------

# # Next Steps

1.  **This Week**: Implement Phase 1 (Hardware Monitor)
2.  **Next Week**: Implement Phase 2 (Energy Signals)
3.  **Week 3**: Implement Phase 3 (Node Registry) + Phase 5 (Web UI)
4.  **Week 4**: Implement Phase 4 (Cascade Router) + Full integration

**Quick Wins**: - Hardware status collection works immediately - Energy
detection can show metrics instantly - P2P discovery leverages LocalAI's
existing network

**Long-term Vision**: - Multi-cluster federation (multiple P2P
networks) - Machine learning model for latency prediction -
Thermal-aware load shedding - Battery-aware task scheduling (mobile
devices)

------------------------------------------------------------------------

# # Key Files to Create

    pkg/multinode/
    ├─ monitor.go              # Main monitor service
    ├─ hardware.go             # Hardware metrics collection
    ├─ hardware_unix.go        # Linux/Mac
    ├─ hardware_windows.go     # Windows
    ├─ gpu.go                  # GPU detection (nvidia/amd/intel)
    ├─ thermal.go              # Temperature monitoring
    ├─ energy.go               # Energy signal detection
    ├─ registry.go             # Node registry
    ├─ discovery.go            # P2P discovery integration
    ├─ health_check.go         # Health probing
    ├─ capability_probe.go     # Performance measurement
    ├─ cascade.go              # Cascade routing logic
    ├─ decision.go             # Routing decision engine
    └─ types.go                # Common types

    cmd/orchestrator-status-api/ # Already started
    ├─ main.go                 # Add /api/multinode/* endpoints

    apps/fluxibri-web/ # Already started
    └─ app/
       └─ dashboard/
          ├─ cluster/
          ├─ cascade/
          ├─ performance/
          └─ multinode-settings/

------------------------------------------------------------------------

# # Success Criteria

# ## Phase 1

-   [ ] Hardware metrics collected every 5s
-   [ ] CPU, Memory, Temperature accessible
-   [ ] GPU detection working (nvidia/amd/intel)
-   [ ] Tests passing (100% coverage)

# ## Phase 2

-   [ ] Energy modes detected correctly
-   [ ] Thermal throttling detected
-   [ ] Tier recommendations sensible
-   [ ] All configs in .env respected

# ## Phase 3

-   [ ] Nodes auto-discovered from LocalAI P2P
-   [ ] Capabilities measured and cached
-   [ ] Health checks passing
-   [ ] Registry queryable via API

# ## Phase 4

-   [ ] Cascade decisions made correctly
-   [ ] Latency predictions ±20% accurate
-   [ ] Fallback chain working
-   [ ] Visualization showing in Web UI

# ## Overall

-   [ ] Multi-node cluster running locally
-   [ ] Cascade routing reducing latency 30-50%
-   [ ] Energy efficiency improved
-   [ ] Production-ready for deployment

------------------------------------------------------------------------

# # References

-   LocalAI Federated Mode: https://localai.io/features/distribute/
-   LocalAI P2P Implementation:
    https://github.com/mudler/LocalAI/pull/2343
-   libp2p Documentation: https://docs.libp2p.io/
-   EdgeVPN (LocalAI's P2P layer): https://github.com/mudler/edgevpn

------------------------------------------------------------------------

**Ready to implement Phase 1?** 🚀
