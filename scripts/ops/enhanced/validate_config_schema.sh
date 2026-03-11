#!/usr/bin/env bash
# Enhanced configuration validation for Fluxibri cluster
# Validates config-global.yaml schema and detects configuration drift

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"

CONFIG_PATH="${1:-$REPO_ROOT/deploy/k3s/config-global.yaml}"
VALIDATION_MODE="${2:-strict}"  # strict|warn|fix

log() {
    echo "[config-validation] $*"
}

warn() {
    echo "[config-validation] warning: $*" >&2
}

die() {
    echo "[config-validation] error: $*" >&2
    exit 1
}

require_bin() {
    command -v "$1" >/dev/null 2>&1 || die "missing required binary: $1"
}

# Validate YAML syntax
validate_yaml_syntax() {
    log "Validating YAML syntax..."
    if ! python3 -c "import yaml; yaml.safe_load(open('$CONFIG_PATH'))" 2>/dev/null; then
        die "Invalid YAML syntax in $CONFIG_PATH"
    fi
    log "✓ YAML syntax valid"
}

# Validate required sections
validate_required_sections() {
    log "Validating required sections..."
    
    python3 -c "
import yaml
import sys

with open('$CONFIG_PATH') as f:
    data = yaml.safe_load(f)

required_sections = ['registry', 'cluster', 'resources', 'features']
missing = [s for s in required_sections if s not in data]

if missing:
    print(f'Missing required sections: {missing}', file=sys.stderr)
    sys.exit(1)
"
    log "✓ All required sections present"
}

# Validate registry configuration
validate_registry_config() {
    log "Validating registry configuration..."
    
    python3 -c "
import yaml
import re
import sys

with open('$CONFIG_PATH') as f:
    data = yaml.safe_load(f)

registry = data.get('registry', {})
required_registry = ['url', 'host', 'port']
missing = [r for r in required_registry if r not in registry]

if missing:
    print(f'Missing registry config: {missing}', file=sys.stderr)
    sys.exit(1)

# Validate URL format (allow both http and https, with or without port, or just hostname:port)
url = registry.get('url', '')
if url:
    # Allow formats like: registry.registry.svc.cluster.local:5000 or http://registry:5000
    if not re.match(r'^(https?://)?[^/]+(:\d+)?$', url):
        print(f'Invalid registry URL format: {url}', file=sys.stderr)
        sys.exit(1)
"
    log "✓ Registry configuration valid"
}

# Validate cluster nodes
validate_cluster_nodes() {
    log "Validating cluster nodes..."
    
    python3 -c "
import yaml
import ipaddress

with open('$CONFIG_PATH') as f:
    data = yaml.safe_load(f)

cluster = data.get('cluster', {})
nodes = cluster.get('nodes', [])

if not nodes:
    print('No nodes defined in cluster configuration', file=sys.stderr)
    sys.exit(1)

for i, node in enumerate(nodes):
    if not isinstance(node, dict):
        print(f'Node {i} is not a dictionary', file=sys.stderr)
        sys.exit(1)
    
    required_fields = ['name', 'ip', 'arch', 'role']
    missing = [f for f in required_fields if f not in node]
    if missing:
        print(f'Node {i} missing fields: {missing}', file=sys.stderr)
        sys.exit(1)
    
    # Validate IP address
    try:
        ipaddress.ip_address(node['ip'])
    except ValueError:
        print(f'Node {i} has invalid IP: {node[\"ip\"]}', file=sys.stderr)
        sys.exit(1)
"
    node_count=$(python3 -c "
import yaml
with open('$CONFIG_PATH') as f:
    data = yaml.safe_load(f)
print(len(data.get('cluster', {}).get('nodes', [])))
")
    log "✓ Validated $node_count cluster nodes"
}

# Validate resource tiers
validate_resource_tiers() {
    log "Validating resource tiers..."
    
    python3 -c "
import yaml

with open('$CONFIG_PATH') as f:
    data = yaml.safe_load(f)

resources = data.get('resources', {})
tiers = resources.get('tiers', {})

if not tiers:
    print('No resource tiers defined', file=sys.stderr)
    sys.exit(1)

required_tiers = ['minimal', 'small', 'medium', 'gpu']
missing_tiers = [t for t in required_tiers if t not in tiers]

if missing_tiers:
    print(f'Missing required resource tiers: {missing_tiers}', file=sys.stderr)
    sys.exit(1)

for tier_name, tier_config in tiers.items():
    if not isinstance(tier_config, dict):
        print(f'Tier {tier_name} is not a dictionary', file=sys.stderr)
        sys.exit(1)
    
    for limit_type in ['requests', 'limits']:
        if limit_type not in tier_config:
            print(f'Tier {tier_name} missing {limit_type}', file=sys.stderr)
            sys.exit(1)
        
        limits = tier_config[limit_type]
        for resource in ['cpu', 'memory']:
            if resource not in limits:
                print(f'Tier {tier_name} {limit_type} missing {resource}', file=sys.stderr)
                sys.exit(1)
"
    log "✓ Resource tiers configuration valid"
}

# Detect hardcoded values
detect_hardcoded_values() {
    log "Detecting hardcoded values..."
    
    # Find files with hardcoded registry URLs
    hardcoded_files=$(find "$REPO_ROOT/deploy/k3s" -name "*.yaml" -o -name "*.yml" | \
        xargs grep -l "registry\.registry\.svc\.cluster\.local:5000" 2>/dev/null | \
        grep -v "config-global.yaml" || true)
    
    if [ -n "$hardcoded_files" ]; then
        warn "Found hardcoded registry URLs in:"
        echo "$hardcoded_files" | sed 's/^/  /'
        
        if [ "$VALIDATION_MODE" = "fix" ]; then
            log "Attempting to fix hardcoded values..."
            echo "$hardcoded_files" | while read -r file; do
                if [ -n "$file" ]; then
                    sed -i 's/registry\.registry\.svc\.cluster\.local:5000/${REGISTRY_URL}/g' "$file"
                    log "Fixed hardcoded URL in $file"
                fi
            done
        fi
    fi
    
    # Find files with hardcoded IPs
    ip_files=$(find "$REPO_ROOT/deploy/k3s" -name "*.yaml" -o -name "*.yml" | \
        xargs grep -l "192\.168\." 2>/dev/null | \
        grep -v "config-global.yaml" || true)
    
    if [ -n "$ip_files" ]; then
        warn "Found hardcoded IP addresses in:"
        echo "$ip_files" | sed 's/^/  /'
    fi
    
    log "✓ Hardcoded value detection complete"
}

# Validate feature flags
validate_feature_flags() {
    log "Validating feature flags..."
    
    python3 -c "
import yaml

with open('$CONFIG_PATH') as f:
    data = yaml.safe_load(f)

features = data.get('features', {})
required_features = ['llama-box', 'tekton', 'kepler', 'prometheus', 'grafana', 'openwebui', 'n8n']

for feature in required_features:
    if feature not in features:
        print(f'Missing feature flag: {feature}', file=sys.stderr)
        sys.exit(1)
    
    if not isinstance(features[feature], bool):
        print(f'Feature flag {feature} is not boolean', file=sys.stderr)
        sys.exit(1)
"
    log "✓ Feature flags configuration valid"
}

# Main validation function
main() {
    log "Starting configuration validation for $CONFIG_PATH"
    log "Validation mode: $VALIDATION_MODE"
    
    require_bin python3
    require_bin kubectl
    
    validate_yaml_syntax
    validate_required_sections
    validate_registry_config
    validate_cluster_nodes
    validate_resource_tiers
    validate_feature_flags
    detect_hardcoded_values
    
    log "✓ Configuration validation complete"
    log "All validations passed"
}

# Run validation
main "$@"