---
title: "llm-d Upstream Compatibility Guidelines"
summary: "Rules for maintaining compatibility with llm-d repository while extending Fluxibri"
updated: 2025-10-26
---

# llm-d Upstream Compatibility Guidelines

> **Legacy Notice (2025-11-11):** Fluxibri now treats the **KubeAI gateway**
> as its production inference backend and uses **Petals** for experimental
> swarms. The llm-d compatibility process below is preserved solely for
> historical reference. Do not use it for new development; see
> `docs/technical/guides/HTTP_BACKEND_ORCHESTRATION_STRATEGY.md`,
> `docs/how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md`, and the legacy
> index at `docs/legacy/llm-d/README.md` for the current architecture.

## Overview

Fluxibri is built on top of llm-d (latent decision framework). This document establishes compatibility rules to ensure:

1. **Code Alignment:** Fluxibri extensions work with upstream llm-d
2. **Metadata Compatibility:** Schema matches upstream expectations
3. **Graceful Degradation:** Fluxibri works with older llm-d versions
4. **Contribution Upstream:** Fluxibri improvements can be contributed back

---

## 📋 Compatibility Guarantees

### **Guaranteed Compatible Interfaces**

These interfaces will NOT change without semver bump:

```
llm-d/pkg/discovery/registry.go
├── ServiceNode structure (metadata, addr, port)
├── Register() method signature
└── FilterByTag() method signature

llm-d/pkg/orchestrator/latent_reasoner.go
├── Advise(context, query, docCount) method
├── LatentAdvice structure (Vector, LayerStart, LayerEnd, Gain)
└── Policy engine decision format

llm-d/internal/llama/hooks/steer.c
├── apply_steering_vector() function signature
└── Layer range validation logic
```

### **Version Compatibility Matrix**

| Fluxibri | Min llm-d | Target llm-d | Tested | Notes |
|----------|-----------|--------------|--------|-------|
| v2.0 | v0.5.0 | v0.6.0 | v0.6.1 | Phase 1 MVP |
| v2.1 | v0.6.0 | v0.7.0 | TBD | Phase 2 (Warp-Core) |
| v3.0 | v0.8.0 | v1.0.0 | TBD | Phase 3 (Multi-Node) |

---

## 🔄 Compatibility Sync Process

### **Monthly Review Schedule**

**First Monday of each month:**

```bash
# 1. Fetch latest upstream
cd third_party/llm-d
git fetch origin main
git log --oneline origin/main -10

# 2. Check for breaking changes
# Look for: API changes, new required fields, deprecations
diff <(git show HEAD:pkg/discovery/registry.go) \
     <(git show origin/main:pkg/discovery/registry.go)

# 3. Update compatibility matrix (if needed)
# File: COMPATIBILITY_STATUS.md

# 4. Run compatibility tests
make test-llm-d-compat

# 5. Document findings
# File: LLM_D_SYNC_REPORT_YYYY-MM-DD.md
```

### **Break-Glass Procedure (If Breaking Change Detected)**

```
IF upstream has breaking API change:
  1. Create branch: feature/llm-d-compat-YYYY-MM-VERSION
  2. Implement adapter layer (if simple)
     OR update Fluxibri code to new API (if necessary)
  3. Add tests for new API
  4. Open PR to llm-d UPSTREAM (if improvement)
  5. Update COMPATIBILITY_STATUS.md
  6. Merge to main with CHANGELOG entry
```

---

## 🔌 Integration Points

### **1. Worker Metadata Schema**

**Fluxibri Must Support:**

```go
// pkg/discovery/redis_registry.go
type ServiceNodeMetadata struct {
  // llm-d Required Fields
  Tier            string  `json:"tier"`              // small, big, etc.
  SteeringCapable bool    `json:"steering_capable"` // NEW (Phase 1)
  MaxLayers       int     `json:"max_layers"`       // NEW (Phase 1)
  
  // Fluxibri Extensions (backwards compatible)
  EnergyProfile   string  `json:"energy_profile"`   // NEW (Phase 1)
  ComputeType     string  `json:"compute_type"`     // cpu, cuda, vulkan
  
  // Reserved for future
  // Do NOT add fields without upstream review
}
```

**Registration Example:**

```go
// In worker startup
reg.Register(ctx, discovery.Instance{
  Service: "worker",
  ID:      fmt.Sprintf("worker-%s-%s", tier, uuid),
  Addr:    "localhost",
  Port:    port,
  Metadata: map[string]string{
    // llm-d required
    "tier": tier,  // "small", "big", etc.
    
    // Fluxibri additions (Phase 1)
    "steering_capable": "true",
    "max_layers": "32",
    "energy_profile": "cpu-efficient",
    "compute_type": "cpu",
  },
})
```

### **2. Steering Advice Format**

**MUST Match llm-d Specification:**

```go
// pkg/orchestrator/latent_reasoner.go
type LatentAdvice struct {
  // llm-d Required Fields (DO NOT CHANGE)
  Vector     []float32 `json:"vector"`
  LayerStart int       `json:"layer_start"`
  LayerEnd   int       `json:"layer_end"`
  Gain       float32   `json:"gain"`
  
  // Fluxibri Extensions
  Confidence float32   `json:"confidence,omitempty"` // NEW
  Reasoning  string    `json:"reasoning,omitempty"`  // NEW
}
```

**Serialization (must be deterministic):**

```go
func (la *LatentAdvice) MarshalJSON() ([]byte, error) {
  // Order MUST match llm-d expectations
  type Alias LatentAdvice
  return json.Marshal(&struct {
    Vector     []float32 `json:"vector"`
    LayerStart int       `json:"layer_start"`
    LayerEnd   int       `json:"layer_end"`
    Gain       float32   `json:"gain"`
    Confidence float32   `json:"confidence,omitempty"`
    Reasoning  string    `json:"reasoning,omitempty"`
  }{
    Vector:     la.Vector,
    LayerStart: la.LayerStart,
    LayerEnd:   la.LayerEnd,
    Gain:       la.Gain,
    Confidence: la.Confidence,
    Reasoning:  la.Reasoning,
  })
}
```

### **3. Error Code Compatibility**

**Fluxibri adds new error codes BUT preserves llm-d codes:**

```go
// pkg/orchestrator/errors.go

// llm-d Required Error Codes (DO NOT CHANGE)
const (
  ErrCodeSteeringVectorNotFound = "steering_vector_not_found"
  ErrCodeLayerRangeInvalid      = "layer_range_invalid"
  ErrCodeWorkerUnavailable      = "worker_unavailable"
)

// Fluxibri Additional Codes (namespaced)
const (
  ErrCodeEnergyInsufficient     = "fluxibri_energy_insufficient"
  ErrCodeSteeringAdjusted       = "fluxibri_steering_adjusted"
  ErrCodeWorkerMetadataInvalid  = "fluxibri_worker_metadata_invalid"
)
```

---

## 🧪 Compatibility Testing

### **Unit Tests**

```go
// test/llm_d_compat_test.go

func TestLatentAdviceSerialization(t *testing.T) {
  advice := &LatentAdvice{
    Vector:     []float32{0.1, 0.2, 0.3},
    LayerStart: 10,
    LayerEnd:   22,
    Gain:       0.15,
  }
  
  // Must match llm-d unmarshaling
  data, _ := json.Marshal(advice)
  
  var unmarshaled map[string]interface{}
  json.Unmarshal(data, &unmarshaled)
  
  // Verify field order (for compatibility)
  assert.Equal(t, []string{"vector", "layer_start", "layer_end", "gain"},
    getFieldOrder(data))
}

func TestServiceNodeMetadata(t *testing.T) {
  node := &discovery.Instance{
    Service: "worker",
    ID:      "worker-small-1",
    Metadata: map[string]string{
      "tier":              "small",
      "steering_capable":  "true",
      "max_layers":        "22",
    },
  }
  
  // llm-d compatible?
  assert.True(t, hasRequiredMetadata(node, "tier"))
  assert.True(t, hasRequiredMetadata(node, "steering_capable"))
}

func TestErrorCodeCompatibility(t *testing.T) {
  // llm-d error codes must be recognizable
  llmDErrors := []string{
    ErrCodeSteeringVectorNotFound,
    ErrCodeLayerRangeInvalid,
    ErrCodeWorkerUnavailable,
  }
  
  for _, errCode := range llmDErrors {
    assert.False(t, strings.HasPrefix(errCode, "fluxibri_"))
  }
}
```

### **Integration Tests**

```go
// test/llm_d_integration_test.go

func TestWithUpstreamLLMD(t *testing.T) {
  // Load actual llm-d binary
  lld := startLLMDProcess()
  defer lld.Stop()
  
  // Connect Fluxibri orchestrator
  orch := setupFluxibriOrchestrator(lld)
  defer orch.Close()
  
  // Query
  resp, _ := orch.Query(ctx, "test query")
  
  // Verify: response validates against llm-d schema
  assert.NoError(t, validateAgainstLLMDSchema(resp))
}
```

---

## 📝 Versioning Rules

### **Semantic Versioning for Fluxibri**

```
Fluxibri version: MAJOR.MINOR.PATCH
└── MAJOR: llm-d compatibility change (rare)
└── MINOR: New Fluxibri features (frequent)
└── PATCH: Bug fixes, optimizations (frequent)

Example:
  Fluxibri 2.0.0 → llm-d 0.5.0+ compatible
  Fluxibri 2.1.0 → llm-d 0.5.0+ compatible (backward compat maintained)
  Fluxibri 3.0.0 → llm-d 0.8.0+ (breaking change from 0.5.0)
```

### **CHANGELOG Entry Format**

```markdown
## [2.0.0] - 2025-10-26

### Added
- Phase 1 MVP with steering vectors
- Worker metadata tags for discovery
- Graceful degradation for steering failures
- **llm-d Compatibility:** Verified with upstream v0.6.1

### Changed
- Error responses now RFC 7807 compliant
- Metadata always present in responses

### Compatibility
- **Minimum llm-d:** v0.5.0
- **Recommended llm-d:** v0.6.1
- **Breaking Changes:** None (full backward compatibility with v0.5.0+)
```

---

## 🚫 Anti-Patterns (What NOT to Do)

### ❌ **DO NOT**

```go
// ❌ BAD: Change llm-d structure
type LatentAdvice struct {
  Vector []float64  // Changed from float32!
  Gain   float32
}

// ❌ BAD: Remove llm-d required fields
type ServiceNode struct {
  ID   string
  Port int
  // Missing: Metadata from llm-d
}

// ❌ BAD: Hard-code version checks
if versionString == "0.6.0" {
  // Only works with exact version
}

// ❌ BAD: Rename llm-d error codes
const (
  ErrorSteeringFailed = "steering_not_found"  // Renamed from llm-d!
)

// ❌ BAD: Add breaking changes to shared config
type Config struct {
  // llm-d uses this field
  SteeringGain float32
  // NEW: Removed old field (breaking!)
}
```

### ✅ **DO**

```go
// ✅ GOOD: Extend with new optional fields
type LatentAdvice struct {
  Vector     []float32 `json:"vector"`
  LayerStart int       `json:"layer_start"`
  Gain       float32   `json:"gain"`
  // NEW: Optional Fluxibri extensions
  Confidence float32   `json:"confidence,omitempty"`
}

// ✅ GOOD: Use semver version checking
func IsCompatible(v string) bool {
  return semver.Compare(v, MinLLMDVersion) >= 0
}

// ✅ GOOD: Preserve llm-d error codes
const (
  // llm-d Required
  ErrCodeSteeringVectorNotFound = "steering_vector_not_found"
  
  // Fluxibri Extensions (namespaced)
  ErrCodeFluxibriEnergyLow = "fluxibri_energy_low"
)

// ✅ GOOD: Deprecation path
type Config struct {
  SteeringGain       float32 `json:"steering_gain"`
  SteeringGainV2     float32 `json:"steering_gain_v2,omitempty"`    // NEW
  // Still accept old field for backward compat
}
```

---

## 🔄 Contribution Flow (For Upstream PRs)

If Fluxibri improvements should go upstream:

```
1. Develop in Fluxibri
   ├── New feature passes all tests
   ├── No breaking changes
   └── Documented with examples

2. Extract generic part
   ├── Remove Fluxibri-specific code
   ├── Add upstream-compatible error handling
   └── Write upstream-style tests

3. Submit to llm-d upstream
   ├── Fork: github.com/llm-d/llm-d
   ├── Branch: feature/YOUR_FEATURE
   ├── PR: Clear description, references Fluxibri use case
   └── Review cycle

4. Merge back to Fluxibri
   ├── Update third_party/llm-d (git submodule)
   ├── Test with new upstream version
   └── Commit: "Sync upstream: feature/YOUR_FEATURE"
```

**Example Upstream PR Description:**

```markdown
## [llm-d] Worker Metadata Tags for Steering Discovery

**What:**
Add optional metadata tags to ServiceNode for dynamic worker filtering
(steering capability, layer count, energy profile).

**Why:**
- Fluxibri uses this for steering-aware discovery
- General pattern applicable to any orchestrator
- Backward compatible (optional fields)

**How:**
- New optional `metadata.max_layers`, `metadata.steering_capable` fields
- `FilterByTag()` method for querying
- Preserves existing API

**Testing:**
- All existing tests pass
- New compatibility tests added
- Used in production by Fluxibri v2.0

**Refs:**
- Fluxibri tracking: https://github.com/[org]/fluxibri/issues/XXX
```

---

## 📊 Compatibility Status Tracking

### **COMPATIBILITY_STATUS.md** (Maintained Monthly)

```markdown
# Compatibility Status

## Current
- **Fluxibri Version:** 2.0.0
- **llm-d Version:** 0.6.1
- **Status:** ✅ COMPATIBLE
- **Last Sync:** 2025-10-26
- **Next Sync:** 2025-11-01

## Version Matrix
| Fluxibri | llm-d | Status | Breaking Changes |
|----------|-------|--------|------------------|
| 2.0.0 | 0.6.1 | ✅ | None |
| 2.0.0 | 0.6.0 | ✅ | None |
| 2.0.0 | 0.5.0 | ✅ | None |
| 2.0.0 | 0.4.0 | ❌ | Metadata schema |

## Known Issues
- None currently

## Pending Features (llm-d upstream)
- [llm-d PR #123] Worker metadata tags (in review)

## Recent Changes
- 2025-10-26: Added steering_capable, max_layers to metadata schema
- 2025-10-20: Verified error code compatibility
```

---

## 🎯 Checklist for New Features

Before shipping a feature that touches compatibility:

- [ ] Feature uses existing llm-d interfaces (no changes to those)
- [ ] New fields are optional and namespaced (`fluxibri_*`)
- [ ] Error codes preserve llm-d naming (no renames)
- [ ] Backward compatibility tested with Min llm-d version
- [ ] Changelog entry includes llm-d compatibility note
- [ ] Code review includes upstream compatibility check
- [ ] Monthly sync includes this feature in compatibility matrix
- [ ] If breaking: Issue created upstream, deprecation path defined

---

## 📚 References

### Internal
- `DECISIONS_2025-10-26.md` - Strategic decisions that led to this doc
- `WARP_CORE_STEERING_VECTORS_INTEGRATION.md` - Phase 2 Warp integration
- `AGENTS.md` - General contribution guidelines

### External
- [Semantic Versioning 2.0.0](https://semver.org/)
- [GitHub Submodule Guide](https://git-scm.com/book/en/v2/Git-Tools-Submodules)
- [llm-d Repository](https://github.com/llm-d/llm-d) (upstream)
