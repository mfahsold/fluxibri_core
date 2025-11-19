# Fluxibri Cluster - Quick Reference

**Stand:** 2025-11-11 | **Status:** ✅ STABLE (4 Nodes)

---

## 🖥️ Hardware

```
┌─────────────────────────────────────────────────────────────────┐
│ Control Plane                                                   │
│ ┌─────────────────────────────────────────────────────────────┐ │
│ │ raspillm8850 (Pi 5)   │ ARM64 │ 4 CPU │ 16 GB │ No GPU   │ │ │
│ └─────────────────────────────────────────────────────────────┘ │
│                                                                 │
│ Workers                                                         │
│ ┌─────────────────────────────────────────────────────────────┐ │
│ │ fluxibriserver        │ AMD64 │ 8 CPU │ 46 GB │ 2x AMD   │ │ │
│ │ codeaijetson-desktop  │ ARM64 │ 6 CPU │  7 GB │ 1x NVIDIA│ │ │
│ │ pi-worker-1 (Pi 5)    │ ARM64 │ 4 CPU │ 16 GB │ No GPU   │ │ │
│ └─────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────┘

Total: 22 CPU, 85 GB RAM, 3 GPUs (2x AMD, 1x NVIDIA)
```

---

## 🚀 Quick Commands

### Cluster Health
```bash
kubectl get nodes -o wide                    # Node status
kubectl get pods -A | grep -v Running        # Non-running pods
kubectl top nodes                            # Resource usage
```

### Model Management
```bash
kubectl get model -n kubeai-system           # List models
kubectl describe model <name> -n kubeai-system  # Model details
kubectl patch model <name> -n kubeai-system -p '{"spec":{"minReplicas":1}}'  # Scale up
```

### Service Logs
```bash
kubectl logs -n kubeai-system -l app.kubernetes.io/name=kubeai --tail=100
kubectl logs -n kubeai-system <pod-name> -f
```

### GPU Check
```bash
kubectl describe node codeaijetson-desktop | grep -A5 "Allocatable:"
kubectl describe node codeai-fluxibriserver | grep -A5 "Allocatable:"
```

---

## 🌐 Endpoints

- **Cluster API:** `https://192.168.1.13:6443`
- **Traefik Ingress:** `http://fluxibri.lan`
- **Open Web UI:** `http://fluxibri.lan` (Traefik routing)
- **KubeAI API:** `http://kubeai.kubeai-system.svc.cluster.local/openai/v1`

---

## 🤖 Model Test

```bash
# Test laufendes Model
curl -X POST http://fluxibri.lan/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-0-5b-ollama",
    "messages": [{"role": "user", "content": "Hello"}]
  }'

# Liste verfügbare Models
curl http://fluxibri.lan/openai/v1/models
```

---

## 🔧 Troubleshooting

### Pod hängt in Pending
```bash
kubectl describe pod <pod-name> -n kubeai-system | grep -A10 Events
```

### Node NotReady
```bash
kubectl describe node <node-name> | grep -A10 Conditions
kubectl get events --sort-by=.metadata.creationTimestamp
```

### KubeAI Controller crasht
```bash
kubectl logs -n kubeai-system -l app.kubernetes.io/name=kubeai --tail=50
kubectl get configmap kubeai-config -n kubeai-system -o yaml > backup.yaml
```

---

## 📊 Aktuelle Auslastung

| Node | CPU | Memory |
|------|-----|--------|
| fluxibriserver | 0% (57m) | 11% (5.4 GB) |
| jetson | 1% (86m) | 29% (2.2 GB) |
| pi-worker-1 | 7% (295m) | 26% (4.1 GB) |
| raspillm8850 | 6% (265m) | 40% (6.3 GB) |

---

**Docs:** `CLUSTER_STATUS_2025_11_11.md` (Full Report)
