---
title: "Hybrid Laptop Workflow"
summary: "Guide for switching a development laptop between 'Cluster Worker' and 'Local Master' modes."
updated: 2025-11-20
---

# Hybrid Laptop Workflow

This guide describes how to use a high-spec laptop (e.g., 32GB+ RAM) in a dual-role capacity within the Fluxibri ecosystem.

## The Concept

A developer laptop often needs to serve two distinct purposes:

1.  **Cluster Worker Mode (Connected):** When at home/office, the laptop joins the main K3s cluster to contribute its compute resources (RAM/CPU/GPU) to the production pool.
2.  **Local Master Mode (Disconnected):** When "on the road" or developing offline, the laptop runs a self-contained, lightweight Fluxibri stack for testing and development.

## Modes Explained

### Mode A: Cluster Worker
*   **State:** `k3s-agent` service is **RUNNING**.
*   **Stack:** Docker Compose stack is **STOPPED** to free ports (8080, 9000, 11434) and resources.
*   **Role:** The laptop appears as a node in `kubectl get nodes` on the master.
*   **Workload:** Runs pods scheduled by the KubeAI operator (e.g., vLLM, embeddings).

### Mode B: Local Master
*   **State:** `k3s-agent` service is **STOPPED**.
*   **Stack:** Docker Compose stack is **RUNNING** (Profile: `dev` or `single`).
*   **Role:** The laptop is a standalone island.
*   **Workload:** Runs `orchestrator`, `api_server`, `redis`, and local `ollama` instances directly via Docker.

## Switching Modes

We provide a utility script to toggle between these states elegantly.

### To Enable Local Dev Mode (Disconnect from Cluster)
```bash
./scripts/dev/toggle_mode.sh local
```
*   Stops `k3s-agent`.
*   Starts the local Docker Compose stack (Core + Ollama + WebUI).
*   Verifies local endpoints.

### To Enable Worker Mode (Join Cluster)
```bash
./scripts/dev/toggle_mode.sh worker
```
*   Stops the local Docker Compose stack.
*   Starts `k3s-agent`.
*   Verifies connection to the cluster master.

## Configuration

### Local Stack Profile
The local stack uses a "lowered" profile suitable for 32GB RAM:
*   **Models:** `qwen2.5:0.5b` (Micro), `qwen2.5:7b` (Small).
*   **Embeddings:** `all-MiniLM-L6-v2` (Quantized).
*   **UI:** Open WebUI (localhost:3000).
*   **Excluded:** Heavy vLLM instances, monitoring stack (Prometheus/Grafana), automation (n8n).

### K3s Agent Config
Ensure your `/etc/systemd/system/k3s-agent.service.env` (or similar) is configured to point to your master node IP.

## Troubleshooting

*   **Port Conflicts:** If `toggle_mode.sh` fails, check for lingering processes on ports 8080, 9000, or 11434.
*   **VPN:** Worker mode requires VPN/LAN access to the master node. Local mode does not.
