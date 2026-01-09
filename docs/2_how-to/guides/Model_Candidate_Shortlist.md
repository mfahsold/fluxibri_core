---
title: "Model Candidate Shortlist (Q4 2025)"
updated: 2026-01-09
---

# Model Candidate Shortlist (Q4 2025)

Die folgende Tabelle fasst 50 aktuelle Open-Source-Modelle zusammen,
passend zu unseren Worker-Tiers. Die Gruppierung orientiert sich an den
Parametergrößen: **pico ≤ 3 B**, **micro 4‑8 B**, **mini 9‑20 B**, **big
≥ 20 B**. Für Tests empfiehlt sich, je Tier 3‑5 Modelle auszuwählen und
Benchmark + qualitative Sessionfahrten zu planen.

# # Pico (≤ 3 B)

  ------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Modell                                           Parameter                Fokus            Link
  ------------------------------------------------ ------------------------ ---------------- -----------------------------------------------------------------------
  meta-llama/Llama-3.2-1B-Instruct                 1 B                      General          https://huggingface.co/meta-llama/Llama-3.2-1B-Instruct
                                                                            assistant        

  meta-llama/Llama-3.2-3B-Instruct                 3 B                      General          https://huggingface.co/meta-llama/Llama-3.2-3B-Instruct
                                                                            assistant        

  google/gemma-2-2b-it                             2 B                      Multilingual     https://huggingface.co/google/gemma-2-2b-it
                                                                            chat             

  Qwen/Qwen2.5-1.5B-Instruct                       1.5 B                    EN/ZH assistant  https://huggingface.co/Qwen/Qwen2.5-1.5B-Instruct

  Qwen/Qwen2.5-1.5B-Chat                           1.5 B                    Chat tuned       https://huggingface.co/Qwen/Qwen2.5-1.5B-Chat

  microsoft/phi-2                                  2.7 B                    Logik &          https://huggingface.co/microsoft/phi-2
                                                                            Grundlagen       

  deepseek-ai/DeepSeek-Coder-V2-Lite-1.3B          1.3 B                    Coding           https://huggingface.co/deepseek-ai/DeepSeek-Coder-V2-Lite-1.3B

  deepseek-ai/DeepSeek-V2-Lite-1.3B                1.3 B                    General          https://huggingface.co/deepseek-ai/DeepSeek-V2-Lite-1.3B
                                                                            reasoning        

  TinyLlama/TinyLlama-1.1B-Chat-v1.0               1.1 B                    Fallback/chat    https://huggingface.co/TinyLlama/TinyLlama-1.1B-Chat-v1.0

  TinyLlama/TinyLlama-1.1B-32k-Instruct            1.1 B                    32k Kontext      https://huggingface.co/TinyLlama/TinyLlama-1.1B-32k-Instruct

  stabilityai/stablelm-3b-4e1t-instruct            3 B                      Assistant        https://huggingface.co/stabilityai/stablelm-3b-4e1t-instruct

  openaccess-ai-collective/smollm2-1.7b-instruct   1.7 B                    Energiesparend   https://huggingface.co/openaccess-ai-collective/smollm2-1.7b-instruct
  ------------------------------------------------------------------------------------------------------------------------------------------------------------------

# # Micro (4‑8 B)

  -----------------------------------------------------------------------------------------------------------------------------------------------------
  Modell                                     Parameter                Fokus           Link
  ------------------------------------------ ------------------------ --------------- -----------------------------------------------------------------
  meta-llama/Llama-3.1-8B-Instruct           8 B                      General         https://huggingface.co/meta-llama/Llama-3.1-8B-Instruct
                                                                      assistant       

  meta-llama/Llama-3.1-8B-Chat               8 B                      Chat            https://huggingface.co/meta-llama/Llama-3.1-8B-Chat

  mistralai/Mistral-7B-Instruct-v0.3         7 B                      Allrounder      https://huggingface.co/mistralai/Mistral-7B-Instruct-v0.3

  mistralai/Mistral-7B-v0.3                  7 B                      Base            https://huggingface.co/mistralai/Mistral-7B-v0.3

  mistralai/Mistral-Small-7B-Instruct-2409   7 B                      2024/25 Refresh https://huggingface.co/mistralai/Mistral-Small-7B-Instruct-2409

  Qwen/Qwen2.5-7B-Instruct                   7 B                      Multilingual    https://huggingface.co/Qwen/Qwen2.5-7B-Instruct
                                                                      assistant       

  Qwen/Qwen2.5-7B-Chat                       7 B                      Chat            https://huggingface.co/Qwen/Qwen2.5-7B-Chat

  Qwen/Qwen2.5-Coder-7B                      7 B                      Coding          https://huggingface.co/Qwen/Qwen2.5-Coder-7B

  google/gemma-2-7b-it                       7 B                      Google Chat     https://huggingface.co/google/gemma-2-7b-it

  deepseek-ai/DeepSeek-R1-Distill-7B         7 B                      Reasoning       https://huggingface.co/deepseek-ai/DeepSeek-R1-Distill-7B
                                                                      distill         

  deepseek-ai/DeepSeek-Coder-V2-6.7B         6.7 B                    Coding          https://huggingface.co/deepseek-ai/DeepSeek-Coder-V2-6.7B

  microsoft/Phi-3.5-mini-instruct            3.8 B                    Effizienter     https://huggingface.co/microsoft/Phi-3.5-mini-instruct
                                                                      Assistant       

  allenai/OLMo-7B-Instruct                   7 B                      OLMo Assistant  https://huggingface.co/allenai/OLMo-7B-Instruct

  NousResearch/Hermes-3-Llama-3.1-8B         8 B                      Roleplay &      https://huggingface.co/NousResearch/Hermes-3-Llama-3.1-8B
                                                                      Assistant       
  -----------------------------------------------------------------------------------------------------------------------------------------------------

# # Mini (9‑20 B)

  ------------------------------------------------------------------------------------------------------------------------------------------------
  Modell                                Parameter                Fokus                Link
  ------------------------------------- ------------------------ -------------------- ------------------------------------------------------------
  meta-llama/Llama-3.1-13B-Instruct     13 B                     General assistant    https://huggingface.co/meta-llama/Llama-3.1-13B-Instruct

  meta-llama/Llama-3.1-13B-Chat         13 B                     Chat                 https://huggingface.co/meta-llama/Llama-3.1-13B-Chat

  mistralai/Mistral-Nemo-12B-Instruct   12 B                     Allrounder           https://huggingface.co/mistralai/Mistral-Nemo-12B-Instruct

  mistralai/Mistral-Nemo-12B            12 B                     Base                 https://huggingface.co/mistralai/Mistral-Nemo-12B

  google/gemma-2-9b-it                  9 B                      Multilingual         https://huggingface.co/google/gemma-2-9b-it
                                                                 assistant            

  google/gemma-2-9b                     9 B                      Base                 https://huggingface.co/google/gemma-2-9b

  Qwen/Qwen2.5-14B-Instruct             14 B                     Assistant            https://huggingface.co/Qwen/Qwen2.5-14B-Instruct

  Qwen/Qwen2.5-14B-Chat                 14 B                     Chat                 https://huggingface.co/Qwen/Qwen2.5-14B-Chat

  Qwen/Qwen2.5-Coder-14B                14 B                     Coding               https://huggingface.co/Qwen/Qwen2.5-Coder-14B

  deepseek-ai/DeepSeek-V2-16B           16 B                     Reasoning            https://huggingface.co/deepseek-ai/DeepSeek-V2-16B

  deepseek-ai/DeepSeek-Coder-V2-16B     16 B                     Coding               https://huggingface.co/deepseek-ai/DeepSeek-Coder-V2-16B

  microsoft/Phi-3.5-medium-instruct     14 B                     Effizienter          https://huggingface.co/microsoft/Phi-3.5-medium-instruct
                                                                 Assistant            

  openbmb/MiniCPM3-12B                  12 B                     Multilingual/light   https://huggingface.co/openbmb/MiniCPM3-12B

  Snowflake/snowflake-arctic-instruct   13 B                     Wissensorientiert    https://huggingface.co/Snowflake/snowflake-arctic-instruct
  ------------------------------------------------------------------------------------------------------------------------------------------------

# # Big (≥ 20 B)

  ---------------------------------------------------------------------------------------------------------------------------------------------------
  Modell                                  Parameter                Fokus               Link
  --------------------------------------- ------------------------ ------------------- --------------------------------------------------------------
  meta-llama/Llama-3.1-70B-Instruct       70 B                     High-end assistant  https://huggingface.co/meta-llama/Llama-3.1-70B-Instruct

  meta-llama/Llama-3.1-70B-Chat           70 B                     Chat                https://huggingface.co/meta-llama/Llama-3.1-70B-Chat

  meta-llama/Llama-3.1-405B-Instruct      405 B                    State-of-the-art    https://huggingface.co/meta-llama/Llama-3.1-405B-Instruct
                                                                   (Lizenz beachten)   

  google/gemma-2-27b-it                   27 B                     Assistant           https://huggingface.co/google/gemma-2-27b-it

  google/gemma-2-27b                      27 B                     Base                https://huggingface.co/google/gemma-2-27b

  Qwen/Qwen2.5-32B-Instruct               32 B                     High-capacity       https://huggingface.co/Qwen/Qwen2.5-32B-Instruct
                                                                   assistant           

  Qwen/Qwen2.5-72B-Instruct               72 B                     Large assistant     https://huggingface.co/Qwen/Qwen2.5-72B-Instruct

  deepseek-ai/DeepSeek-V3                 37 B\*                   Reasoning/agentic   https://huggingface.co/deepseek-ai/DeepSeek-V3

  deepseek-ai/DeepSeek-R1                 37 B\*                   Deep reasoning      https://huggingface.co/deepseek-ai/DeepSeek-R1

  mistralai/Mistral-Large-Instruct-2407   123 B                    High-end instruct   https://huggingface.co/mistralai/Mistral-Large-Instruct-2407
  ---------------------------------------------------------------------------------------------------------------------------------------------------

\* DeepSeek V3/R1 nutzen Mixture-of-Experts -- effektive Kapazität
\~37 B, benötigen aber Hochleistungs-GPUs.

# # Empfohlene nächsten Schritte

1.  Pro Tier 3‑5 Modelle auswählen und mit unseren QuickEval-Playbooks
    testen (TTFT, Tokens/s, Warp-Core-Synergie, Halluzinationsquote).
2.  Ergebnisse in der Model-Matrix dokumentieren und bei Bedarf in
    `model_env` integrieren.
3.  Für Big-Tier-Tests Hardwarebudget und Lizenzbedingungen (z. B.
    Llama-3.1-405B) prüfen.
4.  Die Liste mindestens einmal pro Quartal gegen aktuelle Benchmarks
    (LMSys, Alvin's Arena, HuggingFace Open LLM Leaderboard)
    verifizieren.

Feedback oder Ergänzungen gern per PR oder im Model-Stream im Backlog
anstoßen.
