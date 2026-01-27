---
title: "Hybrid Laptop Workflow"
summary: "Guide for switching a development laptop (e.g., Qualcomm Snapdragon X Elite) between 'Cluster Worker' and 'Local Master' modes."
updated: 2026-01-26
---

# Hybrid Laptop Workflow

This guide describes how to use a high-spec laptop (e.g., 32GB+ RAM, Snapdragon X Elite/Adreno GPU) in a dual-role capacity within the Fluxibri ecosystem.

## The Concept

A developer laptop often needs to serve two distinct purposes:

1.  **Cluster Worker Mode (Connected):** When at home/office, the laptop joins the main K3s cluster to contribute its compute resources (RAM/CPU/GPU) to the production pool.
2.  **Local Master Mode (Disconnected):** When "on the road" or developing offline, the laptop runs a self-contained, lightweight Fluxibri stack for testing and development.

## Modes Explained

### Mode A: Cluster Worker

* **State:** `k3s-agent` service is **RUNNING**.
* **Stack:** Local Docker Compose stack is **STOPPED** to free resources.
* **Role:** The laptop appears as a node in `kubectl get nodes` (e.g., `laptop-worker`).
* **Workload:** Runs `llama-box-worker` pods using RPC for Distributed inference or standalone models on the Adreno GPU.
* **GPU:** Adreno GPU is managed by the `qualcomm-device-plugin` for cluster-wide allocation.

### Mode B: Local Master

* **State:** `k3s-agent` service is **STOPPED**.
* **Stack:** Docker Compose stack is **RUNNING**.
* **Role:** The laptop is a standalone island.
* **Workload:** Runs `llama-box` (Server), `open-webui`, and potentially a lightweight `litellm` instance directly via Docker or individual binaries.
* **Ports:** Internal services on Port 8080 (llama-box) and Port 4000 (LiteLLM).

## Switching Modes

We provide `make` targets and scripts to toggle between these states.

### To Enable Local Dev Mode (Disconnect from Cluster)

```bash
# Stop k3s agent
sudo systemctl stop k3s-agent

# Start local stack (example using llama.cpp)
./scripts/ops/start-local-llm.sh
```

### To Enable Worker Mode (Join Cluster)

```bash
# Stop any local LLM processes
./scripts/ops/stop-local-llm.sh

# Start k3s agent
sudo systemctl start k3s-agent
```

## Configuration

### Local Stack Profile

The local stack uses a "lowered" profile suitable for 32GB RAM:

* **Models:** `fluxibri-micro` (0.5b CPU) or `fluxibri-small` (7b GPU).
* **UI:** Open WebUI (localhost:3000).

### K3s Agent Config

Ensure your `/etc/rancher/k3s/config.yaml` is configured with the cluster token and the master node endpoint (`server: https://<master-ip>:6443`).

## Troubleshooting

* **Port Conflicts:** Check for lingering processes on port 8080 (llama-box) or 4000 (LiteLLM).
* **GPU Visibility:** Verify hardware visibility with `qualcomm-device-plugin` logs if worker mode is active but GPU resources aren't showing in `kubectl describe node`.
