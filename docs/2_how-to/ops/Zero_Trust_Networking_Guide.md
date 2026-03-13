# Zero Trust Networking Guide

## Overview

This guide implements Zero Trust networking principles for Fluxibri using Kubernetes-native components and modern security practices. It replaces hardcoded values and complex configurations with elegant, maintainable solutions.

## Current State Analysis

### ✅ Existing Zero Trust Components

1. **Network Policies**: Comprehensive zero-trust networking with explicit allow rules
2. **Netbird Mesh**: Already deployed for internal node-to-node communication
3. **Pod Security Standards**: Restricted profiles applied cluster-wide
4. **RBAC**: Proper role-based access control

### 🎯 **Improvement Focus: Elegance & Maintainability**

Rather than adding complexity, we enhance existing patterns with:
- **Configuration as Code**: Single source of truth for all network policies
- **Dynamic Discovery**: Service mesh integration for automatic service discovery
- **Policy as Code**: GitOps-driven network policy management
- **Zero Trust Architecture**: Defense-in-depth with Twingate for external access

## Twingate Integration

### Why Twingate?

**Advantages over traditional VPNs:**
- **Zero Trust Architecture**: Never trust, always verify
- **Micro-segmentation**: Granular access control per service
- **No Hardcoded IPs**: Dynamic service discovery
- **Elegant Implementation**: Clean Kubernetes integration
- **Production-Ready**: Enterprise-grade security

**Comparison with existing Netbird:**
- **Netbird**: Internal mesh networking (node-to-node)
- **Twingate**: External Zero Trust access (user-to-service)

### Twingate Architecture

```yaml
# Twingate Components (Kubernetes-native)
apiVersion: apps/v1
kind: Deployment
metadata:
  name: twingate-connector
  namespace: twingate
spec:
  replicas: 3  # High availability
  selector:
    matchLabels:
      app: twingate-connector
  template:
    metadata:
      labels:
        app: twingate-connector
    spec:
      serviceAccountName: twingate-connector
      containers:
      - name: twingate-connector
        image: twingate/connector:latest
        env:
        - name: TWINGATE_NETWORK
          valueFrom:
            configMapKeyRef:
              name: twingate-config
              key: network-name
        - name: TWINGATE_ACCESS_TOKEN
          valueFrom:
            secretKeyRef:
              name: twingate-secrets
              key: access-token
        - name: TWINGATE_REFRESH_TOKEN
          valueFrom:
            secretKeyRef:
              name: twingate-secrets
              key: refresh-token
        - name: TWINGATE_CONNECTOR_TOKEN
          valueFrom:
            secretKeyRef:
              name: twingate-secrets
              key: connector-token
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            cpu: 500m
            memory: 1Gi
```

### Twingate Configuration Pattern

```yaml
# Twingate Configuration (Single Source of Truth)
apiVersion: v1
kind: ConfigMap
metadata:
  name: twingate-config
  namespace: twingate
data:
  network-name: "your-twingate-network"
data:
  # Service definitions - No hardcoded IPs
  services.yaml: |
    services:
      - name: "fluxibri-admin"
        description: "Fluxibri cluster administration"
        protocol: "tcp"
        port: 6443  # Kubernetes API
        target: "kubernetes.default.svc.cluster.local"
        
      - name: "fluxibri-monitoring"
        description: "Monitoring dashboard access"
        protocol: "tcp"
        port: 3000  # Grafana
        target: "grafana.monitoring.svc.cluster.local"
        
      - name: "fluxibri-registry"
        description: "Container registry access"
        protocol: "tcp"
        port: 5000
        target: "registry.registry.svc.cluster.local"
        
      - name: "fluxibri-llama-box"
        description: "LLM inference access"
        protocol: "tcp"
        port: 8080
        target: "llama-box-server.llama-box-system.svc.cluster.local"

  # Access policies - Role-based
  policies.yaml: |
    policies:
      - name: "cluster-admins"
        description: "Full cluster access"
        users:
          - "admin@fluxibri.ai"
        services:
          - "fluxibri-admin"
          - "fluxibri-monitoring"
          - "fluxibri-registry"
          - "fluxibri-llama-box"
          
      - name: "developers"
        description: "Development access"
        users:
          - "*.dev@fluxibri.ai"
        services:
          - "fluxibri-monitoring"
          - "fluxibri-llama-box"
          
      - name: "monitoring"
        description: "Monitoring-only access"
        users:
          - "monitoring@fluxibri.ai"
        services:
          - "fluxibri-monitoring"
```

## Enhanced Network Policy Management

### Dynamic Network Policy Generator

```bash
#!/usr/bin/env bash
# Dynamic Network Policy Generator
# Replaces hardcoded policies with service-discovery-driven approach

generate_network_policies() {
    local namespace="$1"
    local policy_type="$2"  # ingress|egress|both
    
    # Generate policies based on service discovery
    kubectl get services -n "$namespace" -o json | \
    jq -r '.items[] | select(.spec.type == "ClusterIP") | .metadata.name' | \
    while read -r service; do
        cat <<EOF
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: ${service}-policy
  namespace: ${namespace}
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/service: "${service}"
spec:
  podSelector:
    matchLabels:
      app: ${service}
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          fluxibri.ai/allowed: "true"
    ports:
    - protocol: TCP
      port: ${service_port}
  egress:
  - to:
    - namespaceSelector:
        matchLabels:
          fluxibri.ai/allowed: "true"
    ports:
    - protocol: TCP
      port: ${service_port}
---
EOF
    done
}
```

### Policy as Code with GitOps

```yaml
# GitOps Network Policy Management
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: network-policies
  namespace: argocd
spec:
  project: default
  source:
    repoURL: https://github.com/mfahsold/fluxibri_core.git
    targetRevision: HEAD
    path: deploy/k3s/security/network-policies
  destination:
    server: https://kubernetes.default.svc
    namespace: fluxibri
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
    syncOptions:
    - CreateNamespace=true
```

## Service Mesh Integration

### Istio Configuration (Optional Enhancement)

```yaml
# Istio Gateway Configuration
apiVersion: networking.istio.io/v1alpha3
kind: Gateway
metadata:
  name: fluxibri-gateway
  namespace: istio-system
spec:
  selector:
    istio: ingressgateway
  servers:
  - port:
      number: 443
      name: https
      protocol: HTTPS
    tls:
      mode: SIMPLE
      credentialName: fluxibri-tls-secret
    hosts:
    - "*.fluxibri.ai"
---
# Virtual Service for Zero Trust Routing
apiVersion: networking.istio.io/v1alpha3
kind: VirtualService
metadata:
  name: fluxibri-routing
  namespace: istio-system
spec:
  hosts:
  - "*.fluxibri.ai"
  gateways:
  - fluxibri-gateway
  http:
  - match:
    - uri:
        prefix: /monitoring
    route:
    - destination:
        host: grafana.monitoring.svc.cluster.local
        port:
          number: 3000
    fault:
      delay:
        percentage:
          value: 0.1
        fixedDelay: 5s
  - match:
    - uri:
        prefix: /registry
    route:
    - destination:
        host: registry.registry.svc.cluster.local
        port:
          number: 5000
```

## Configuration Management Improvements

### Eliminating Hardcoded Values

```yaml
# Before: Hardcoded values
apiVersion: v1
kind: Service
metadata:
  name: llama-box-server
spec:
  ports:
  - port: 8080
    targetPort: 8080
  selector:
    app: llama-box-server
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: llama-box-policy
spec:
  podSelector:
    matchLabels:
      app: llama-box-server
  ingress:
  - from:
    - ipBlock:
        cidr: 192.168.1.0/24  # Hardcoded IP range
    ports:
    - protocol: TCP
      port: 8080

# After: Configuration-driven
apiVersion: v1
kind: ConfigMap
metadata:
  name: service-config
data:
  llama-box-port: "8080"
  allowed-networks: "192.168.1.0/24"
---
apiVersion: v1
kind: Service
metadata:
  name: llama-box-server
spec:
  ports:
  - port: $(LLAMA_BOX_PORT)
    targetPort: $(LLAMA_BOX_PORT)
  selector:
    app: llama-box-server
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: llama-box-policy
spec:
  podSelector:
    matchLabels:
      app: llama-box-server
  ingress:
  - from:
    - ipBlock:
        cidr: $(ALLOWED_NETWORKS)
    ports:
    - protocol: TCP
      port: $(LLAMA_BOX_PORT)
```

### Dynamic Configuration with Kustomize

```yaml
# kustomization.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

configMapGenerator:
- name: service-config
  literals:
  - llama-box-port=8080
  - allowed-networks=192.168.1.0/24

vars:
- name: LLAMA_BOX_PORT
  objref:
    kind: ConfigMap
    name: service-config
    apiVersion: v1
  fieldref:
    fieldpath: data.llama-box-port
- name: ALLOWED_NETWORKS
  objref:
    kind: ConfigMap
    name: service-config
    apiVersion: v1
  fieldref:
    fieldpath: data.allowed-networks

patchesStrategicMerge:
- service-patch.yaml
- network-policy-patch.yaml
```

## Implementation Guide

### Phase 1: Twingate Deployment

```bash
# 1. Create Twingate namespace
kubectl create namespace twingate

# 2. Create secrets
kubectl create secret generic twingate-secrets \
  --from-literal=access-token="$TWINGATE_ACCESS_TOKEN" \
  --from-literal=refresh-token="$TWINGATE_REFRESH_TOKEN" \
  --from-literal=connector-token="$TWINGATE_CONNECTOR_TOKEN" \
  -n twingate

# 3. Deploy Twingate
kubectl apply -f deploy/k3s/security/twingate/

# 4. Configure Twingate (via Twingate admin console)
# - Create services based on ConfigMap definitions
# - Set up user groups and access policies
```

### Phase 2: Enhanced Network Policies

```bash
# 1. Generate dynamic policies
./scripts/ops/enhanced/generate_network_policies.sh monitoring
./scripts/ops/enhanced/generate_network_policies.sh llama-box-system

# 2. Apply policies
kubectl apply -f deploy/k3s/security/enhanced-network-policies/

# 3. Validate policies
./scripts/ops/enhanced/validate_network_policies.sh
```

### Phase 3: Service Mesh Integration (Optional)

```bash
# 1. Install Istio
istioctl install --set values.defaultRevision=default

# 2. Configure Gateway
kubectl apply -f deploy/k3s/security/istio-gateway/

# 3. Configure Virtual Services
kubectl apply -f deploy/k3s/security/istio-virtual-services/
```

## Monitoring & Observability

### Zero Trust Metrics

```yaml
# PrometheusRule for Zero Trust Monitoring
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: zero-trust-monitoring
  namespace: monitoring
spec:
  groups:
  - name: zero-trust
    rules:
    - alert: UnauthorizedAccessAttempt
      expr: increase(twingate_connector_denied_connections_total[5m]) > 0
      for: 1m
      labels:
        severity: warning
      annotations:
        summary: "Unauthorized access attempt detected"
        
    - alert: NetworkPolicyViolation
      expr: increase(kube_networkpolicy_denied_connections_total[5m]) > 0
      for: 1m
      labels:
        severity: critical
      annotations:
        summary: "Network policy violation detected"
        
    - alert: ServiceMeshFailure
      expr: istio_request_total{response_code!~"2.."} > 0
      for: 2m
      labels:
        severity: warning
      annotations:
        summary: "Service mesh request failures detected"
```

## Security Best Practices

### 1. **Principle of Least Privilege**
- Each service only allows necessary traffic
- User access is role-based and time-limited
- Network policies are deny-by-default

### 2. **Defense in Depth**
- Multiple layers of security (network, application, identity)
- Service mesh encryption for internal traffic
- Twingate for external access control

### 3. **Continuous Monitoring**
- Real-time security event monitoring
- Automated policy violation alerts
- Regular security posture assessments

### 4. **Configuration Management**
- All configurations in version control
- Automated validation and testing
- GitOps-driven deployments

## Cost Optimization

### Twingate Pricing Strategy
- **Free Tier**: Up to 5 users (suitable for small teams)
- **Professional**: $7/user/month (recommended for production)
- **Enterprise**: Custom pricing (for large deployments)

### Resource Optimization
- **Twingate Connectors**: 3 replicas for HA, auto-scaling based on load
- **Network Policies**: Generated dynamically, no manual maintenance
- **Service Mesh**: Optional, only deploy if needed for advanced features

## Migration Strategy

### From Current State
1. **Phase 1**: Deploy Twingate alongside existing VPN
2. **Phase 2**: Migrate users to Twingate
3. **Phase 3**: Remove legacy VPN components
4. **Phase 4**: Enhance with service mesh (optional)

### Rollback Plan
- Keep existing VPN configuration during transition
- Twingate can be disabled without affecting cluster operations
- Network policies are additive, not disruptive

## Conclusion

This Zero Trust networking implementation provides:

1. **Elegant Architecture**: No hardcoded values, configuration-driven approach
2. **Enhanced Security**: Multi-layered defense with Twingate and service mesh
3. **Operational Excellence**: GitOps-driven management and automated monitoring
4. **Cost Efficiency**: Optimized resource usage and flexible pricing
5. **Future-Proof**: Scalable architecture that grows with the cluster

The solution replaces complex, hardcoded configurations with maintainable, Kubernetes-native implementations that follow industry best practices for Zero Trust networking.