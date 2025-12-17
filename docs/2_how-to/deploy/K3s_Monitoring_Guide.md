---
title: "K3s Best Practices: Monitoring and Logging with the PLG Stack"
summary: "Resource-efficient monitoring using Prometheus, Loki, and Grafana for K3s clusters (IaC-first with Helm + kubectl)."
updated: 2025-12-16
---

# K3s Best Practices: Monitoring and Logging with the PLG Stack

After deploying your applications, the next critical step is to set up monitoring and logging. Without visibility into your cluster and workloads, troubleshooting becomes incredibly difficult. For a lightweight yet powerful solution on K3s, the **Prometheus, Loki, and Grafana (PLG)** stack is an excellent choice.

## 4. The PLG Stack: Prometheus, Loki, and Grafana

This stack provides a comprehensive, open-source, and Kubernetes-native solution for observability.

*   **Prometheus**: The industry standard for metrics collection and alerting. It scrapes numerical metrics from your applications and the cluster itself (e.g., CPU usage, memory consumption, request latency).
*   **Loki**: A log aggregation system designed by Grafana Labs. It is inspired by Prometheus, but for logs. Instead of indexing the full text of logs, it only indexes a small set of labels for each log stream. This makes it incredibly resource-efficient and cost-effective, perfect for a K3s environment.
*   **Grafana**: The de-facto standard for visualization. It allows you to create powerful, unified dashboards that can display metrics from Prometheus and logs from Loki side-by-side.

### Why the PLG Stack for Fluxibri on K3s?

*   **Resource-Efficient**: Loki's design makes it much lighter on CPU and memory than other log aggregation solutions like the ELK stack (Elasticsearch, Logstash, Kibana).
*   **Unified Experience**: Grafana allows you to correlate metrics and logs in a single interface. You can see a spike in CPU usage (Prometheus) and immediately jump to the logs from that exact moment (Loki) to find the cause.
*   **Kubernetes-Native**: These tools integrate seamlessly with Kubernetes, automatically discovering and scraping metrics/logs from your pods and services.
*   **No External Dependencies**: The entire stack runs inside your K3s cluster. You are in full control of your observability data.

### How It Works: A Practical Guide

1.  **Deploying the Stack**:
    *   The easiest way to deploy the PLG stack is using Helm, the Kubernetes package manager. There are community-maintained Helm charts that can install all three components with pre-configured settings suitable for K3s.
    *   You would add the Helm repository for Grafana and then install the charts into a dedicated `monitoring` namespace.

2.  **Instrumenting Your Applications**:
    *   **Metrics (Prometheus)**: For your Fluxibri services (written in Go), you would add a client library like `prometheus/client_golang`. This library allows you to expose a `/metrics` endpoint that Prometheus can scrape. You can create custom metrics, such as the number of active inference jobs or the processing time for each request.
    *   **Logs (Loki)**: Your applications don't need any special instrumentation for Loki. As long as they write logs to `stdout` and `stderr` (which is a standard cloud-native practice), the agent that runs on each node (`promtail`) will automatically collect them, label them with Kubernetes metadata (like pod name, namespace, etc.), and forward them to Loki.

3.  **Building Dashboards (Grafana)**:
    *   Once data is flowing, you can log into the Grafana UI.
    *   You would add Prometheus and Loki as data sources.
    *   From there, you can build dashboards with panels that query your data. For example, you could create a dashboard for the **Fluxibri Orchestrator** that shows:
        *   A graph of active jobs over time (from Prometheus).
        *   A gauge showing current CPU and Memory usage (from Prometheus).
        *   A log panel showing the latest logs from the orchestrator pod, which you can filter by level (e.g., `level=error`) (from Loki).

### Ready-Made Fluxibri Dashboard

To skip the manual layout work, import the curated dashboard at `deploy/k3s/core/monitoring/fluxibri-kubeai-overview-dashboard.json` into Grafana. It highlights:

*   Node health (CPU, memory, load, and ready state) so you can spot stressed hardware quickly.
*   Namespace-scoped pod metrics (CPU, memory, and restart counters) filtered through dashboard variables.
*   vLLM workload KPIs (concurrent requests, request rate, p95 time to first token, and output token throughput) that map directly to Fluxibri orchestration goals.

The dashboard refreshes every 30 seconds by default and expects the standard Prometheus data source used elsewhere in this guide.

### Idempotent Provisioning Strategy

Fluxibri favors declarative workflows so repeated runs always converge on the same monitoring state. Use the following pattern to keep Prometheus, Grafana, and their assets idempotent:

1.  **Helm upgrade/install** – Configure the monitoring stack with values files committed to the repo and run `helm upgrade --install` for Prometheus, Grafana, kube-state-metrics, and node-exporter. Helm only applies changes when the values differ.
2.  **Provision Grafana declaratively** – Package data sources and dashboards (including `fluxibri-kubeai-overview-dashboard.json`) into ConfigMaps/Secrets that the Grafana chart mounts. Reapplying the manifests via `kubectl apply` updates definitions without creating duplicates.
3.  **Bundle ServiceMonitors/PodMonitors** – Manage custom CRDs through Helm or a Kustomize overlay (`kubectl apply -k`). Because the manifests are declarative, repeated executions reconcile the live state instead of adding parallel resources.
4.  **External secrets control** – Source sensitive values (admin passwords, API keys) from Kubernetes Secrets generated through the same pipeline. Rotate only when the input source changes, ensuring the monitoring stack restarts only on meaningful updates.
5.  **Single command entrypoint** – Wrap the sequence in a Make target or script (e.g., `make monitoring-sync`) that executes the Helm upgrades and manifest applies in order. Running the target multiple times confirms that Fluxibri’s monitoring posture remains stable.

Following this strategy keeps the monitoring infrastructure fully reproducible—no orphaned dashboards, duplicate scrape targets, or manually applied changes drifting out of sync.

**Fluxibri Reference Commands**

```bash
# Render Helm values from .env/.env.local, upgrade the stack, and apply Grafana assets
./scripts/utils/monitoring_sync.sh
```

The script sources `.env` (plus `.env.local` overrides), renders `deploy/k3s/core/monitoring/values.tmpl.yaml` via `envsubst`, runs `helm upgrade --install`, and finally applies the Grafana provisioning ConfigMaps. Re-running the script is safe—it reconciles the live cluster with your configuration without creating duplicate dashboards or datasources. Override credentials or feature toggles by editing the `FLUXIBRI_MON_*` keys in your environment files. Alertmanager is off by default; enable via `FLUXIBRI_MON_ALERTMANAGER_ENABLED=true` and set receivers in `prometheus-stack-values.yaml` before re-running the script.

By implementing the PLG stack, you gain deep insights into your Fluxibri deployment, enabling proactive problem-solving and performance optimization without relying on any external services or complex CI/CD pipelines.
