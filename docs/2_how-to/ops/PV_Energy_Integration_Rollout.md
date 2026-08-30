---
title: "PV Energy Integration Rollout"
summary: "Complete guide for integrating solar power + battery monitoring with K3s workload scheduling"
updated: 2026-08-30
---

# PV Energy Integration Rollout

**Integrate your solar power system with Fluxibri for energy-aware workload scheduling.**

---

## 🎯 What You'll Achieve

✅ Monitor solar panel output in real-time
✅ Track battery state of charge (SoC)
✅ Schedule workloads based on available solar power
✅ Visualize energy usage per pod (via Kepler)
✅ Create Grafana dashboards for energy analytics

---

## 📋 Prerequisites

- **Hardware:**
  - Solar PV system with monitoring interface (Modbus, REST API, or MQTT)
  - Battery management system (BMS) with telemetry
  - Network connectivity between monitoring system and K3s cluster

- **Software:**
  - K3s cluster running with the current topology from [`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md)
  - Prometheus + Grafana deployed (see [Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md))
  - Kepler installed (see [Kepler Setup](#step-1-deploy-kepler-energy-monitoring))

- **Access:**
  - SSH to control plane (<CONTROL_PLANE_IP>)
  - kubectl configured

---

## 🚀 Quick Start (5 Steps)

### Step 1: Deploy Kepler (Energy Monitoring)

**Kepler** tracks per-pod energy consumption using eBPF.

```bash
# From the repository root, after kube-context, validation, and diff review
make -C deploy/k3s deploy-kepler

# Verify Kepler coverage against the current eligible node set
kubectl get pods -n kepler -l app=kepler
```

**Expected output:**
```
NAME           READY   STATUS    RESTARTS   AGE
kepler-abc12   1/1     Running   0          30s
kepler-def34   1/1     Running   0          30s
... (one Ready pod per currently eligible AMD64-capable host)
```

Compare DaemonSet desired/ready counts with the eligible node inventory discovered from Kubernetes and [`CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md); do not copy a fixed pod count into an acceptance check.

**Verify metrics:**
```bash
kubectl port-forward -n kepler svc/kepler 8888:8888
curl http://localhost:8888/metrics | grep kepler_container_joules_total
```

---

### Step 2: Install PV Monitoring Exporter

**Options for PV monitoring:**

#### Option A: Modbus (SolarEdge, Fronius, SMA)

```bash
# Deploy Modbus exporter
kubectl apply -f - <<EOF
apiVersion: apps/v1
kind: Deployment
metadata:
  name: pv-modbus-exporter
  namespace: monitoring
spec:
  replicas: 1
  selector:
    matchLabels:
      app: pv-exporter
  template:
    metadata:
      labels:
        app: pv-exporter
    spec:
      containers:
      - name: exporter
        image: ghcr.io/RichiH/modbus_exporter:latest
        ports:
        - containerPort: 9602
        env:
        - name: MODBUS_HOST
          value: "<IP>"  # Your inverter IP
        - name: MODBUS_PORT
          value: "502"
---
apiVersion: v1
kind: Service
metadata:
  name: pv-exporter
  namespace: monitoring
spec:
  selector:
    app: pv-exporter
  ports:
  - port: 9602
EOF
```

#### Option B: REST API (Tesla Powerwall, Enphase)

```bash
# Deploy custom exporter (example for Tesla Powerwall)
kubectl apply -f - <<EOF
apiVersion: v1
kind: ConfigMap
metadata:
  name: pv-exporter-script
  namespace: monitoring
data:
  exporter.py: |
    #!/usr/bin/env python3
    import requests
    import time
    from prometheus_client import start_http_server, Gauge

    # Metrics
    pv_power = Gauge('pv_solar_power_watts', 'Solar panel power output')
    battery_soc = Gauge('pv_battery_soc_percent', 'Battery state of charge')
    grid_power = Gauge('pv_grid_power_watts', 'Grid power (positive=import)')

    POWERWALL_IP = "<IP>"

    def collect_metrics():
        try:
            resp = requests.get(f"http://{POWERWALL_IP}/api/meters/aggregates", timeout=5)
            data = resp.json()

            pv_power.set(data['solar']['instant_power'])
            grid_power.set(data['site']['instant_power'])

            resp_soc = requests.get(f"http://{POWERWALL_IP}/api/system_status/soc", timeout=5)
            battery_soc.set(resp_soc.json()['percentage'])
        except Exception as e:
            print(f"Error: {e}")

    if __name__ == '__main__':
        start_http_server(9603)
        while True:
            collect_metrics()
            time.sleep(30)
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: pv-rest-exporter
  namespace: monitoring
spec:
  replicas: 1
  selector:
    matchLabels:
      app: pv-exporter
  template:
    metadata:
      labels:
        app: pv-exporter
    spec:
      containers:
      - name: exporter
        image: python:3.12-slim
        command: ["python3", "/app/exporter.py"]
        ports:
        - containerPort: 9603
        volumeMounts:
        - name: script
          mountPath: /app
      volumes:
      - name: script
        configMap:
          name: pv-exporter-script
---
apiVersion: v1
kind: Service
metadata:
  name: pv-exporter
  namespace: monitoring
spec:
  selector:
    app: pv-exporter
  ports:
  - port: 9603
EOF
```

---

### Step 3: Configure Prometheus Scraping

```bash
# Add PV exporter to Prometheus scrape config
kubectl apply -f - <<EOF
apiVersion: v1
kind: ConfigMap
metadata:
  name: prometheus-additional-scrape-configs
  namespace: monitoring
data:
  additional-scrape-configs.yaml: |
    - job_name: 'pv-energy'
      static_configs:
      - targets: ['pv-exporter.monitoring.svc:9602']
        labels:
          source: 'pv-system'

    - job_name: 'kepler'
      kubernetes_sd_configs:
      - role: pod
        namespaces:
          names:
          - kepler
      relabel_configs:
      - source_labels: [__meta_kubernetes_pod_label_app]
        regex: kepler
        action: keep
      - source_labels: [__address__]
        target_label: __address__
        regex: (.+):(.+)
        replacement: \${1}:8888
EOF

# Reload Prometheus
kubectl rollout restart statefulset prometheus-k8s -n monitoring
```

**Verify scraping:**
```bash
kubectl port-forward -n monitoring svc/prometheus-k8s 9090:9090
# Visit http://localhost:9090/targets
# Check "pv-energy" and "kepler" targets are UP
```

---

### Step 4: Create Grafana Dashboard

```bash
# Import PV + Kepler dashboard
kubectl apply -f - <<EOF
apiVersion: v1
kind: ConfigMap
metadata:
  name: grafana-dashboard-pv-energy
  namespace: monitoring
  labels:
    grafana_dashboard: "1"
data:
  pv-energy.json: |
    {
      "dashboard": {
        "title": "PV Energy & Cluster Power",
        "panels": [
          {
            "title": "Solar Power Output",
            "targets": [
              {
                "expr": "pv_solar_power_watts",
                "legendFormat": "Solar (W)"
              }
            ]
          },
          {
            "title": "Battery State of Charge",
            "targets": [
              {
                "expr": "pv_battery_soc_percent",
                "legendFormat": "SoC (%)"
              }
            ]
          },
          {
            "title": "Cluster Power Consumption (Kepler)",
            "targets": [
              {
                "expr": "sum(rate(kepler_container_joules_total[5m])) / 1000",
                "legendFormat": "Cluster Power (kW)"
              }
            ]
          },
          {
            "title": "Power by Pod",
            "targets": [
              {
                "expr": "sum by (pod_name) (rate(kepler_container_joules_total[5m])) / 1000",
                "legendFormat": "{{ pod_name }}"
              }
            ]
          }
        ]
      }
    }
EOF
```

**Access dashboard:**
```bash
kubectl port-forward -n monitoring svc/grafana 3000:3000
# Visit http://localhost:3000
# Login: admin / (get password from secret)
# Navigate to "Dashboards" → "PV Energy & Cluster Power"
```

---

### Step 5: Implement Energy-Aware Scheduling

**Configure K3s to schedule workloads based on solar availability:**

```yaml
# energy-aware-scheduler-config.yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: scheduler-config
  namespace: kube-system
data:
  scheduler-config.yaml: |
    apiVersion: kubescheduler.config.k8s.io/v1
    kind: KubeSchedulerConfiguration
    profiles:
    - schedulerName: energy-aware
      plugins:
        score:
          enabled:
          - name: NodeResourcesFit
            weight: 1
          - name: PVEnergyScore
            weight: 10  # Prioritize nodes with available solar power
```

**Create custom scheduler plugin (optional advanced step):**

```python
# pv-energy-scheduler.py
# This is a conceptual example - requires Kubernetes scheduling framework
import requests

def get_pv_power():
    """Fetch current solar power output"""
    resp = requests.get("http://pv-exporter.monitoring.svc:9603/metrics")
    # Parse pv_solar_power_watts metric
    return parse_prometheus_metric(resp.text, "pv_solar_power_watts")

def score_node(node, pv_power):
    """Score node based on available solar power"""
    if pv_power > 5000:  # Enough solar power
        return 100
    elif pv_power > 2000:  # Some solar power
        return 50
    else:  # Grid power only
        return 10
```

**Simpler approach: Use node labels + pod affinity:**

```bash
# Label nodes based on power availability (update periodically)
kubectl label nodes worker-amd64 power-source=solar
kubectl label nodes pi-worker-1 power-source=solar

# Schedule energy-intensive workloads on solar-powered nodes
cat > energy-aware-deployment.yaml <<EOF
apiVersion: apps/v1
kind: Deployment
metadata:
  name: inference-workload
spec:
  replicas: 3
  selector:
    matchLabels:
      app: inference
  template:
    metadata:
      labels:
        app: inference
    spec:
      affinity:
        nodeAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
          - weight: 100
            preference:
              matchExpressions:
              - key: power-source
                operator: In
                values:
                - solar
      containers:
      - name: llama-box
        image: registry.registry.svc.cluster.local:5000/llama-box:latest
EOF

kubectl apply -f energy-aware-deployment.yaml
```

---

## 📊 Metrics Reference

### PV System Metrics

| Metric | Description | Unit | Source |
| ------ | ----------- | ---- | ------ |
| `pv_solar_power_watts` | Current solar power output | Watts | Inverter |
| `pv_battery_soc_percent` | Battery state of charge | % | BMS |
| `pv_grid_power_watts` | Grid power (+ import, - export) | Watts | Smart meter |
| `pv_battery_charge_rate` | Battery charge/discharge rate | Watts | BMS |

### Kepler Metrics (Per-Pod Energy)

| Metric | Description | Unit |
| ------ | ----------- | ---- |
| `kepler_container_joules_total` | Total energy consumed | Joules |
| `kepler_node_energy_stat` | Node-level energy | Watts |
| `kepler_container_cpu_joules_total` | CPU-only energy | Joules |

---

## 🔍 Advanced Features

### Automated Workload Scaling Based on Solar Power

```bash
# Create HPA (Horizontal Pod Autoscaler) based on solar power
kubectl apply -f - <<EOF
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: solar-aware-hpa
  namespace: default
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: inference-workload
  minReplicas: 1
  maxReplicas: 10
  metrics:
  - type: External
    external:
      metric:
        name: pv_solar_power_watts
      target:
        type: Value
        value: "5000"  # Scale up when >5kW solar available
EOF
```

### Energy Cost Tracking

```bash
# Calculate cost savings (solar vs. grid)
curl -s http://prometheus-k8s.monitoring.svc:9090/api/v1/query \
  --data-urlencode 'query=sum(rate(kepler_container_joules_total[1h])) * 0.0002778' | \
  jq '.data.result[0].value[1]' | \
  awk '{print "Cluster power: " $1 " kWh/hour"}'

# If grid cost is $0.30/kWh and solar is free:
# Savings = (kWh from solar) * $0.30
```

---

## 🆘 Troubleshooting

### PV Exporter Not Scraping

```bash
# Check exporter logs
kubectl logs -n monitoring deployment/pv-modbus-exporter

# Test exporter endpoint
kubectl port-forward -n monitoring svc/pv-exporter 9602:9602
curl http://localhost:9602/metrics

# Verify Prometheus scrape config
kubectl get configmap prometheus-additional-scrape-configs -n monitoring -o yaml
```

### Kepler Not Showing Metrics

```bash
# Check Kepler pod status
kubectl get pods -n kepler

# View Kepler logs
kubectl logs -n kepler daemonset/kepler

# Verify eBPF probe loaded
kubectl exec -n kepler -it $(kubectl get pod -n kepler -l app=kepler -o name | head -1) -- \
  cat /proc/kallsyms | grep bpf
```

### Energy Dashboard Not Updating

```bash
# Check Grafana data source
kubectl port-forward -n monitoring svc/grafana 3000:3000
# Visit http://localhost:3000/datasources
# Verify Prometheus connection

# Test query manually
kubectl port-forward -n monitoring svc/prometheus-k8s 9090:9090
# Visit http://localhost:9090/graph
# Query: sum(rate(kepler_container_joules_total[5m]))
```

---

## 📚 Related Guides

- [Kepler Energy Monitoring Guide](Kepler_Energy_Monitoring_Guide.md)
- [Metrics & Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md)
- Energy Reports and Dashboards
- [Operations Index](README.md)

---

## 🔗 External Resources

- [Kepler Documentation](https://sustainable-computing.io/docs/)
- [Prometheus Exporters](https://prometheus.io/docs/instrumenting/exporters/)
- [Tesla Powerwall API](https://github.com/vloschiavo/powerwall2)
- [SolarEdge Modbus](https://www.solaredge.com/sites/default/files/sunspec-implementation-technical-note.pdf)

---

**Last updated:** 2026-01-08
**PV energy integration for sustainable AI** - For architecture context, see Energy Efficiency Design
