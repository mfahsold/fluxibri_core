---
title: "Operations Master Index"
summary: "Master runbook index for all cluster operations - find your issue and fix it fast"
updated: 2026-03-07
---

# Operations Master Index

**Your cluster is broken. Find the problem and fix it here.**

---

## 🚨 Emergency Procedures (Cluster Isn't Working)

### "My cluster is completely down / nodes not responding"
→ [Cluster Power Cycle Runbook](Cluster_Power_Cycle_Runbook.md)

### "Some nodes are NotReady / registry down / CronJobs failing"
→ [Cluster Recovery Runbook](Cluster_Recovery_Runbook.md) — diagnose and fix partial outages

### "Specific pod/service isn't responding"
→ [Service Troubleshooting Quick Start](Service_Troubleshooting_Quick_Start.md)

### "DNS not resolving (can't reach services)"
→ [DNS Resilience Runbook](DNS_Based_Configuration.md)

### "I can't SSH into a node"
→ [SSH Troubleshooting Quick Reference](SSH_Troubleshooting_Quick_Reference.md) ⭐ START HERE

### "I need to power down nodes gracefully"
→ [Cluster Shutdown Procedure](Cluster_Shutdown_Procedure.md)

---

## ✅ Health Checks & Validation

### "Is my cluster healthy?"
→ [HEALTH_CHECK_GUIDE.md](HEALTH_CHECK_GUIDE.md) - Manual & Automated checks

### "Are all nodes ready?"
```bash
kubectl get nodes
kubectl top nodes
```

### "Are critical services running?"
```bash
kubectl get pods -A | grep -E "coredns|traefik|registry"
kubectl get pods --all-namespaces --field-selector=status.phase!=Running
```

### "Check disk space"
```bash
df -h
kubectl get pv
```

---

## 🔧 Setup & Configuration

### "Configure container registry authentication"
→ [Private Registry Configuration](../setup/Private_Registry_Configuration.md)

### "Setup DNS (UniFi or local)"
→ [DNS Configuration Guide](../setup/DNS_Configuration_Guide.md)

### "Generate/manage TLS certificates"
→ [Traefik TLS Quick Reference](../../3_reference/Traefik_TLS_Quick_Reference.md)

### "Configure NFS storage"
→ [NFS Provisioner Setup](NFS_Provisioner_Setup.md)

### "Setup resource limits and quotas"
→ [Resource Limits and Quotas](Resource_Limits_and_Quotas.md)

---

## ⚡ Energy & Sustainability

### "Setup solar power monitoring (PV + battery)"
→ [PV Energy Integration Rollout](PV_Energy_Integration_Rollout.md) ⭐ Complete setup guide

### "Monitor per-pod energy consumption"
→ [Kepler Energy Monitoring Guide](Kepler_Energy_Monitoring_Guide.md)

### "Generate energy reports and dashboards"
→ [Kepler Energy Monitoring Guide](Kepler_Energy_Monitoring_Guide.md)

### "Check current power usage"
```bash
kubectl exec -n default deployment/kepler -- curl http://localhost:8888/metrics | grep kepler_
```

---

## 🚀 Optimization & Performance

**Ziel:** Maximale Performance und minimaler Stromverbrauch durch 6-schichtige Bare Metal Optimierung.

### "Run the automated optimization suite"

```bash
bash scripts/ops/bare-metal-optimization.sh
```

### "How do I optimize for Bare Metal?"

→ [Bare Metal Optimization Quick Start](Bare_Metal_Optimization_Quick_Start.md) ⭐ START HERE

### "What are the technical details of the optimization?"

→ [Bare Metal Optimization Guide](../../3_reference/Bare_Metal_Optimization_Guide.md) - Deep dive

---

## 📊 Monitoring & Observability

### "Setup Prometheus + Grafana"
→ [Metrics Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md)

### "View cluster metrics in real-time"
```bash
kubectl top nodes
kubectl top pods -A --sort-by=memory
```

### "Check service health and uptime"
```bash
kubectl get endpoints -A
kubectl describe svc <service-name>
```

### "View logs for a service"
```bash
kubectl logs -f deployment/<service-name>
kubectl logs -f <pod-name> --tail=100
```

---

## 🐳 Container & Image Management

### "Build and push a Docker image"
→ [Container Registry Configuration](../setup/Private_Registry_Configuration.md)

### "Deploy a new version of a service"
→ [Canonical Deployment](../deploy/CANONICAL_DEPLOYMENT.md)

### "Restart a service (rolling update)"
```bash
kubectl rollout restart deployment/<service-name>
kubectl rollout status deployment/<service-name>
```

### "Check image versions running in cluster"
```bash
kubectl get pods -A -o jsonpath='{.items[*].spec.containers[*].image}' | tr ' ' '\n' | sort | uniq
```

---

## 🔗 Networking & Ingress

### "Expose a service publicly (Traefik ingress)"
→ [Traefik Ingress Quick Start](../networking/Traefik_Ingress_Quick_Start.md)

### "Check Ingress status"
```bash
kubectl get ingress -A
kubectl describe ingress <name>
```

### "Verify Traefik is running"
```bash
kubectl get pods -n kube-system | grep traefik
curl http://localhost/health
```

---

## 🛡️ Security & Access Control

### "Manage RBAC (who can do what)"
→ [RBAC Configuration Guide](RBAC_Configuration_Guide.md)

### "Create/manage secrets"
```bash
kubectl create secret generic <secret-name> --from-literal=key=value
kubectl get secrets -A
```

### "Audit access and permissions"
```bash
kubectl auth can-i get pods --as=system:serviceaccount:default:sa-name
```

---

## 📈 Scaling & Performance

### "Scale a deployment up/down"
```bash
kubectl scale deployment/<name> --replicas=<count>
```

### "Check resource utilization"
→ [Metrics Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md)

### "Optimize resource limits for performance"
→ [Resource Limits and Quotas](Resource_Limits_and_Quotas.md)

### "Check for resource bottlenecks"
```bash
kubectl describe node <node-name>  # Check allocatable resources
kubectl get resourcequota -A        # Check quotas
```

---

## 🔄 Backup & Disaster Recovery

### "Backup cluster configuration"
→ [Cluster Backup Procedure](Cluster_Backup_Procedure.md)

### "Restore from backup"
→ [Cluster Restore Procedure](Cluster_Restore_Procedure.md)

### "Backup persistent data"
```bash
kubectl exec <pod> -- tar czf - /path/to/data | tar xzf - -C /backup/
```

---

## 🧪 Testing & Validation

### "Test connectivity between services"
```bash
kubectl run -it --image=busybox --restart=Never -- sh
# Inside pod: wget http://service-name:port
```

### "Test DNS resolution"
```bash
kubectl run -it --image=busybox --restart=Never -- nslookup kubernetes.default
```

### "Validate YAML manifests"
```bash
kubectl apply --dry-run=client -f manifest.yaml
kubectl api-resources  # List all resource types
```

---

## 🤖 Inference & AI Workloads

### "Choose the LLM inference stack"
→ **[LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md)** ⭐ llama.cpp architecture + deployment pointers

### "Deploy or verify llama.cpp inference"
→ **[LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md)** (canonical)

### "Check inference performance"
```bash
kubectl logs -n llama-box-system -l app=llama-box-server
kubectl logs -n llama-box-system -l app=llama-box-worker
```

---

## 📋 By Use Case

### "I'm Setting Up a New Cluster"
1. [HEALTH_CHECK_GUIDE.md](HEALTH_CHECK_GUIDE.md) - Verify base setup
2. [DNS Configuration Guide](../setup/DNS_Configuration_Guide.md) - Setup DNS
3. [Private Registry Configuration](../setup/Private_Registry_Configuration.md) - Configure registry
4. [Traefik Ingress Quick Start](../networking/Traefik_Ingress_Quick_Start.md) - Expose services

### "I'm Deploying a New Service"
1. [Traefik Ingress Quick Start](../networking/Traefik_Ingress_Quick_Start.md) - Understand ingress
2. [Private Registry Configuration](../setup/Private_Registry_Configuration.md) - Build image
3. [Canonical Deployment](../deploy/CANONICAL_DEPLOYMENT.md) - Deploy
4. [Service Troubleshooting Quick Start](Service_Troubleshooting_Quick_Start.md) - Verify

### "I'm Deploying Inference Workloads"
1. **[LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md)** - llama.cpp deployment and RPC setup
2. Monitor with [Kepler Energy Monitoring](Kepler_Energy_Monitoring_Guide.md)

### "I'm Monitoring & Scaling"
1. [Metrics Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md) - Setup monitoring
2. [Resource Limits and Quotas](Resource_Limits_and_Quotas.md) - Set resource caps
3. [PV Energy Integration Rollout](PV_Energy_Integration_Rollout.md) - Monitor power

### "I'm Troubleshooting an Issue"
1. [HEALTH_CHECK_GUIDE.md](HEALTH_CHECK_GUIDE.md) - Start with health check
2. [SSH Troubleshooting Quick Reference](SSH_Troubleshooting_Quick_Reference.md) - Access nodes
3. [Service Troubleshooting Quick Start](Service_Troubleshooting_Quick_Start.md) - Debug service
4. [Cluster Power Cycle Runbook](Cluster_Power_Cycle_Runbook.md) - Last resort

### "I'm Managing Energy/Sustainability"
1. [PV Energy Integration Rollout](PV_Energy_Integration_Rollout.md) - Setup solar
2. [Kepler Energy Monitoring Guide](Kepler_Energy_Monitoring_Guide.md) - Monitor usage
3. [Kepler Energy Monitoring Guide](Kepler_Energy_Monitoring_Guide.md) - Visualize

---

## 🎯 Quick Command Reference

| Task | Command |
| ---- | ------- |
| Check cluster health | `kubectl cluster-info; kubectl get nodes` |
| Get pod status | `kubectl get pods -A` |
| View logs | `kubectl logs -f deployment/<name>` |
| Scale service | `kubectl scale deployment/<name> --replicas=3` |
| Restart service | `kubectl rollout restart deployment/<name>` |
| Forward port | `kubectl port-forward svc/<name> 8080:8000` |
| Execute in pod | `kubectl exec -it <pod> -- /bin/bash` |
| Check resources | `kubectl top nodes; kubectl top pods -A` |
| Update deployment | `kubectl set image deployment/<name> <container>=<image:tag>` |
| Check events | `kubectl get events --sort-by='.lastTimestamp'` |

---

## 📞 Common Links

- **Status Dashboard:** [K3s Health Check](HEALTH_CHECK_GUIDE.md)
- **Main Navigation:** [Documentation Hub](../../index.md)
- **Quick Reference:** [DX Guide](../dev/DX_Quick_Reference.md)
- **Architecture:** [Fluxibri Architecture](../../../ARCHITECTURE.md)

---

**Last updated:** 2026-03-07

> Detailed procedures live in dedicated guides — this index links to them.
> Inline procedures were consolidated on 2026-03-07 to eliminate duplication.
