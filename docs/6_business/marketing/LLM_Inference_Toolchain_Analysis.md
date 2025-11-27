*A watchful hummingbird surveys the buzzing field of on-device LLM
runtimes.*

Fluxibri is entering a crowded but still-fluid niche: local LLM
inference where users demand **privacy, low latency, and very low energy
per token**. The present toolchain landscape can be grouped into three
overlapping camps---ultra-light LLM-only libraries,
sparsity/quantisation-centred CPU engines, and general-purpose
compilers/runtimes. None of them yet delivers a **single, cross-device
SDK that (a) auto-selects the optimal kernel path at run-time, (b)
exposes unified APIs for both transformer and non-transformer models,
and (c) couples energy budgeting to quality-of-service (QoS)**. That
white space is Fluxibri's opportunity.

# # 1  Competitive snapshot (strength-of-record)

  -------------------------------------------------------------------------
  Bucket            Representative    Core value-prop   Notable gaps
                    project                             
  ----------------- ----------------- ----------------- -------------------
  **LLM-only,       **Llama.cpp** --  Tiny binary, zero No GPU
  minimalist**      header-only C/C++ external deps     auto-offload; model
                    inference with                      formats limited to
                    1.5- to 8-bit                       GGUF
                    quantisation and                    
                    hand-written                        
                    SIMD/NEON kernels                   

                    **GPT4All** --    One-command       Thin optimisation
                    drop-in CLI/py    install           layer; no scheduler
                    lib for fully                       
                    offline CPU                         
                    inference                           

  **Sparsity / CPU  **DeepSparse** -- Best-in-class     Paid tiers; x86
  accelerators**    SparseGPT + INT8  sparse GEMM       focus
                    gives 14×                           
                    speed-up on Xeon                    

  **Universal       **MLC LLM** --    Single build      Build latency;
  on-device         TVM-based AOT     yields            limited runtime
  compilers**       compilation to    multi-backend     re-tuning
                    Apple Metal,      binaries          
                    Vulkan, x86 AVX,                    
                    etc.                                

                    **Apache TVM** -- Cross-HW autotune Requires tuning
                    autotuner                           time/measurements
                    searches HW                         
                    schedules                           
                    automatically                       

  **Plugin-style    **ONNX Runtime**  Broad op coverage Lacks per-token
  runtimes**        -- INT8/BF16                        power budgeting
                    quant, pluggable                    
                    EPs for CPU & GPU                   

                    **OpenVINO™** --  Deep Intel HW     Intel-only
                    post-training     hooks             acceleration
                    quant for Intel                     
                    CPUs, iGPUs, VPUs                   

                    **TensorRT** --   Peak perf/W on    NVIDIA lock-in
                    FP16/INT8 kernels NVIDIA            
                    with DLA/GPU                        
                    fallback                            

  **Mobile edge     **TensorFlow      Ubiquitous in     Limited to TF graph
  stacks**          Lite** --         Android           formats
                    post-training &                     
                    dynamic INT8/FP16                   
                    for ARM/MCU                         

                    **PyTorch         Smooth path from  Immature
                    Mobile** -- AOT + PyTorch training  Vulkan/Metal
                    NNAPI/Core ML;                      back-ends
                    per-channel INT8                    

  **User-friendly   **Ollama** --     Great UX          Thin optimisation
  wrappers**        GUI/CLI;                            layer
                    auto-downloads &                    
                    quantises models                    
                    for Mac/Linux, no                   
                    cloud needed                        
  -------------------------------------------------------------------------

# # 2  White-space opportunities for Fluxibri

# ## 2.1 Energy-adaptive scheduling layer

None of the above runtimes lets an **application set an energy budget
per request** (e.g. "≤ 300 mJ, respond within 200 ms"). Fluxibri could
integrate real-time power telemetry and dynamically choose quant level,
batch size or device placement to stay within budget.

# ## 2.2 Unified model container + dispatcher

A hybrid container (think **GGUF + ONNX metadata plus per-backend
calibration tables**) could let the same file deploy to CPU-only
Raspberry Pi, Apple M-series Metal, or x86 + dGPU without rebuilds.

# ## 2.3 Incremental sparsity/quant tool-chain

DeepSparse demonstrates big wins but requires **offline sparsity
fine-tuning**. Fluxibri could ship a background calibration service that
incrementally sparsifies/quantises models based on real workload traces.

# ## 2.4 Privacy & audit guarantees

Ollama champions local privacy but stores chat history in plain-text.
Fluxibri can differentiate with **encrypted swap + verifiable build
hashes**.

# ## 2.5 Developer experience

MLC LLM compile cycles can be minutes. Provide **hot-reload kernels**
and **WebAssembly SIMD preview** for instant iteration.

# ## 2.6 Blue‑Ocean competitive canvas

*A hummingbird spies open skies where others circle below.*

Fluxibri's research highlights a conspicuous gap: no incumbent combines
**true cross‑device reach** (CPU ⇄ GPU ⇄ mobile) **and** real‑time,
energy‑aware scheduling. Plotting rival engines on these two orthogonal
axes leaves the upper‑right quadrant empty---our blue ocean.

# ### 2.6.1 Quadrant map

  --------------------------------------------------------------------------------------
  Quadrant             High cross‑device?   Energy‑adaptive?   Occupants
  -------------------- -------------------- ------------------ -------------------------
  **I --- Blue Ocean** ✓                    ✓                  **Fluxibri (target)**

  II                   ✗                    ✓                  *DeepSparse* (only CPU,
                                                               sparsity can lower watts
                                                               but lacks live budgeting)

  III                  ✗                    ✗                  *Llama.cpp* (CPU only
                                                               unless rebuilt for
                                                               CUDA/MPS) •
                                                               *GPT4All* (offline CPU
                                                               focus)

  IV                   ✓                    ✗                  *MLC LLM* (cross‑device
                                                               AOT, compile‑time only) •
                                                               *ONNX Runtime* (plugin
                                                               EPs) • *OpenVINO™* (Intel
                                                               CPUs + iGPUs) •
                                                               *TensorRT* (GPU/DLA) •
                                                               *TensorFlow Lite*
                                                               (ARM/MCU) • *PyTorch
                                                               Mobile* (prototype
                                                               Vulkan/NNAPI) •
                                                               *Apache TVM* (offline
                                                               auto‑tuning) •
                                                               *Ollama* (GUI wrapper)
  --------------------------------------------------------------------------------------

> **Interpretation:** competitors cluster either on the left (narrow
> device scope), the bottom (static optimisation), or both. Fluxibri
> aims to occupy the vacant upper‑right by unifying device targets *and*
> closing the feedback loop on power.

# ### 2.6.2 Differentiation matrix

  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Feature / Engine         Llama.cpp   DeepSparse   MLC LLM   ONNX RT   OpenVINO        TensorRT      TVM        TFLite       PyTorch Mobile   Ollama       **Fluxibri**
  ------------------------ ----------- ------------ --------- --------- --------------- ------------- ---------- ------------ ---------------- ------------ --------------
  Multi‑arch CPU + GPU     ✗ (manual   ✗            ✗         ✓         Intel‑only      NVIDIA‑only   ✓ (after   ✓            ✓ (prototype)    ✗            **✓**
  **auto‑selection**       flag)                                                                      tuning)                                               

  Mobile NNAPI/Core ML     ✗           ✗            ✓         ✗         ✗               ✗             ✗          ✓            ✓                ✗            **✓**
  out‑of‑box                                                                                                                                                

  Live **energy budget     ✗           ✗            ✗         ✗         ✗               Exposed       ✗          ✗            ✗                ✗            **✓**
  API** (e.g. 300 mJ cap)                                                               driver cap                                                          
                                                                                        only                                                                

  Unified container        GGUF‑only   ONNX         TVM JSON  ONNX      IR + blob       ONNX          Relay/IR   FlatBuffer   TorchScript      Mix          **✓**
  (GGUF + ONNX metadata)                                                                                                                                    

  Incremental sparsity /   ✗           Offline      ✗         ✗         POT (offline)   ✗             AutoTVM    ✗            ✗                ✗            **✓**
  quant in **background**              sparsify                                                       search                                                

  Encrypted swap &         ✗           ✗            ✗         ✗         ✗               ✗             ✗          ✗            ✗                Plain‑text   **✓**
  verifiable binaries                                                                                                                          history      

  Hot‑reload kernels       ✗           ✗            Compile   ✗         ✗               ✗             Requires   ✗            Prototype Only   ✗            **✓**
  (\< 1 s)                                          minutes                                           retune                                                

  GUI / CLI for end‑users  ✗           ✗            ✗         ✗         ✗               ✗             ✗          ✗            ✗                ✓            Planned
  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------

*Takeaway: the blue ocean beckons---Fluxibri can lead with an adaptive
runtime that spans every device class.*

# # 3  Recommended action plan

# ## 3.1 Technical roadmap

1.  **Energy-aware runtime kernel** (Q4 2025 prototype).
2.  **Container spec v0.1** wrapping weights + multi-EP calibration
    (open-sourced for adoption).
3.  Integrations: ONNX-EP for CPU/GPU, Metal Performance Shaders,
    Vulkan-SPIR-V, plus a Llama.cpp shim for GGUF weights.
4.  **Auto-sparsifier daemon** leveraging SparseGPT algorithms with
    opt-out telemetry.

# ## 3.2 Go-to-market

-   **Early-access SDK** for indie mobile devs; bundle demo with
    turbo-mode vs eco-mode toggle.
-   Partner with **single-board-computer vendors** (Raspberry Pi, Jetson
    Nano) to ship pre-optimised models.

# ## 3.3 Benchmarks & proof-points

-   Publish open benchmark harness comparing **queries-per-joule**
    against DeepSparse and TensorRT.
-   Highlight encrypted-swap privacy versus Ollama's plain-text store.

------------------------------------------------------------------------

*Takeaway: the field is vibrant yet fragmented. Fluxibri can soar by
uniting kernels, containers and energy metrics in one nimble runtime.*
