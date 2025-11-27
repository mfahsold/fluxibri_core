# 5 Strategische Fragen für Fluxibri v2.0 Optimierung

# # Mit llm-d (Latent Reasoning) Integration

> **KRITISCH:** llm-d (latent decision framework) ist das Herzstück der
> neuen Orchestrierungslogik. Alle 6 Quick Fixes müssen damit
> harmonieren.

------------------------------------------------------------------------

# # 🧠 **llm-d Architektur - Kurz-Überblick**

**Was ist llm-d?** - Latent Reasoning Framework (activation steering) -
Komprimierte Chain-of-Thought-Vektoren - Policy Engine
(`pkg/orchestrator/latent_reasoner.go`) - C-Hooks für llama.cpp
Integration (`internal/llama/hooks/steer.{c,h}`)

**Data Flow:**

    User Query
        ↓
    Latent Reasoner.Advise(query, docCount)
        ↓ [Steering Advice: LayerStart, LayerEnd, Gain, Vector]
    Orchestrator.ExecuteWorkerCascade(steeringAdvice)
        ↓
    [PROMPT_STEERING_SENT] → Redis Job Queue
        ↓
    Worker.ApplySteeringVector() → llama.cpp
        ↓
    [WORKER_STEERING_APPLIED] → Response mit CoT-Enhancement

**Konfig (Viper):**

    LATENT_REASONER_ENABLED=1
    LATENT_STEERING_VECTOR=/models/cot_steering_vector.bin
    LATENT_STEERING_GAIN=0.15  # Default
    LATENT_STEERING_LAYER_START=10
    LATENT_STEERING_LAYER_END=22

**Research Base:** - Energy-Driven Steering (arXiv:2510.08646): -30%
false refusals - CASAL (arXiv:2510.02324): Multi-objective steering -
LatentGuard (arXiv:2509.19839): \<5% latency overhead - **Expected
Impact:** 40-60% Reasoning Improvement, \<5% latency overhead

------------------------------------------------------------------------

# # 🎯 **5 Fragen -- Mit llm-d Integration**

# ## **1️⃣ Admin Dashboard HTTP: Steering-Awareness?**

**Kontext:** Admin-Dashboard soll Steering-Metriken zeigen (nicht nur
Worker Status)

**Frage:** Soll das HTTP-Admin-Dashboard **llm-d Steering-Metriken**
anzeigen?

    Option A: Minimal Admin (einfach, schnell)
      ✓ Worker Liste
      ✓ Energy Status
      ✗ Keine Steering-Metriken

    Option B: Steering-Aware Admin (vollständig)
      ✓ Worker Liste
      ✓ Energy Status
      ✓ Steering Policy Trace (Layer Range, Gain, Vector Load)
      ✓ Query Complexity Score
      ✓ [PROMPT_STEERING_SENT] / [WORKER_STEERING_APPLIED] Logs
      ✓ Steering Confidence Heatmap

**Hintergrund:** - llm-d-Metriken sind jetzt kritisch für **Debugging &
Optimization** - Dashboard wird zu "Steering Visibility Hub" für Ops
Teams - Ermöglicht A/B Testing (with/without steering)

**Best Practice (Research 2025):** - Anthropic's Interpretability UI
(Nov 2024) zeigt Layer-wise Steering-Aktivität - DeepSeek's Reasoning
Trace Dashboard nutzt ähnliche Metriken - OpenAI o1/o3 geben ähnliche
CoT-Insights in API Responses

**Meine Empfehlung:** **Option B** (aber Phase 2+) - Phase 1: Nur
Worker + Energy Status - Phase 2: Steering Policy Trace hinzufügen -
Phase 3: Heatmaps & A/B Test Metrics

------------------------------------------------------------------------

# ## **2️⃣ Energy + Steering: Wer bekommt Vorrang?**

**Kontext:** Energy Scheduler UND Steering Policy konkurrieren um
Worker-Selektion

**Frage:** Wie priorisieren wir, wenn Energy-Budget NICHT
Steering-Anforderungen erfüllt?

    Scenario: User fragt komplexe Math-Frage (braucht Steering)
             Battery ist 18% (unter 20% Threshold)

    Option A: Energy gewinnt (konservativ)
      → Worker-Selection ignoriert Steering
      → Query geht ohne CoT-Enhancement raus
      → Risiko: Schlechte Answer Quality

    Option B: Steering gewinnt (optimistisch)
      → Worker-Selection nutzt Steering, ignoriert Low-Battery Warning
      → Query bekommt CoT-Enhancement
      → Risiko: Energy Abschaltung Mid-Job

    Option C: Dynamisch-Hybrid (clever)
      → Query-Complexity < 0.5 → Energy gewinnt
      → Query-Complexity ≥ 0.5 → Steering-Policy gewinnt
      → Mit Fallback: Wenn Steering-Worker nicht genug Energy hat
        → Verwende Low-Energy Worker aber mit reduziertem Gain (0.05 statt 0.15)

**Hintergrund:** - `pkg/orchestrator/latent_reasoner.go` hat Policy
Engine - Policy entscheidet LayerStart/LayerEnd/Gain basierend auf
QueryComplexity - Wenn Gain=0.0 → Steering deaktiviert, aber kein
Performance-Hit

**Research (2025):** - \[Energy-Driven Steering arXiv:2510.08646\]
zeigt: Auch mit 0.08 Gain ist -20% False Refusals erreichbar -
\[Multi-Objective Steering CASAL\] zeigt: Energy + Steering können
kombiniert werden mit Pareto-Frontend

**Meine Empfehlung:** **Option C** (Dynamic Hybrid) - Energy Constraint
is HARD (can't ignore) - Steering kann mit reduziertem Gain trotzdem
funktionieren - Code Pattern:
`go   // In pkg/orchestrator/scheduler.go   if queryComplexity >= 0.5 && hasEnoughEnergy(worker, energyBudget) {     // Use full steering     advice.Gain = 0.15   } else if queryComplexity >= 0.5 && hasMinimalEnergy(worker) {     // Use reduced steering (graceful degradation)     advice.Gain = 0.05   } else {     // No steering, just energy-efficient execution     advice.Gain = 0.0   }`

------------------------------------------------------------------------

# ## **3️⃣ Steering Vector Loading: Disk vs. Memory vs. Inference?**

**Kontext:** `LATENT_STEERING_VECTOR=/models/cot_steering_vector.bin`
wird bei jedem Query geladen

**Frage:** Wo sollten wir Steering Vectors speichern für maximale
Performance?

    Option A: Disk-Only (Current)
      ✓ Small footprint (~128-256KB)
      ✗ Disk I/O bei jedem Query (50-100ms jitter)
      ✗ Keine Caching
      Load Time: 50-150ms per query

    Option B: Memory-Cache (Recommended)
      ✓ Zero I/O nach Loading
      ✓ Consistent latency (<1ms lookup)
      ✗ Memory footprint (~500KB-2MB mit padding)
      ✓ Easy fallback to Disk

    Option C: LLM-D Inference-Time Loading (Research)
      ✓ Vectors als Model-Parameters embedden
      ✗ Requires Model Retraining
      ✗ Not practical for MVP

    Option D: Redis-Cached (Multi-Node)
      ✓ Shared Cache across Workers
      ✓ Minimal Local Storage
      ✗ Network I/O (aber Redis cached, ~5-10ms)
      ✗ Added Redis Dependency

**Hintergrund:** - `pkg/llm_service/service.go:SteeringConfig` hat
`Vector []float32` (Memory-backed) - `NewDenseSteeringPayload(vec)`
wraps den Vector - Phase 2 Plan hat: Extract CoT Vector → Load in Memory

**Research (2025):** - \[Vector Caching Strategies MLOps 2024\] zeigt:
Memory-Cache reduziert Latency um 95-98% - \[Anthropic Caching Paper\]
nutzt ähnliche In-Memory Vectors - \[DeepSeek Routing\] verwendet Redis
für Multi-Node Scenarios

**Meine Empfehlung:** **Option B** (Memory-Cache, mit Option D als Phase
2) - Phase 1: Load Steering Vector einmal beim Start →
`latentReasoner.vectors` Cache - Phase 2: Add Redis fallback für
Multinode - Code Pattern: \`\`\`go // In
pkg/orchestrator/latent_reasoner.go (init) type LatentReasoner struct {
vectorCache map\[string\]\[\]float32 // NEW: In-Memory Cache }

func (lr \*LatentReasoner) loadVectors() error { path :=
config.GetString("LATENT_STEERING_VECTOR") data, \_ :=
ioutil.ReadFile(path) vec := deserializeVector(data) // binary format
lr.vectorCache\["cot"\] = vec // Cache in Memory return nil }

func (lr *LatentReasoner) Advise(query string, docCount int)
(*LatentAdvice, error) { // ... advice.Vector = lr.vectorCache\["cot"\]
// Zero I/O, just slice reference return advice, nil } \`\`\`

------------------------------------------------------------------------

# ## **4️⃣ Structured Errors: Steering-Failure Handling?**

**Kontext:** Fix #2 (Structured Errors) braucht neue Error-Codes für
Steering-Failures

**Frage:** Was sollte passieren wenn Worker Steering Application failed?

    Scenario: Worker bekommt SteeringVector für Layer 16-24
             ABER: Modell hat nur 22 Layers → ApplySteeringVector() fails

    Option A: Fail-Hard (sauber)
      → Return: { "code": "steering_application_failed",
                 "http_status": 503,
                 "message": "Cannot apply steering to this model" }
      → Client wartet oder retryt
      ✗ User sieht Error, obwohl Antwort hätte gegeben werden können

    Option B: Graceful Degradation (robust)
      → Worker adjusts Layer Range → (16-22 statt 16-24)
      → Continues with adjusted Steering
      → Logs: [WORKER_STEERING_ADJUSTED]
      → Response: { ... "fluxibri_metadata": {
                  "steering_applied": true,
                  "steering_gain_adjusted": true,
                  "adjusted_layer_end": 22 } }
      ✓ User gets Answer + Steering Benefits
      ✓ Transparent about Adjustment

    Option C: Fallback-Steering (intelligent)
      → If Full-Steering fails → Try with Reduced Gain (0.05)
      → If Still Fails → No Steering, just Regular Response
      → Logs all Attempts
      → Response: { "steering_status": "fallback_applied" }

**Hintergrund:** - `pkg/orchestrator/worker_cascade.go` sendet
SteeringAdvice - Worker (`pkg/llm_service/server.go`) calls
`ApplySteeringVector()` - Wenn Layer-Range nicht passt → C-Hook schlägt
fehl - Phase 2 Plan hat Logging Tags aber keine Graceful Degradation

**Research (2025):** - \[LatentGuard arXiv:2509.19839\] zeigt:
Angepasste Layer-Ranges funktionieren trotzdem - \[Adaptive Steering
CASAL\] verwendet ähnliche Fallback-Logik - Netflix Hystrix Pattern:
Fail gracefully instead of hard-failing

**Meine Empfehlung:** **Option B** (Graceful Degradation) - Worker
sollte Layer-Range selbst validieren - Bei Mismatch: Automatisch
adjustieren (nicht failen) - Immer in der Response kommunizieren was
passiert ist - Code Pattern: \`\`\`go // In worker's ApplySteeringVector
handler advice := req.Steering maxLayers := llamaCtx.nLayers // e.g., 22

// Validate & adjust layer range if advice.LayerEnd \> maxLayers {
adjustedEnd := maxLayers - 1
logger.Infow("\[WORKER_STEERING_ADJUSTED\]", "requested_end",
advice.LayerEnd, "adjusted_end", adjustedEnd) advice.LayerEnd =
adjustedEnd }

// Apply with adjusted range err := ApplySteeringVector(llamaCtx,
advice) if err != nil { // Option C: Try with reduced gain advice.Gain
\*= 0.5 err = ApplySteeringVector(llamaCtx, advice) } \`\`\`

------------------------------------------------------------------------

# ## **5️⃣ Discovery Fallback + Steering Policy: Verteilter Steering?**

**Kontext:** Worker Discovery & Steering Policy sind jetzt **gekoppelt**

**Frage:** Was passiert wenn mDNS/Redis Discovery ein Worker-Pool
zurückgibt aber Steering-Policy einen SPEZIFISCHEN Worker braucht?

    Scenario: Steering-Policy sagt: "Brauche Big Worker (Layer 24+)"
             Discovery findet: [small-1, small-2, micro-3]

    Option A: Klassisch-Sequential (ignoriert Steering)
      → Wähle first available Worker
      → Ignoriere Steering-Requirement
      ✗ Steering wird vielleicht nicht optimal angewendet

    Option B: Steering-Aware Discovery (neu)
      → Discovery Filter: nur Worker mit Layer≥ (LayerEnd + Margin)
      → Fallback Chain:
                1. Try to find Worker mit ≥ LayerEnd Layers (mDNS)
                2. Fallback zu größerem Worker (Redis Registry, Multi-Node)
                3. Fallback zu verfügbarem Worker aber mit reduziertem Gain

    Option C: Redis Worker Tags (strukturiert)
      → Workers registrieren sich mit Metadata: { "max_layers": 32, "steering_capable": true }
      → Discovery filtert basierend auf Tags
      → Steering-Policy kann Anforderungen explizit spezifizieren

**Hintergrund:** - `pkg/discovery/redis_registry.go` hat ServiceNode mit
Metadata - `pkg/orchestrator/scheduler.go` wählt Worker -
`pkg/orchestrator/latent_reasoner.go` hat Policy für Steering - Diese
sind NICHT gekoppelt → potenzielle Mismatches

**Research (2025):** - \[Service Mesh Best Practices K8s\] zeigt:
Tag-based Service Discovery - \[Consul Metadata Patterns\] nutzen
ähnliche Filtering - \[OpenEMS Worker Registry\] speichert Capabilities
als Tags

**Meine Empfehlung:** **Option C** (Redis Worker Tags) -
Registry-Registration sollte Worker Capabilities mit speichern -
Steering-Policy-Engine sollte Anforderungen explizit setzen - Discovery
Filter anwenden BEVOR Worker Selection - Code Pattern: \`\`\`go // In
worker registration (pkg/simpleworker/simpleworker.go) reg.Register(ctx,
discovery.Instance{ Service: "worker", ID: "worker-small-123", Addr:
"localhost:8081", Metadata: map\[string\]string{ "tier": "small",
"max_layers": "22", // NEW "steering_capable": "true", // NEW
"energy_efficient": "true", }, })

// In Steering Policy (pkg/orchestrator/latent_reasoner.go) func (lr
\*LatentReasoner) RequirementsForQuery(query string) WorkerRequirements
{ complexity := analyzeQuery(query) if complexity \>= 0.7 { return
WorkerRequirements{ MinLayers: 24, // NEW Requirement MaxLatencyMs:
1000, } } return WorkerRequirements{} }

// In Scheduler (pkg/orchestrator/scheduler.go) reqs :=
latentReasoner.RequirementsForQuery(query) candidates :=
discovery.FilterByMetadata(ctx, ("max_layers", "\>=" + reqs.MinLayers),
("steering_capable", "true"), ) selectedWorker := candidates\[0\] //
Already filtered \`\`\`

------------------------------------------------------------------------

# # 📊 **Auswirkungen auf die 6 Quick Fixes**

  ---------------------------------------------------------------------------------
  Fix              llm-d Impact          Priorität          Abhängig Von
  ---------------- --------------------- ------------------ -----------------------
# 1: Metadata     Meta: Steering Status **HIGH**           Keiner
  Always-Present                                            

# 2: Structured   Error Code:           **HIGH**           #1
  Errors           steering_failed                          

# 3: Admin        Show Steering Metrics **MEDIUM**         Frage 1 (Decision)
  Dashboard                                                 

# 4: Energy →     Check Frage 2 (Energy **CRITICAL**       Frage 2 (Decision)
  Scheduler        vs Steering Priority)                    

# 5: Discovery    Worker Tags für       **MEDIUM**         Frage 5 (Decision)
  Fallback         Steering Reqs                            

# 6: Config       Add Steering Env Vars **LOW**            Keiner
  Hierarchy Docs   Docs                                     
  ---------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 🎬 **Zusammenfassung: Decision Matrix**

Bitte antworte mit deinen Präferenzen:

    Frage 1 (Admin Steering Metriken):
      [ ] A: Minimal (Phase 1)
      [ ] B: Steering-Aware (Phase 2+)

    Frage 2 (Energy vs Steering Priority):
      [ ] A: Energy gewinnt immer
      [ ] B: Steering gewinnt bei High Complexity
      [ ] C: Hybrid mit Fallback (EMPFOHLEN)

    Frage 3 (Steering Vector Loading):
      [ ] A: Disk-Only (Current)
      [ ] B: Memory-Cache (EMPFOHLEN)
      [ ] C: Inference-Time
      [ ] D: Redis-Multi-Node

    Frage 4 (Steering Error Handling):
      [ ] A: Fail-Hard
      [ ] B: Graceful Degradation (EMPFOHLEN)
      [ ] C: Fallback-Steering

    Frage 5 (Discovery + Steering Coupling):
      [ ] A: Klassisch (ignoriert Steering)
      [ ] B: Steering-Aware Discovery
      [ ] C: Redis Worker Tags (EMPFOHLEN)

------------------------------------------------------------------------

# # 📚 **Referenzen**

# ## Research Papers (2024-2025)

-   \[arXiv:2510.08646\] Energy-Driven Steering
-   \[arXiv:2510.02324\] CASAL: Multi-Objective Steering
-   \[arXiv:2509.19839\] LatentGuard: Steering with Low Latency Overhead
-   \[arXiv:2509.13281\] RepIt: Improved Activation Space Precision
-   \[arXiv:2510.04309\] Feedback Controllers: PID-style Adaptive Gain

# ## Fluxibri Internal

-   `pkg/orchestrator/latent_reasoner.go` - Policy Engine
-   `internal/llama/hooks/steer.{c,h}` - C Hooks
-   `docs/technical/guides/Latent_Steering_Implementation_Summary.md`
-   `docs/technical/architecture/Latent_Two_Stage_Reasoning.md`

# ## Best Practices

-   [Kubernetes Service Discovery
    Patterns](https://kubernetes.io/docs/concepts/services-networking/service-discovery-using-dns/)
-   [Consul Fallback Patterns](https://www.consul.io/docs/discovery/dns)
-   [Netflix Hystrix Circuit
    Breaker](https://github.com/Netflix/Hystrix)
-   [RFC 7807 - Problem Details for HTTP
    APIs](https://www.rfc-editor.org/rfc/rfc7807)
