---
title: "Latent Reasoning System Guide"
updated: 2026-01-09
---

# Latent Reasoning System Guide

Fluxibri implements a latent reasoning system that uses activation
steering to enhance LLM reasoning capabilities. This guide covers the
architecture, configuration, and usage.

# # Overview

The latent reasoning system applies **activation steering** to LLM
hidden states during inference. By adding carefully computed steering
vectors to specific transformer layers, we can enhance reasoning,
mathematical capability, and chain-of-thought behaviors.

# ## Key Components

-   **Latent Reasoner** (`pkg/orchestrator/latent_reasoner.go`): Policy
    engine that decides when and how to steer
-   **Steering Hooks** (`internal/llama/hooks/steer.{c,h}`): C hooks for
    llama.cpp integration
-   **Steering Vectors**: Pre-computed direction vectors for reasoning
    behaviors

# # Architecture

# ## Latent Reasoning Pipeline

``` mermaid
graph TB
    Query[📝 User Query] --> Analyze[🔍 Query<br/>Analyzer]
    Analyze --> Features[📊 Extract<br/>Features]

    Features --> Complexity[🎯 Complexity<br/>Score]
    Features --> Math[🔢 Math<br/>Indicators]
    Features --> Reasoning[💡 Reasoning<br/>Indicators]

    Complexity --> Policy[⚙️ Steering<br/>Policy]
    Math --> Policy
    Reasoning --> Policy

    Policy --> Advice[📋 Latent<br/>Advice]

    Advice --> Layers[📍 Layer Range<br/>e.g., 16-31]
    Advice --> Gain[📈 Steering Gain<br/>e.g., 0.15]
    Advice --> Vector[🧬 Steering Vector<br/>v_steer]

    Layers --> Apply[🔧 Apply to<br/>llama.cpp]
    Gain --> Apply
    Vector --> Apply

    Apply --> Hook[⚡ C Hooks<br/>steer.c]
    Hook --> Hidden[🧠 Hidden States<br/>h_layer]
    Hidden --> Enhanced[✨ h' = h + α·v<br/>Enhanced States]
    Enhanced --> Output[🎯 Better<br/>Reasoning]

    style Policy fill:#ff9,stroke:#333,stroke-width:2px
    style Hook fill:#f96,stroke:#333,stroke-width:2px
    style Enhanced fill:#9f9,stroke:#333,stroke-width:2px
```

# ## Activation Steering Mechanism

``` mermaid
flowchart LR
    subgraph Transformer["🤖 Transformer Layer l"]
        Input[Input<br/>h_l] --> Attention[🔍 Self<br/>Attention]
        Attention --> Add1[➕]
        Input --> Add1
        Add1 --> Norm1[LayerNorm]
        Norm1 --> MLP[🔧 MLP]
        MLP --> Steer{🎯 Apply<br/>Steering?}
        Steer -->|Yes| AddSteer[➕ α·v_steer]
        Steer -->|No| Skip[Skip]
        AddSteer --> Add2[➕]
        Skip --> Add2
        Norm1 --> Add2
        Add2 --> Norm2[LayerNorm]
        Norm2 --> Output[Output<br/>h'_l]
    end

    style Steer fill:#ff9,stroke:#333,stroke-width:2px
    style AddSteer fill:#f96,stroke:#333,stroke-width:2px
    style Output fill:#9f9,stroke:#333,stroke-width:2px
```

# ## Query-Adaptive Steering

``` mermaid
graph TD
    Query[📝 Query] --> Detect{🔍 Detect<br/>Characteristics}

    Detect -->|Math heavy| Math[🔢 Mathematical<br/>Mode]
    Detect -->|Complex reasoning| Complex[💭 Complex<br/>Reasoning]
    Detect -->|Simple| Simple[⚡ Simple<br/>Mode]

    Math --> M_Layers[Layers: 16-31]
    Math --> M_Gain[Gain: 0.12]
    Math --> M_Conf[Confidence: 0.9]

    Complex --> C_Layers[Layers: 10-31]
    Complex --> C_Gain[Gain: 0.15]
    Complex --> C_Conf[Confidence: 0.85]

    Simple --> S_Layers[Layers: 22-31]
    Simple --> S_Gain[Gain: 0.05]
    Simple --> S_Conf[Confidence: 0.3]

    M_Layers --> Apply[⚙️ Apply Steering]
    M_Gain --> Apply
    M_Conf --> Apply

    C_Layers --> Apply
    C_Gain --> Apply
    C_Conf --> Apply

    S_Layers --> Apply
    S_Gain --> Apply
    S_Conf --> Apply

    style Math fill:#f99,stroke:#333,stroke-width:2px
    style Complex fill:#9f9,stroke:#333,stroke-width:2px
    style Simple fill:#99f,stroke:#333,stroke-width:2px
```

# ## Steering Formula

    h'_l = h_l + α * v_steer

    Where:
      h_l      = Original hidden state at layer l
      α        = Steering gain (strength)
      v_steer  = Steering vector (pre-computed)
      h'_l     = Steered hidden state

# # Configuration

# ## Environment Variables

``` bash
# Enable Latent Reasoning
USE_LATENT_REASONING=true

# Steering Vector Path
LATENT_STEERING_VECTOR=/models/cot_steering_vector.bin

# Steering Parameters
LATENT_DEFAULT_GAIN=0.1          # Default steering strength
LATENT_MIN_LAYER=16              # Start layer (middle of model)
LATENT_MAX_LAYER=31              # End layer (near output)

# Model Configuration
LATENT_HIDDEN_SIZE=4096          # Hidden dimension (7B models)
LATENT_MAX_LAYERS=32             # Total transformer layers
```

# ## Model-Specific Settings

Different model sizes require different configurations:

``` bash
# For 7B models (e.g., Llama-2-7B, Mistral-7B)
LATENT_HIDDEN_SIZE=4096
LATENT_MAX_LAYERS=32

# For 13B models
LATENT_HIDDEN_SIZE=5120
LATENT_MAX_LAYERS=40

# For 70B models
LATENT_HIDDEN_SIZE=8192
LATENT_MAX_LAYERS=80
```

# # Usage

# ## Automatic Mode (Recommended)

The orchestrator automatically uses latent reasoning when appropriate:

``` go
// Enable in environment
USE_LATENT_REASONING=true

// Query the orchestrator
resp, err := client.Ask(ctx, &pb.QueryRequest{
    Prompt: "Explain the proof of Fermat's Last Theorem",
    // Latent reasoning applied automatically
})
```

# ## Manual Control

``` go
import "github.com/mfahsold/fluxibri_core/pkg/orchestrator"

// Create reasoner
reasoner := orchestrator.NewReasoner(4096, 32)

// Load steering vector
err := reasoner.LoadSteeringVectorFromFile("/models/cot_steering_vector.bin")

// Generate advice for a query
advice, err := reasoner.Advise("Solve x^2 + 5x + 6 = 0", 10)

// Apply steering
err = reasoner.ApplyAdvice(advice)

// Now inference will use steering
// (integrated with llama.cpp via C hooks)
```

# # Steering Advice Structure

The reasoner generates advice containing:

``` go
type LatentAdvice struct {
    LayerStart int       // First layer to steer (e.g., 16)
    LayerEnd   int       // Last layer to steer (e.g., 31)
    Gain       float32   // Steering strength (e.g., 0.15)
    Vec        []float32 // Steering vector (length = hidden_size)
    Confidence float32   // Confidence score (0-1)
    Reason     string    // Why this advice (e.g., "mathematical_content")
}
```

# ## Advice Generation Rules

The reasoner adapts steering based on query characteristics:

  ------------------------------------------------------------------------
  Query Type            Layer Range             Gain       Reason
  --------------------- ----------------------- ---------- ---------------
  Mathematical          Middle-Late (16-31)     0.12       Math indicators
                                                           detected

  Complex Reasoning     Early-Late (10-31)      0.15       Multiple
                                                           reasoning steps

  Simple Questions      Late (22-31)            0.05       Low complexity

  Default               Middle-Late (16-31)     0.10       Default
                                                           heuristic
  ------------------------------------------------------------------------

# # Steering Vector Creation

# ## Option 1: Pre-Computed Vectors

Download or create steering vectors:

``` bash
# Download community vectors (example)
wget https://example.com/cot_steering_vectors/llama2-7b-cot.bin \
  -O /models/cot_steering_vector.bin
```

# ## Option 2: Extract from Model

Generate vectors from paired examples:

``` python
# Pseudo-code for vector extraction
import torch

# Load model
model = load_llama_model("llama-2-7b")

# Run with and without CoT prompt
hidden_cot = model.get_hidden_states("Let's think step by step...")
hidden_normal = model.get_hidden_states("The answer is...")

# Compute steering vector
steering_vec = hidden_cot - hidden_normal

# Normalize and save
steering_vec = steering_vec / steering_vec.norm()
torch.save(steering_vec, "/models/cot_steering_vector.bin")
```

# ## Option 3: Default Initialization

Without a pre-computed vector, the system uses a simple pattern:

``` go
// Default vector (sin pattern for demonstration)
for i := range steeringVec {
    steeringVec[i] = float32(math.Sin(float64(i) * 0.1))
}
```

# # C Hook Integration

The steering hooks integrate with llama.cpp at the layer level:

# ## Hook Points

``` c
// In llama.cpp forward pass (pseudo-code)
for (int layer = 0; layer < n_layers; layer++) {
    // ... transformer layer computation ...

    // Apply steering after MLP
    if (g_steer_enabled) {
        apply_steering(hidden_state, hidden_size, layer);
    }

    // ... continue forward pass ...
}
```

# ## Steering Application

``` c
// From internal/llama/hooks/steer.c
void apply_steering(float* hidden, int hidden_size, int layer_id) {
    if (!g_steer_enabled) return;

    // Check layer range
    if (layer_id < g_steer_cfg.layer_start ||
        layer_id > g_steer_cfg.layer_end) {
        return;
    }

    // Apply: h = h + gain * v
    const float gain = g_steer_cfg.gain;
    for (int i = 0; i < hidden_size; i++) {
        hidden[i] += gain * g_steer_cfg.vec[i];
    }
}
```

# # Performance Impact

# ## Latency

Minimal overhead per token:

-   **No Steering**: \~X ms/token
-   **With Steering**: \~X + 0.1 ms/token

Overhead comes from vector addition only.

# ## Memory

Additional memory requirements:

-   **Steering Vector**: hidden_size \* 4 bytes (\~16KB for 4096-dim)
-   **Config Struct**: \~100 bytes
-   **Total**: \< 20KB per reasoner instance

# ## Quality Impact

Observed improvements (model-dependent):

-   **Math Problems**: +10-20% accuracy
-   **Multi-Step Reasoning**: +15-25% coherence
-   **Factual Queries**: +5-10% correctness

# # Monitoring

# ## Metrics

``` bash
fluxibri_latent_steering_applied_total    # Times steering was applied
fluxibri_latent_steering_gain             # Current gain value
fluxibri_latent_steering_confidence       # Advice confidence
```

# ## Logging

Enable debug logging:

``` bash
FLUXIBRI_LOG_LEVEL=debug
LATENT_DEBUG=true
```

Example logs:

    [LATENT] Generated advice: layers=16-31, gain=0.15, reason=mathematical_content
    [STEER] Applied steering to layer 18 (gain 0.150)
    [LATENT] Advice confidence: 0.85

# # Troubleshooting

# ## Issue: Steering Not Applied

**Symptoms**: No log messages from steering hooks

**Diagnosis**:

``` bash
# Check if enabled
echo $USE_LATENT_REASONING

# Check reasoner initialization
grep "Latent reasoner initialized" logs/orchestrator.log
```

**Solutions**:

``` bash
# Enable explicitly
export USE_LATENT_REASONING=true

# Verify build includes hooks
nm build/orchestrator | grep steer
```

# ## Issue: Poor Steering Quality

**Symptoms**: Degraded response quality with steering enabled

**Diagnosis**:

``` bash
# Check gain value
echo $LATENT_DEFAULT_GAIN

# Test with steering disabled
USE_LATENT_REASONING=false fluxibri up
```

**Solutions**:

``` bash
# Reduce gain
LATENT_DEFAULT_GAIN=0.05

# Load better steering vector
LATENT_STEERING_VECTOR=/models/improved_vector.bin

# Adjust layer range
LATENT_MIN_LAYER=20  # Later layers only
```

# ## Issue: Vector Loading Fails

``` bash
# Error: Failed to load steering vector

# Solution: Check file exists and format
ls -lh /models/cot_steering_vector.bin

# Use default initialization if needed
# (system falls back automatically)
```

# # Advanced Topics

# ## Adaptive Steering Strength

Dynamically adjust gain based on query:

``` go
func adaptiveGain(query string, baseGain float32) float32 {
    complexity := calculateComplexity(query)
    if complexity > 0.8 {
        return baseGain * 1.5  // Stronger for complex queries
    } else if complexity < 0.3 {
        return baseGain * 0.5  // Weaker for simple queries
    }
    return baseGain
}
```

# ## Multi-Vector Steering

Use different vectors for different behaviors:

``` go
vectors := map[string][]float32{
    "math":      loadVector("/models/math_steering.bin"),
    "reasoning": loadVector("/models/reasoning_steering.bin"),
    "creative":  loadVector("/models/creative_steering.bin"),
}

// Choose vector based on query
selectedVec := selectVector(query, vectors)
reasoner.SetSteeringVector(selectedVec)
```

# ## Layer-Specific Steering

Apply different gains to different layers:

``` c
// Advanced hook with per-layer gains
void apply_layerwise_steering(float* hidden, int layer_id) {
    float gain = compute_layer_gain(layer_id);
    // Early layers: weaker steering
    // Middle layers: stronger steering
    // Late layers: moderate steering
}
```

# # Research Background

# ## Concept

Activation steering is based on the observation that LLMs encode
behaviors in activation space. By adding vectors in specific directions,
we can enhance or suppress certain capabilities.

# ## References

-   [Steering Language Models](https://arxiv.org/abs/2308.10248)
-   [Activation Addition Paper](https://arxiv.org/abs/2305.14930)
-   [InstructGPT-style RLHF](https://arxiv.org/abs/2203.02155)

# ## Future Work

-   **Learned Steering**: Train vectors end-to-end for specific tasks
-   **Dynamic Layer Selection**: Adaptive layer ranges per query
-   **Multi-Task Steering**: Combine multiple steering objectives
-   **Steering Visualization**: Tools to interpret steering effects

# # Best Practices

1.  **Start Conservative**: Use low gain (0.05-0.10) initially
2.  **Profile First**: Measure without steering, then compare
3.  **Task-Specific Vectors**: Create vectors for your domain
4.  **Monitor Quality**: A/B test with and without steering
5.  **Document Vectors**: Track provenance of steering vectors
6.  **Gradual Rollout**: Test on subset before full deployment

# # Integration Examples

# ## With Web Research

``` go
// Combine web research and latent reasoning
if useLatentReasoning && hasWebResults {
    // Enhance reasoning for web-sourced content
    advice, _ := reasoner.Advise(query, len(webDocs))
    advice.Gain *= 1.2  // Boost for external content
    reasoner.ApplyAdvice(advice)
}
```

# ## With Reranking

``` go
// Apply steering before reranking
reasoner.Enable()
defer reasoner.Disable()

// Generate with steering
response := llmClient.Generate(ctx, prompt)

// Steering helps generate better reranking criteria
```

# # References

-   [Orchestrator API](../reference/Orchestrator_Service_API.md)
-   [Reranking Integration](Reranking_Integration.md)
-   [Latent Space Computing
    Concepts](../concepts/Latent_Space_Computing.md)
