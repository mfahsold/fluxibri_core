*A hummingbird tests new winds, sharpening its flight for the next
journey.*

# # 1 User Stories

# ## 1.1 End-user Stories

  -------------------------------------------------------------------------
  ID         Story         Acceptance Criteria
  ---------- ------------- ------------------------------------------------
  EU-1       As a mobile   P90 latency ≤200 ms on 4‑G, Energy \<300 mJ
             sales rep, I  
             want answers  
             under 200 ms  
             so that my    
             offline pitch 
             runs          
             smoothly.     

  EU-2       As a privacy  AES‑256 logs with a zero‑knowledge toggle
             advocate, I   
             want chat     
             logs          
             encrypted so  
             that we       
             comply with   
             GDPR.         

  EU-3       As a lawyer,  Graph trace exportable as JSON‑LD
             I want        
             citation      
             paths to      
             check         
             quoting.      

  EU-4       As a tech     Lizard attention, memory O(n)
             journalist, I 
             want 32 k     
             token         
             contexts so   
             that I can    
             analyse long  
             texts.        

  EU-5       As an edge    CLI flag `--power-budget=<mJ>` or GUI switch
             operator, I   
             want a power  
             toggle so the 
             battery       
             lasts.        
  -------------------------------------------------------------------------

# ## 1.2 Technical Stories

  ------------------------------------------------------------------------
  ID      Story          Acceptance Criteria
  ------- -------------- -------------------------------------------------
  T-1     As an ML       ΔCosSim ≤0.02 vs. original
          engineer, I    
          want perfect   
          Y/CbCr         
          roundtrips so  
          recall stays   
          high.          

  T-2     As DevOps, I   `nvmlDeviceGetPowerUsage` integrated
          want NVML      
          metrics so     
          tokens per     
          joule are      
          visible.       

  T-3     As a backend   Loader scripts for both datasets
          dev, I want    
          HotpotQA and   
          NQ loaders so  
          multi-hop QA   
          is tested.     

  T-4     As a RAG       A/B framework with KG²RAG adaptor
          researcher, I  
          want KG²RAG    
          comparison so  
          recall gains   
          are proven.    

  T-5     As a CUDA      Working cuFFT R2R pipeline
          developer, I   
          want cuFFT     
          real‑to‑real   
          IDCT so        
          residuals      
          decode on GPU. 
  ------------------------------------------------------------------------

# # 2 Derived System Requirements

  Category       Requirement                                        Source
  -------------- -------------------------------------------------- --------
  Functional     API parameter `power_budget_mJ` with toggle mode   EU‑5
                 AES encryption for the session DB                  EU‑2
                 Graph trace export as JSON‑LD                      EU‑3
                 Benchmark loaders for HotpotQA & NQ                T‑3
  Quality        Recall loss ≤2 % after YCbCr roundtrip             T‑1
                 Token/Joule monitoring via NVML                    T‑2
                 P90 latency ≤200 ms at 4‑G                         EU‑1
  Architecture   KG²RAG compatibility layer                         T‑4
                 cuFFT R2R pipeline                                 T‑5
                 32 k context support (Lizard)                      EU‑4

# # 3 Updated Architecture

``` mermaid
flowchart TB
    subgraph Offline Encoder
        E0[Raw Embeddings] -->|PCA| E1[Y (top‑k)]
        E0 --> E2[Residual]
        E2 -->|4:2:0 + DCT| E3[Cb/Cr Quant]
        E1 & E3 -->|Mux| E4[Memvid MP4]
    end
    subgraph Online Retrieval
        Q[User Query] --> Q1[Query Emb]
        Q1 --> R1[ANN-Search Y]
        R1 -->|Top-K| R2{Need Refinement?}
        R2 -->|Yes| R3[nvJPEG Dec YCbCr]
        R3 --> R4[cuFFT IDCT ➜ Full Vec]
        R4 --> R5[Re-rank]
        R2 -->|No| R5
        R5 --> R6[Graph Trace (JSON‑LD)]
    end
    subgraph LLM Engine
        C1[CAG KV-Preload Y] --> D1[Decoder KV]
        R6 --> D2[Context Builder]
        D2 --> LLM[Fluxibri-LLM]
    end
    P1[Power Monitor NVML] --> Ctrl[QoS Governor]
    Ctrl --budget--> Online Retrieval
    Ctrl --budget--> LLM Engine
```

# # 4 Pseudocode Snippets

``` python
# Power-aware scheduler
budget_mJ = os.getenv("POWER_BUDGET", 300)
while True:
    power_now = nvmlDeviceGetPowerUsage(gpu_handle) / 1e3  # Watt
    if power_now * avg_latency_ms > budget_mJ / 1000:
        refine = False
        quant_level = 8
    else:
        refine = True
        quant_level = 4
    qos_queue.put((refine, quant_level))
    sleep(0.25)
```

``` python
# Retrieval worker
refine, ql = qos_queue.get()
y_vec = ann_search(query_emb)
if refine:
    full_vec = gpu_decode_frame(mp4_chunk, quant=ql)
    reranked = faiss_refine(y_vec, full_vec)
else:
    reranked = y_vec
graph_trace = export_json_ld(reranked.ids)
return graph_trace, documents
```

# # 5 Concept Overview v0.3

1.  **User-story-driven scope**: five end-user and five technical
    stories define clear acceptance criteria.
2.  **New features**: power budgeting API, encrypted chat store, graph
    trace export, HotpotQA/NQ loaders.
3.  **Architecture**: QoS governor polls NVML; GPU path uses nvJPEG and
    cuFFT; Graph-RAG works with KG²RAG.
4.  **Data layout**: embeddings stored as Memvid MP4 with YCbCr 4:2:0.
5.  **Benchmarks**: evaluate recall, latency and tokens per joule on
    HotpotQA and NQ.
6.  **Next steps**: implement power governor, security layer and graph
    trace UI badge.

**Takeaway:** This extension steers Fluxibri toward a power-aware,
verifiable RAG engine that caters directly to user jobs.
