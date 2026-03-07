---
title: "Fluxibri Energy Scheduler Architecture"
summary: "Conceptual architecture for a solar-aware, energy-efficient AI scheduler using open-source components."
updated: 2026-03-07
---

# Fluxibri Energy Scheduler Architecture

## 🎯 Vision

To create a **Solar-Aware AI Infrastructure** that maximizes the use of renewable energy (local solar + battery) while minimizing the carbon footprint of AI workloads. The system should be "set and forget" for the user, automatically adapting to energy availability.

## 🏗️ Architecture Overview

The architecture is built on three pillars: **Observability**, **Decision**, and **Optimization**. We leverage best-in-class open-source tools to avoid reinventing the wheel.

```mermaid
graph TD
    subgraph "Observability Layer (The Eyes)"
        HA[Home Assistant] -->|Solar/Battery Data| KEDA
        Kepler[Kepler] -->|Pod Energy Metrics| Prometheus
        Grid[Carbon Aware SDK] -->|Grid CO2 Intensity| KEDA
    end

    subgraph "Decision Layer (The Brain)"
        KEDA[KEDA Scaler] -->|Scale 0->1->N| Workloads
        KG[Kube-Green] -->|Sleep Mode (Night/Weekend)| Namespaces
        FEC[Fluxibri Energy Controller] -->|Taints/Priorities| Scheduler
    end

    subgraph "Optimization Layer (The Hands)"
        Zeus[Zeus Sidecar] -->|Power Limit Tuning| GPU
        VLLM[vLLM] -->|Efficient Inference| GPU
    end

    subgraph "User Interface"
        Dash[Grafana / Fluxibri UI] -->|Visualization| User
        Toggle[Eco Mode Toggle] -->|User Intent| FEC
    end
```

## 🧩 Core Components

### 1. Observability Layer (The Eyes)

*   **Kepler (Kubernetes-based Efficient Power Level Exporter):**
    *   **Role:** Measures real-time energy consumption of Containers, Pods, and Nodes using eBPF.
    *   **Why:** CNCF standard, low overhead, supports RAPL (CPU) and is adding GPU support.
    *   **Integration:** Deployed as a DaemonSet. Metrics exported to Prometheus.

*   **Home Assistant (External Source):**
    *   **Role:** The "Source of Truth" for local energy availability.
    *   **Metrics:** `sensor.solar_power` (current generation), `sensor.battery_level` (storage status).
    *   **Why:** Most target users (FabLabs, DIY enthusiasts) already use it.

### 2. Decision Layer (The Brain)

*   **KEDA (Kubernetes Event-driven Autoscaling):**
    *   **Role:** The primary mechanism for "Solar Scaling".
    *   **Mechanism:** Use the **Metrics API Scaler** to query Home Assistant.
    *   **Logic:**
        *   *Scale Up:* If `solar_power > 2000W` OR `battery_level > 80%`.
        *   *Scale Down:* If `battery_level < 20%` AND `grid_co2 > high`.
    *   **Artifact:** Custom `ScaledObject` definitions for AI Workers.

*   **Kube-Green:**
    *   **Role:** Baseline efficiency.
    *   **Mechanism:** Automatically suspends non-critical namespaces (Dev, Staging, UI) during non-working hours (e.g., 20:00 - 06:00) to prevent "Vampire Power".

### 3. Optimization Layer (The Hands)

*   **Zeus (ml.energy):**
    *   **Role:** Fine-grained GPU optimization.
    *   **Mechanism:** Automatically finds the optimal Power Limit (PL) and Batch Size for a specific GPU/Model combination to maximize Tokens/Watt.
    *   **Integration:** Sidecar container in AI Worker Pods.

## 🚀 Implementation Roadmap

### Phase 1: Visibility (The "Meter")
- [ ] Deploy **Kepler** to the cluster.
- [ ] Set up **Prometheus/Grafana** dashboard showing "Cluster Wattage".
- [ ] Connect **Home Assistant** API to the cluster (create K8s Secret with Token).

### Phase 2: Basic Solar Scaling (The "Switch")
- [ ] Deploy **KEDA**.
- [ ] Create a `ScaledObject` for `llm-worker-big` that queries Home Assistant.
    -   *Rule:* Scale to 1 replica only if Solar > 500W.
- [ ] Validate with a simulated solar sensor.

### Phase 3: Advanced Optimization (The "Tuner")
- [ ] Integrate **Zeus** into the `axera-worker` image.
- [ ] Implement **Kube-Green** for the `fluxibri-ui` namespace.

## 📝 Configuration Example (KEDA + Home Assistant)

```yaml
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: solar-aware-worker
spec:
  scaleTargetRef:
    name: llm-worker-big
  minReplicaCount: 0  # Scale to zero when no sun!
  maxReplicaCount: 1
  triggers:
    - type: metrics-api
      metadata:
        targetValue: "500" # Watt
        url: "http://homeassistant.local:8123/api/states/sensor.solar_power"
        valueLocation: "state"
        authMode: "bearer"
      authenticationRef:
        name: ha-credentials
```

## 🌟 User Experience

*   **"Eco Mode" Toggle:** A simple switch in the Fluxibri UI.
    *   *ON:* Workloads only run on Solar/Battery (aggressive scaling).
    *   *OFF:* Performance mode (grid power allowed).
*   **Energy Dashboard:** Shows "Solar Energy Used" vs. "Grid Energy Used" for AI tasks.

---
*This architecture leverages the "Unix Philosophy": Do one thing well. We combine specialized tools (Kepler, KEDA, Zeus) rather than building a monolithic scheduler from scratch.*
