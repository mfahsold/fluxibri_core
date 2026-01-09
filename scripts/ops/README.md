---
title: ""
updated: 2026-01-09
---

Pre-pull scripts
================

This folder contains operational scripts used during development and testing. 

prepull-models.sh
-----------------
Small helper script to pre-pull models to Ollama containers in the kubeai-system namespace to avoid cold-start latencies when KubeAI creates pods on demand.

Usage:
  MODELS=("qwen2.5:3b-instruct-q4_K_M" "qwen2.5:7b-instruct") NAMESPACE=kubeai-system ./prepull-models.sh

It will iterate over Ollama pods and issue `ollama pull` for each model in MODELS.
