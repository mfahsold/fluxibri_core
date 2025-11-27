# Local Hardware Performance

Fluttering from node to node, our hummingbird stack shows different
speeds on each perch. This page captures real-world token rates and
energy notes so you know what to expect.

# # Measured token throughput

  Hardware                  Backend     Model        Tokens/s   First token
  ------------------------- ----------- ------------ ---------- -------------
  Intel i7‑7500U CPU        llama.cpp   Phi‑1.5      \~5--10    \~2 s
  AMD 7540U CPU             llama.cpp   Mistral‑7B   \~8--12    \~3 s
  RTX 4090 GPU              vLLM        Mistral‑7B   \~60       \<1 s
  CPU-only Raspberry Pi 5   llama.cpp   TinyLlama    \<2        \~4 s
  Ryzen 9 5900X CPU         llama.cpp   Phi‑1.5      12         \~1.5 s
  RTX 3080 GPU              vLLM        Mistral-7B   55         \<0.6 s

*Historical note:* The Raspberry Pi 5 figures used **TinyLlama** before
Gemma‑3n became the default micro model.

These numbers stem from internal tests and match the existing [vLLM vs
llama.cpp](vllm_vs_llamacpp.md) benchmark. Larger models on CPU drop
below 5 tokens/s, while a high-end GPU nearly doubles throughput.

# # Application speed targets

Sipping nectar, different users need different flow. A smooth chat
experience calls for **\~10--20 tokens/s**, while coding assistants push
closer to **30+ tokens/s**. Batch jobs or research summaries can
tolerate slower output so long as the queue keeps moving.

  -----------------------------------------------------------------------
  Scenario                Desired tokens/s        Notes
  ----------------------- ----------------------- -----------------------
  Casual Q&A              5--10                   Few prompts per day,
                                                  latency less critical

  Live chat / demos       10--20                  Should feel like real
                                                  conversation

  Coding assistant        30--50                  Frequent, short
                                                  completions

  Batch summarisation     5+                      Throughput more
                                                  important than instant
                                                  response
  -----------------------------------------------------------------------

# # Worker roles and power cost

  Worker      Typical device   Tokens/s   kWh per 100 tokens
  ----------- ---------------- ---------- --------------------
  **Micro**   Raspberry Pi 5   \<2        \~0.005
  **Small**   Laptop CPU       5--12      \~0.03
  **Big**     Desktop GPU      35--60     \~0.08

The kWh values are rough averages from repeated runs. They help the
Energy Manager decide when to wake a GPU worker or keep a job on
CPU-only nodes.

# # Energy snapshots

Running a small worker on CPU alone sips about **0.1 kWh** over a
typical day. Firing up a GPU worker for heavy tasks can raise daily use
to **\~1 kWh**, but scheduling it during solar peaks keeps the bill low.
See [Energy Manager](../concepts/EnergyManager.md) for mode switching
details.

**Sample day profiles**

  Mode                     CPU kWh   GPU kWh   Pi kWh   Total kWh
  ------------------------ --------- --------- -------- -----------
  Light usage (CPU only)   \~0.08    0         0.04     \~0.12
  Mixed, GPU 2h/day        \~0.36    \~0.50    0.04     \~0.90
  Heavy, GPU 8h/day        \~0.24    \~1.20    0.04     \~1.48

These values assume typical laptop and desktop power draws. A balcony PV
panel around 800 W can fully cover the mixed scenario.

# # Hardware tips

-   **High-end GPU** (RTX 4080+) for coding or heavy research jobs;
    expect \~60 tokens/s with a 7B model.
-   **Mid-range GPU or strong CPU** for general knowledge work; 10--20
    tokens/s is sufficient.
-   **Low-power nodes** (Raspberry Pi or tiny PCs) handle lightweight
    prompts but trade speed for efficiency.

Measure your own kit and update the numbers here so the Energy Manager
can schedule workers wisely. Suggested setups for each persona live in
[Hardware Recommendations](../concepts/Hardware_Recommendations.md).

# # Takeaway

Benchmark your hardware regularly to see how fast each node hums. Keep
small tasks on CPUs, wake GPUs only when the energy forecast looks
bright, and capture the numbers so future optimisation becomes easier.

# # Redis pipelining results

A quick flutter through our queue revealed a simple tweak: batching
`Publish` calls with a Redis pipeline. On the demo system this boosted
token updates from roughly **300** to **1600** operations per second.

Takeaway: pack your tokens before sending them down the line and the
worker sings much faster.
