---
title: "Kubernetes Production Best Practices 2026"
summary: "SOTA patterns for K3s cluster stability, observability, and operational excellence"
updated: 2026-01-08
---

# Kubernetes Production Best Practices (SOTA 2026)

**Reference:** Official Kubernetes documentation, CNCF best practices, and Fluxibri lessons learned.

---

## 🏗️ Core Architecture Patterns

### 1. Declarative Infrastructure (GitOps)

```yaml
# ✅ DO: Version-controlled, reproducible, auditable
apiVersion: apps/v1
kind: Deployment
metadata:
  name: myapp
  labels:
    app.kubernetes.io/name: myapp
    app.kubernetes.io/version: "1.0.0"
    app.kubernetes.io/component: web
spec:
  replicas: 3  # Always ≥2 for HA
  strategy:
    type: RollingUpdate
    rollingUpdate:
      maxSurge: 1
      maxUnavailable: 1
```

**Why:**
- Single source of truth (Git)
- Automatic drift detection
- Full audit trail
- Easy rollback

### 2. Resource Requests & Limits (Critical)

```yaml
# ✅ MUST HAVE on every container
resources:
  requests:
    cpu: 100m      # Minimum CPU
    memory: 256Mi   # Minimum RAM
  limits:
    cpu: 500m      # Maximum CPU
    memory: 1Gi    # Maximum RAM
```

**Why:**
- Scheduler needs requests to place pods correctly
- Limits prevent resource hogging (OOMKill protection)
- Without both: pod gets evicted when node is full

**SOTA Pattern for Fluxibri:**
```yaml
# Tier-based sizing (defined in config-global.yaml)
small:
  requests: {cpu: 100m, memory: 256Mi}
  limits: {cpu: 500m, memory: 1Gi}

medium:
  requests: {cpu: 500m, memory: 1Gi}
  limits: {cpu: 2, memory: 4Gi}

gpu:
  requests: {cpu: 1, memory: 4Gi}
  limits: {cpu: 16, memory: 32Gi}
```

### 3. Probes: Liveness, Readiness, Startup

```yaml
# ✅ SOTA 2026: All 3 probes on critical services
spec:
  containers:
  - name: app
    image: myapp:1.0.0
    
    # Restart pod if health check fails
    livenessProbe:
      httpGet:
        path: /health
        port: 8000
      initialDelaySeconds: 30
      periodSeconds: 10
      failureThreshold: 3
      timeoutSeconds: 5
    
    # Don't send traffic until ready
    readinessProbe:
      httpGet:
        path: /ready
        port: 8000
      initialDelaySeconds: 5
      periodSeconds: 5
      failureThreshold: 2
      timeoutSeconds: 3
    
    # Give app time to start before liveness checks
    startupProbe:
      httpGet:
        path: /startup
        port: 8000
      failureThreshold: 30
      periodSeconds: 10
```

**When each fires:**
- **Startup:** App starting (up to 5min grace period)
- **Readiness:** Ready to receive traffic (can recover by restarting)
- **Liveness:** App hung (kill and restart)

### 4. Security Context (Pod & Container Level)

```yaml
# ✅ Pod-level (affects all containers)
spec:
  securityContext:
    runAsNonRoot: true
    runAsUser: 1000
    fsGroup: 1000
    seccompProfile:
      type: RuntimeDefault

  containers:
  - name: app
    # ✅ Container-level (overrides pod)
    securityContext:
      allowPrivilegeEscalation: false
      capabilities:
        drop:
        - ALL
        add:
        - NET_BIND_SERVICE  # Only if needed
      readOnlyRootFilesystem: true
    
    # ✅ Writable tmpfs for application
    volumeMounts:
    - name: tmp
      mountPath: /tmp
    - name: cache
      mountPath: /app/cache

  volumes:
  - name: tmp
    emptyDir: {}
  - name: cache
    emptyDir: {}
```

**Why:**
- Non-root prevents privilege escalation
- ReadOnlyRootFilesystem limits attack surface
- DROP ALL + explicit ADD limits capabilities
- Running user must match container user

---

## 📊 Observability (SOTA 2026)

### Prometheus Metrics (Mandatory)

```yaml
# ✅ Every deployment should have metrics
annotations:
  prometheus.io/scrape: "true"
  prometheus.io/port: "9090"
  prometheus.io/path: "/metrics"
```

**SOTA Metric Types:**

```python
# Counter: Only increases (never decreases)
api_requests_total = Counter("api_requests_total", "Total API requests")

# Gauge: Can go up or down
memory_usage_bytes = Gauge("memory_usage_bytes", "Memory usage in bytes")

# Histogram: Distribution (latency, size)
request_duration_seconds = Histogram(
  "request_duration_seconds",
  "Request duration in seconds",
  buckets=[0.1, 0.5, 1.0, 5.0]
)

# Summary: Quantiles (p50, p95, p99)
response_size_bytes = Summary("response_size_bytes", "Response size in bytes")
```

### Logging (Centralized)

```bash
# ✅ Structured JSON logs to stdout (Kubernetes native)
# ❌ DON'T: Write to /var/log/myapp.log (not collected)
# ❌ DON'T: Unstructured text logs (hard to search)

# ✅ DO: Structured logging
{"timestamp": "2026-01-08T10:30:45Z", "level": "INFO", "message": "API started", "port": 8000}
{"timestamp": "2026-01-08T10:30:46Z", "level": "ERROR", "message": "DB connection failed", "error": "connection timeout"}
```

**Collection Stack:**
```
App → stdout → Kubelet → Container runtime → Prometheus/Loki → Grafana
```

### Alerting (Critical)

```yaml
# ✅ Prometheus alerting rules
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: app-alerts
spec:
  groups:
  - name: app
    rules:
    - alert: HighErrorRate
      expr: rate(errors_total[5m]) > 0.05
      for: 5m
      annotations:
        summary: "High error rate (>5%)"
        runbook_url: "https://wiki.company.com/runbooks/high-error-rate"
    
    - alert: PodRestarting
      expr: rate(kube_pod_container_status_restarts_total[1h]) > 0
      for: 10m
      annotations:
        summary: "Pod {{ $labels.pod }} restarting frequently"
```

**Routing (AlertManager):**
```yaml
global:
  slack_api_url: "https://hooks.slack.com/services/XXX"

route:
  receiver: "slack-default"
  group_by: ["alertname", "cluster"]
  group_wait: 10s
  group_interval: 10s
  repeat_interval: 24h
  routes:
  - match:
      severity: critical
    receiver: "slack-critical"
    continue: true
```

---

## 🔄 Reliability Patterns

### High Availability (3+ Replicas)

```yaml
# ✅ MUST for production services
replicas: 3

# ✅ Pod Anti-Affinity (spread across nodes)
affinity:
  podAntiAffinity:
    preferredDuringSchedulingIgnoredDuringExecution:
    - weight: 100
      podAffinityTerm:
        labelSelector:
          matchExpressions:
          - key: app
            operator: In
            values:
            - myapp
        topologyKey: kubernetes.io/hostname
```

**Why 3 replicas?**
- 1 replica: Any pod death = downtime
- 2 replicas: Node drain during maintenance = downtime
- 3 replicas: Can lose 1 pod + 1 node = no downtime (Quorum principle)

### Rolling Updates (Zero Downtime)

```yaml
# ✅ SOTA: Always use RollingUpdate
strategy:
  type: RollingUpdate
  rollingUpdate:
    maxSurge: 1           # Create 1 extra pod during update
    maxUnavailable: 1     # Allow 1 pod down during update
```

**Sequence:**
1. Create new pod (maxSurge)
2. Wait for readiness probe
3. Send traffic to new pod
4. Terminate old pod
5. Repeat for each replica

**Result:** Zero downtime, automatic rollback on failure

### Pod Disruption Budgets (PDB)

```yaml
# ✅ Protect against voluntary disruptions (maintenance)
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: myapp-pdb
spec:
  minAvailable: 2  # Keep at least 2 pods running during maintenance
  selector:
    matchLabels:
      app: myapp
```

**When PDB is enforced:**
- Node drain respects PDB (won't drain if would violate)
- Cluster autoscaler respects PDB
- Manual pod deletion respects PDB

---

## 🛡️ Security Best Practices

### Network Policies (Zero-Trust)

```yaml
# ✅ Default deny all traffic
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny
spec:
  podSelector: {}  # Matches all pods
  policyTypes:
  - Ingress
  - Egress

---
# ✅ Allow specific traffic
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-api-traffic
spec:
  podSelector:
    matchLabels:
      app: api
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - podSelector:
        matchLabels:
          app: web
    ports:
    - protocol: TCP
      port: 8000
  egress:
  - to:
    - podSelector:
        matchLabels:
          app: db
    ports:
    - protocol: TCP
      port: 5432
  - to:
    - namespaceSelector: {}
    ports:
    - protocol: TCP
      port: 53  # DNS
```

### RBAC (Least Privilege)

```yaml
# ✅ Service account per application
apiVersion: v1
kind: ServiceAccount
metadata:
  name: myapp

---
# ✅ Minimal permissions needed
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: myapp-role
rules:
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get", "list", "watch"]
  resourceNames: ["myapp-config"]  # Only specific configmap

---
# ✅ Bind role to service account
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: myapp-binding
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: myapp-role
subjects:
- kind: ServiceAccount
  name: myapp
  namespace: default
```

**Principle:** Pod runs as non-root user with minimal API access

### Secrets Management

```bash
# ✅ Use external secrets (Vault, AWS Secrets Manager, sealed-secrets)
# ❌ DON'T: Hardcode secrets in YAML or environment variables

# ✅ DO: Use sealed-secrets
kubectl apply -f sealed-secrets/cert.yaml
kubectl create secret generic db-password --from-literal=password=XXX -o yaml | \
  kubeseal --format yaml > secrets/db-password-sealed.yaml

# ✅ Apply sealed secret (auto-decrypts in cluster)
kubectl apply -f secrets/db-password-sealed.yaml
```

---

## 🚀 Performance & Optimization

### Resource Sizing (Data-Driven)

```bash
# 1. Deploy with minimal resources
resources:
  requests: {cpu: 50m, memory: 128Mi}
  limits: {cpu: 200m, memory: 512Mi}

# 2. Monitor actual usage
kubectl top pods -n myapp

# 3. Adjust based on metrics
# If consistently >80% of limit → increase limit
# If consistently <20% of request → decrease request
```

### Horizontal Pod Autoscaling (HPA)

```yaml
# ✅ Auto-scale based on CPU or custom metrics
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: myapp-hpa
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: myapp
  minReplicas: 3
  maxReplicas: 10
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 70  # Scale up at 70% CPU
  - type: Resource
    resource:
      name: memory
      target:
        type: Utilization
        averageUtilization: 80  # Scale up at 80% memory
  behavior:
    scaleDown:
      stabilizationWindowSeconds: 300
      policies:
      - type: Percent
        value: 50  # Scale down by max 50% per period
        periodSeconds: 60
```

### Cluster Resource Quotas

```yaml
# ✅ Prevent one app from hogging all cluster resources
apiVersion: v1
kind: ResourceQuota
metadata:
  name: app-quota
  namespace: myapp
spec:
  hard:
    cpu: "8"
    memory: "32Gi"
    pods: "50"
    persistentvolumeclaims: "5"
  scopes:
  - NotTerminating  # Apply only to non-terminal pods
```

---

## 🔍 Troubleshooting Patterns

### Debugging Checklist

```bash
# 1. Pod status
kubectl describe pod <pod-name> -n <namespace>
# Look for: events, conditions, resource requests vs node capacity

# 2. Logs
kubectl logs <pod-name> -n <namespace> --tail=100 --timestamps=true
kubectl logs <pod-name> -n <namespace> -c <container-name>  # Multi-container
kubectl logs <pod-name> -n <namespace> -p  # Previous container (crashed)

# 3. Resource usage
kubectl top pod <pod-name> -n <namespace>
kubectl top nodes

# 4. Events
kubectl get events -n <namespace> --sort-by='.lastTimestamp'

# 5. Probes
kubectl describe pod <pod-name> | grep -A 5 "Liveness\|Readiness\|Startup"

# 6. Resource requests vs available
kubectl describe node <node-name> | grep -A 20 "Allocated resources"
```

### Common Issues & Solutions

| Symptom | Cause | Solution |
|---------|-------|----------|
| `CrashLoopBackOff` | App crashes immediately | Check logs: `kubectl logs <pod> -p` |
| `ImagePullBackOff` | Image not found/accessible | Check image URL, registry credentials |
| `Pending` | No node can fit pod | Check resource requests vs node capacity, PVC availability |
| `NotReady` | Readiness probe failing | Check app logs, probe configuration, port availability |
| `EvictedPod` | Node out of resources | Increase node resources or reduce pod replicas |

---

## 📋 Pre-Production Checklist

- [ ] All pods have resource requests AND limits
- [ ] All pods have liveness + readiness probes
- [ ] Min 3 replicas for critical services
- [ ] Pod Disruption Budgets for stateful services
- [ ] Network Policies (default deny + explicit allow)
- [ ] RBAC configured (least privilege)
- [ ] Secrets NOT in Git (use sealed-secrets or external vault)
- [ ] Logging to stdout (JSON format)
- [ ] Prometheus metrics exposed
- [ ] AlertManager configured for critical alerts
- [ ] Backup strategy documented (and tested)
- [ ] Disaster recovery runbook written
- [ ] Security audit completed (Kubesec, kube-bench)
- [ ] Load test passed (measure max capacity)
- [ ] Rolling update test passed (zero downtime update)

---

## 🔗 References

- [Kubernetes Best Practices](https://kubernetes.io/docs/concepts/configuration/overview/)
- [Pod Security Standards](https://kubernetes.io/docs/concepts/security/pod-security-standards/)
- [Network Policies](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
- [RBAC](https://kubernetes.io/docs/reference/access-authn-authz/rbac/)
- [Prometheus Operator](https://prometheus-operator.dev/)
- [CNCF Best Practices](https://www.cncf.io/blog/2021/12/15/12-kubernetes-best-practices/)

---

**Last Updated:** 2026-01-08  
**Source:** Kubernetes official docs + Fluxibri lessons learned  
**Status:** Production-ready patterns
