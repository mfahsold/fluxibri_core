---
title: Memory Requirements
summary: RAM and VRAM guidelines for each worker tier and model.
updated: 2026-11-29
---

*A small beat of wings keeps our nodes aloft.*

## Worker tiers

*A gentle hover sorts our tiers.*

- **worker_micro** – Raspberry Pi 4 or similar board with **8 GB RAM**. Runs sub‑1 GB quantised models like **Gemma‑3n E2B**.
- **worker_small** – General-purpose machine with **8 GB RAM** or more. Handles **Phi‑1.5**.
- **worker_big** – High‑performance node with **32 GB RAM** or more and optionally a GPU for **Mistral‑7B** and larger weights.

## Model memory usage

*A light breeze keeps weights lean.*

A 7B model needs roughly **4 GB** for the first prompt. Without the KV cache, concurrent requests can spike to **8 GB**. Enabling caching keeps the worker near **4 GB**.

Models like TinyLLaMA and Phi‑1.5 fit in under **2 GB** when quantised to 4‑bit. Memory‑mapped loading avoids draining RAM on laptops.

Set `LLAMA_GPU_LAYERS` around `20` to offload part of a 7B model to a GPU with **8 GB VRAM**. Mistral‑7B performs best on GPUs with about **7 GB VRAM** or more.

## Takeaway

*May our hummingbird stay swift.*

Match the worker tier to the available RAM and VRAM so our hummingbird cluster stays nimble.
