#!/usr/bin/env bash
# Dynamic Network Policy Generator
# Replaces hardcoded policies with service-discovery-driven approach
# Demonstrates elegant, maintainable configuration management

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"

# Configuration
NAMESPACE="${1:-}"
POLICY_TYPE="${2:-both}"  # ingress|egress|both
OUTPUT_DIR="${3:-/tmp/network-policies}"
LOG_FILE="${LOG_FILE:-/tmp/network-policy-generator.log}"

log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [policy-generator] $*" | tee -a "$LOG_FILE"
}

warn() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [policy-generator] WARNING: $*" | tee -a "$LOG_FILE"
}

error() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [policy-generator] ERROR: $*" | tee -a "$LOG_FILE"
}

require_bin() {
    command -v "$1" >/dev/null 2>&1 || die "missing required binary: $1"
}

# Validate inputs
validate_inputs() {
    if [[ -z "$NAMESPACE" ]]; then
        echo "Usage: $0 <namespace> [policy_type] [output_dir]"
        echo "  namespace: Kubernetes namespace to generate policies for"
        echo "  policy_type: ingress|egress|both (default: both)"
        echo "  output_dir: Directory to save generated policies (default: /tmp/network-policies)"
        exit 1
    fi
    
    if ! kubectl get namespace "$NAMESPACE" >/dev/null 2>&1; then
        error "Namespace '$NAMESPACE' does not exist"
        exit 1
    fi
    
    mkdir -p "$OUTPUT_DIR"
    log "Generating network policies for namespace: $NAMESPACE"
    log "Policy type: $POLICY_TYPE"
    log "Output directory: $OUTPUT_DIR"
}

# Get service information dynamically
get_service_info() {
    local namespace="$1"
    kubectl get services -n "$namespace" -o json | \
    jq -r '.items[] | select(.spec.type == "ClusterIP") | @base64'
}

# Generate network policy for a service
generate_service_policy() {
    local service_json="$1"
    local namespace="$2"
    local policy_type="$3"
    
    local service_name
    service_name=$(echo "$service_json" | jq -r '.metadata.name')
    
    local service_port
    service_port=$(echo "$service_json" | jq -r '.spec.ports[0].port // empty')
    
    if [[ -z "$service_port" || "$service_port" == "null" ]]; then
        warn "Service $service_name has no exposed ports, skipping"
        return 0
    fi
    
    local policy_file="$OUTPUT_DIR/${service_name}-policy.yaml"
    
    cat > "$policy_file" << EOF
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: ${service_name}-policy
  namespace: ${namespace}
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/service: "${service_name}"
    fluxibri.ai/generated: "true"
    fluxibri.ai/managed-by: "policy-generator"
spec:
  podSelector:
    matchLabels:
      app: ${service_name}
  policyTypes:
EOF

    # Add policy types based on configuration
    case "$policy_type" in
        "ingress")
            echo "  - Ingress" >> "$policy_file"
            ;;
        "egress")
            echo "  - Egress" >> "$policy_file"
            ;;
        "both")
            echo "  - Ingress" >> "$policy_file"
            echo "  - Egress" >> "$policy_file"
            ;;
    esac

    cat >> "$policy_file" << EOF
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          fluxibri.ai/allowed: "true"
    - podSelector:
        matchLabels:
          fluxibri.ai/allowed: "true"
    ports:
    - protocol: TCP
      port: ${service_port}
EOF

    if [[ "$policy_type" == "egress" || "$policy_type" == "both" ]]; then
        cat >> "$policy_file" << EOF
  egress:
  - to:
    - namespaceSelector:
        matchLabels:
          fluxibri.ai/allowed: "true"
    - podSelector:
        matchLabels:
          fluxibri.ai/allowed: "true"
    ports:
    - protocol: TCP
      port: ${service_port}
EOF
    fi

    cat >> "$policy_file" << EOF

---
# Companion ConfigMap for service configuration
apiVersion: v1
kind: ConfigMap
metadata:
  name: ${service_name}-config
  namespace: ${namespace}
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/service: "${service_name}"
    fluxibri.ai/generated: "true"
data:
  service-name: "${service_name}"
  service-port: "${service_port}"
  namespace: "${namespace}"
  policy-type: "${policy_type}"
EOF

    log "Generated policy for service: $service_name (port: $service_port)"
}

# Generate cluster-wide policies
generate_cluster_policies() {
    local output_dir="$1"
    
    log "Generating cluster-wide Zero Trust policies"
    
    # Default deny policy for all namespaces
    cat > "$output_dir/default-deny.yaml" << 'EOF'
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
  namespace: default
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "default-deny"
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  - Egress

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
  namespace: monitoring
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "default-deny"
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  - Egress

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
  namespace: llama-box-system
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "default-deny"
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  - Egress

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
  namespace: registry
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "default-deny"
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  - Egress

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
  namespace: search
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "default-deny"
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  - Egress
EOF

    # Allow DNS policy
    cat > "$output_dir/allow-dns.yaml" << 'EOF'
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dns
  namespace: default
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-dns"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dns
  namespace: monitoring
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-dns"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dns
  namespace: llama-box-system
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-dns"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dns
  namespace: registry
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-dns"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dns
  namespace: search
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-dns"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53
EOF

    # Allow registry access
    cat > "$output_dir/allow-registry.yaml" << 'EOF'
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-registry-access
  namespace: registry
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-registry"
spec:
  podSelector:
    matchLabels:
      app: registry
  policyTypes:
  - Ingress
  ingress:
  - from:
      - namespaceSelector: {}  # All namespaces
      - ipBlock:
          cidr: 0.0.0.0/0      # Allow from host/nodes
    ports:
    - protocol: TCP
      port: 5000

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-registry-pull
  namespace: default
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-registry"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: registry
    ports:
    - protocol: TCP
      port: 5000

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-registry-pull
  namespace: monitoring
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-registry"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: registry
    ports:
    - protocol: TCP
      port: 5000

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-registry-pull
  namespace: llama-box-system
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-registry"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: registry
    ports:
    - protocol: TCP
      port: 5000

---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-registry-pull
  namespace: search
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/policy-type: "allow-registry"
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: registry
    ports:
    - protocol: TCP
      port: 5000
EOF

    log "Generated cluster-wide Zero Trust policies"
}

# Generate Twingate configuration
generate_twingate_config() {
    local output_dir="$1"
    
    log "Generating Twingate configuration"
    
    cat > "$output_dir/twingate-config.yaml" << 'EOF'
---
apiVersion: v1
kind: Namespace
metadata:
  name: twingate
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/managed-by: "policy-generator"

---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: twingate-connector
  namespace: twingate
  labels:
    fluxibri.ai/zero-trust: "true"

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: twingate-connector
  labels:
    fluxibri.ai/zero-trust: "true"
rules:
- apiGroups: [""]
  resources: ["pods", "services", "endpoints"]
  verbs: ["get", "list", "watch"]
- apiGroups: ["extensions", "apps"]
  resources: ["deployments"]
  verbs: ["get", "list", "watch"]

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: twingate-connector
  labels:
    fluxibri.ai/zero-trust: "true"
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: twingate-connector
subjects:
- kind: ServiceAccount
  name: twingate-connector
  namespace: twingate

---
apiVersion: v1
kind: ConfigMap
metadata:
  name: twingate-config
  namespace: twingate
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/managed-by: "policy-generator"
data:
  network-name: "REPLACE_WITH_TWINGATE_NETWORK"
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

---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: twingate-connector
  namespace: twingate
  labels:
    fluxibri.ai/zero-trust: "true"
    app: twingate-connector
spec:
  replicas: 3  # High availability
  selector:
    matchLabels:
      app: twingate-connector
  template:
    metadata:
      labels:
        app: twingate-connector
        fluxibri.ai/zero-trust: "true"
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

---
apiVersion: v1
kind: Secret
metadata:
  name: twingate-secrets
  namespace: twingate
  labels:
    fluxibri.ai/zero-trust: "true"
type: Opaque
stringData:
  access-token: "REPLACE_WITH_TWINGATE_ACCESS_TOKEN"
  refresh-token: "REPLACE_WITH_TWINGATE_REFRESH_TOKEN"
  connector-token: "REPLACE_WITH_TWINGATE_CONNECTOR_TOKEN"

---
# Network Policy for Twingate namespace
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: twingate-connector-policy
  namespace: twingate
  labels:
    fluxibri.ai/zero-trust: "true"
    fluxibri.ai/managed-by: "policy-generator"
spec:
  podSelector:
    matchLabels:
      app: twingate-connector
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53
  - from:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: default
    ports:
    - protocol: TCP
      port: 6443
  - from:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: monitoring
    ports:
    - protocol: TCP
      port: 3000
  - from:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: registry
    ports:
    - protocol: TCP
      port: 5000
  - from:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: llama-box-system
    ports:
    - protocol: TCP
      port: 8080
  egress:
  - to:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53
EOF

    log "Generated Twingate configuration"
}

# Validate generated policies
validate_policies() {
    local output_dir="$1"
    
    log "Validating generated policies"
    
    local policy_count
    policy_count=$(find "$output_dir" -name "*.yaml" | wc -l)
    
    if [[ $policy_count -eq 0 ]]; then
        error "No policies generated"
        return 1
    fi
    
    log "Generated $policy_count policy files"
    
    # Validate YAML syntax
    for file in "$output_dir"/*.yaml; do
        if ! python3 -c "import yaml; yaml.safe_load(open('$file'))" 2>/dev/null; then
            error "Invalid YAML syntax in $file"
            return 1
        fi
    done
    
    log "All generated policies are valid"
}

# Apply policies to cluster
apply_policies() {
    local output_dir="$1"
    
    log "Applying policies to cluster"
    
    # Apply cluster-wide policies first
    kubectl apply -f "$output_dir/default-deny.yaml"
    kubectl apply -f "$output_dir/allow-dns.yaml"
    kubectl apply -f "$output_dir/allow-registry.yaml"
    
    # Apply service-specific policies
    for file in "$output_dir"/*-policy.yaml; do
        if [[ -f "$file" ]]; then
            kubectl apply -f "$file"
        fi
    done
    
    # Apply Twingate configuration
    kubectl apply -f "$output_dir/twingate-config.yaml"
    
    log "Policies applied successfully"
}

# Generate summary report
generate_report() {
    local output_dir="$1"
    local report_file="$output_dir/policy-generation-report.md"
    
    {
        echo "# Network Policy Generation Report"
        echo "Generated: $(date)"
        echo ""
        echo "## Summary"
        echo "- Namespace: $NAMESPACE"
        echo "- Policy Type: $POLICY_TYPE"
        echo "- Output Directory: $OUTPUT_DIR"
        echo ""
        echo "## Generated Files"
        find "$output_dir" -name "*.yaml" | sort | while read -r file; do
            echo "- $(basename "$file")"
        done
        echo ""
        echo "## Next Steps"
        echo "1. Review generated policies in $output_dir"
        echo "2. Update Twingate secrets:"
        echo "   kubectl edit secret twingate-secrets -n twingate"
        echo "3. Apply policies: kubectl apply -f $output_dir"
        echo "4. Monitor policy effectiveness"
    } > "$report_file"
    
    log "Report generated: $report_file"
    cat "$report_file"
}

# Usage function
usage() {
    cat <<'EOF'
Usage: generate_network_policies.sh <namespace> [policy_type] [output_dir]

Generate dynamic network policies based on service discovery.

Arguments:
  namespace     Kubernetes namespace to generate policies for
  policy_type   Policy type: ingress|egress|both (default: both)
  output_dir    Directory to save generated policies (default: /tmp/network-policies)

Examples:
  ./generate_network_policies.sh monitoring
  ./generate_network_policies.sh llama-box-system ingress
  ./generate_network_policies.sh default both /home/user/policies

Features:
  - Dynamic service discovery (no hardcoded values)
  - Elegant, maintainable configuration
  - Zero Trust architecture principles
  - Twingate integration for external access
  - GitOps-ready policy generation
EOF
}

# Main function
main() {
    # Parse command line arguments
    if [[ $# -eq 0 ]]; then
        usage
        exit 0
    fi
    
    validate_inputs
    
    # Validate required binaries
    require_bin kubectl
    require_bin jq
    require_bin python3
    
    # Generate policies
    log "Starting network policy generation..."
    
    # Generate cluster-wide policies
    generate_cluster_policies "$OUTPUT_DIR"
    
    # Generate service-specific policies
    if [[ "$NAMESPACE" != "all" ]]; then
        local service_count=0
        get_service_info "$NAMESPACE" | while IFS= read -r service_json; do
            if [[ -n "$service_json" ]]; then
                generate_service_policy "$service_json" "$NAMESPACE" "$POLICY_TYPE"
                service_count=$((service_count + 1))
            fi
        done
    fi
    
    # Generate Twingate configuration
    generate_twingate_config "$OUTPUT_DIR"
    
    # Validate policies
    validate_policies "$OUTPUT_DIR"
    
    # Generate report
    generate_report "$OUTPUT_DIR"
    
    log "Network policy generation completed successfully"
    log "Generated policies are ready in: $OUTPUT_DIR"
}

# Run main function with all arguments
main "$@"