#!/usr/bin/env bash
# Circuit Breaker implementation for Fluxibri cluster
# Provides automatic failover and recovery for critical services

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"

# Configuration
CIRCUIT_BREAKER_CONFIG_FILE="${CIRCUIT_BREAKER_CONFIG_FILE:-$REPO_ROOT/scripts/ops/enhanced/circuit_breaker_config.json}"
STATE_FILE="${STATE_FILE:-/tmp/circuit_breaker_state.json}"
LOG_FILE="${LOG_FILE:-/tmp/circuit_breaker.log}"

# Default thresholds
FAILURE_THRESHOLD="${FAILURE_THRESHOLD:-5}"
RECOVERY_TIMEOUT="${RECOVERY_TIMEOUT:-300}"  # 5 minutes
CHECK_INTERVAL="${CHECK_INTERVAL:-30}"
MONITORING_INTERVAL="${MONITORING_INTERVAL:-10}"

# Circuit states
STATE_CLOSED="CLOSED"
STATE_OPEN="OPEN"
STATE_HALF_OPEN="HALF_OPEN"

log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [circuit-breaker] $*" | tee -a "$LOG_FILE"
}

warn() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [circuit-breaker] WARNING: $*" | tee -a "$LOG_FILE"
}

error() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [circuit-breaker] ERROR: $*" | tee -a "$LOG_FILE"
}

# Initialize state file if it doesn't exist
init_state_file() {
    if [[ ! -f "$STATE_FILE" ]]; then
        echo '{}' > "$STATE_FILE"
    fi
}

# Get circuit state for a service
get_circuit_state() {
    local service_name="$1"
    jq -r ".services[\"$service_name\"].state // \"$STATE_CLOSED\"" "$STATE_FILE" 2>/dev/null || echo "$STATE_CLOSED"
}

# Set circuit state for a service
set_circuit_state() {
    local service_name="$1"
    local state="$2"
    local timestamp="$3"
    
    jq ".services[\"$service_name\"] = {state: \"$state\", last_state_change: $timestamp}" "$STATE_FILE" > "$STATE_FILE.tmp" && mv "$STATE_FILE.tmp" "$STATE_FILE"
}

# Get failure count for a service
get_failure_count() {
    local service_name="$1"
    jq -r ".services[\"$service_name\"].failure_count // 0" "$STATE_FILE" 2>/dev/null || echo "0"
}

# Increment failure count for a service
increment_failure_count() {
    local service_name="$1"
    local current_count
    current_count=$(get_failure_count "$service_name")
    local new_count=$((current_count + 1))
    
    jq ".services[\"$service_name\"].failure_count = $new_count" "$STATE_FILE" > "$STATE_FILE.tmp" && mv "$STATE_FILE.tmp" "$STATE_FILE"
}

# Reset failure count for a service
reset_failure_count() {
    local service_name="$1"
    jq "del(.services[\"$service_name\"].failure_count)" "$STATE_FILE" > "$STATE_FILE.tmp" && mv "$STATE_FILE.tmp" "$STATE_FILE"
}

# Get last state change time for a service
get_last_state_change() {
    local service_name="$1"
    jq -r ".services[\"$service_name\"].last_state_change // 0" "$STATE_FILE" 2>/dev/null || echo "0"
}

# Check if recovery timeout has passed
is_recovery_timeout_passed() {
    local service_name="$1"
    local last_change
    last_change=$(get_last_state_change "$service_name")
    local current_time
    current_time=$(date +%s)
    local time_diff=$((current_time - last_change))
    
    if [[ $time_diff -gt $RECOVERY_TIMEOUT ]]; then
        return 0  # True
    else
        return 1  # False
    fi
}

# Health check functions for different services
check_registry_health() {
    local registry_url="$1"
    if curl -s --max-time 10 "$registry_url/v2/_catalog" >/dev/null 2>&1; then
        return 0
    else
        return 1
    fi
}

check_prometheus_health() {
    local prometheus_url="$1"
    if curl -s --max-time 10 "$prometheus_url/api/v1/query?query=up" >/dev/null 2>&1; then
        return 0
    else
        return 1
    fi
}

check_grafana_health() {
    local grafana_url="$1"
    if curl -s --max-time 10 "$grafana_url/api/health" >/dev/null 2>&1; then
        return 0
    else
        return 1
    fi
}

check_llama_box_health() {
    local llama_box_url="$1"
    if curl -s --max-time 10 "$llama_box_url/health" >/dev/null 2>&1; then
        return 0
    else
        return 1
    fi
}

check_openwebui_health() {
    local openwebui_url="$1"
    if curl -s --max-time 10 "$openwebui_url/api/v1/health" >/dev/null 2>&1; then
        return 0
    else
        return 1
    fi
}

# Execute health check for a service
execute_health_check() {
    local service_name="$1"
    local service_type="$2"
    local service_url="$3"
    
    case "$service_type" in
        "registry")
            check_registry_health "$service_url"
            ;;
        "prometheus")
            check_prometheus_health "$service_url"
            ;;
        "grafana")
            check_grafana_health "$service_url"
            ;;
        "llama-box")
            check_llama_box_health "$service_url"
            ;;
        "openwebui")
            check_openwebui_health "$service_url"
            ;;
        *)
            warn "Unknown service type: $service_type"
            return 1
            ;;
    esac
}

# Update circuit state based on health check result
update_circuit_state() {
    local service_name="$1"
    local service_type="$2"
    local service_url="$3"
    local current_state
    current_state=$(get_circuit_state "$service_name")
    local current_time
    current_time=$(date +%s)
    
    log "Checking service: $service_name (current state: $current_state)"
    
    case "$current_state" in
        "$STATE_CLOSED")
            if ! execute_health_check "$service_name" "$service_type" "$service_url"; then
                increment_failure_count "$service_name"
                local failure_count
                failure_count=$(get_failure_count "$service_name")
                log "Service $service_name failed (failure count: $failure_count)"
                
                if [[ $failure_count -ge $FAILURE_THRESHOLD ]]; then
                    log "Opening circuit for service: $service_name"
                    set_circuit_state "$service_name" "$STATE_OPEN" "$current_time"
                    reset_failure_count "$service_name"
                fi
                return 1
            else
                reset_failure_count "$service_name"
                return 0
            fi
            ;;
        "$STATE_OPEN")
            if is_recovery_timeout_passed "$service_name"; then
                log "Recovery timeout passed for service: $service_name, moving to HALF_OPEN"
                set_circuit_state "$service_name" "$STATE_HALF_OPEN" "$current_time"
                # Fall through to HALF_OPEN logic
            else
                log "Service $service_name is OPEN, skipping health check"
                return 1
            fi
            ;;
        "$STATE_HALF_OPEN")
            if execute_health_check "$service_name" "$service_type" "$service_url"; then
                log "Service $service_name recovered, closing circuit"
                set_circuit_state "$service_name" "$STATE_CLOSED" "$current_time"
                reset_failure_count "$service_name"
                return 0
            else
                log "Service $service_name still failing in HALF_OPEN state, reopening circuit"
                set_circuit_state "$service_name" "$STATE_OPEN" "$current_time"
                return 1
            fi
            ;;
    esac
}

# Monitor all services
monitor_services() {
    log "Starting circuit breaker monitoring"
    
    while true; do
        if [[ ! -f "$CIRCUIT_BREAKER_CONFIG_FILE" ]]; then
            warn "Configuration file not found: $CIRCUIT_BREAKER_CONFIG_FILE"
            sleep "$MONITORING_INTERVAL"
            continue
        fi
        
        # Read configuration and monitor each service
        local services
        services=$(jq -r '.services[] | @base64' "$CIRCUIT_BREAKER_CONFIG_FILE" 2>/dev/null || echo "")
        
        if [[ -z "$services" ]]; then
            warn "No services configured in $CIRCUIT_BREAKER_CONFIG_FILE"
            sleep "$MONITORING_INTERVAL"
            continue
        fi
        
        while IFS= read -r service_json; do
            if [[ -z "$service_json" ]]; then
                continue
            fi
            
            local service_name service_type service_url
            service_name=$(echo "$service_json" | jq -r '.name')
            service_type=$(echo "$service_json" | jq -r '.type')
            service_url=$(echo "$service_json" | jq -r '.url')
            
            if [[ "$service_name" == "null" || "$service_type" == "null" || "$service_url" == "null" ]]; then
                continue
            fi
            
            update_circuit_state "$service_name" "$service_type" "$service_url"
            
        done <<< "$services"
        
        sleep "$MONITORING_INTERVAL"
    done
}

# Get service status
get_service_status() {
    local service_name="$1"
    local state
    state=$(get_circuit_state "$service_name")
    local failure_count
    failure_count=$(get_failure_count "$service_name")
    local last_change
    last_change=$(get_last_state_change "$service_name")
    
    echo "Service: $service_name"
    echo "State: $state"
    echo "Failure Count: $failure_count"
    echo "Last State Change: $(date -d "@$last_change" 2>/dev/null || echo 'Never')"
}

# List all services and their states
list_services() {
    log "Listing all services and their circuit states:"
    
    if [[ ! -f "$CIRCUIT_BREAKER_CONFIG_FILE" ]]; then
        warn "Configuration file not found: $CIRCUIT_BREAKER_CONFIG_FILE"
        return 1
    fi
    
    local services
    services=$(jq -r '.services[] | @base64' "$CIRCUIT_BREAKER_CONFIG_FILE" 2>/dev/null || echo "")
    
    if [[ -z "$services" ]]; then
        warn "No services configured in $CIRCUIT_BREAKER_CONFIG_FILE"
        return 1
    fi
    
    while IFS= read -r service_json; do
        if [[ -z "$service_json" ]]; then
            continue
        fi
        
        local service_name
        service_name=$(echo "$service_json" | jq -r '.name')
        
        if [[ "$service_name" != "null" ]]; then
            get_service_status "$service_name"
            echo ""
        fi
        
    done <<< "$services"
}

# Manual circuit control
open_circuit() {
    local service_name="$1"
    local current_time
    current_time=$(date +%s)
    
    log "Manually opening circuit for service: $service_name"
    set_circuit_state "$service_name" "$STATE_OPEN" "$current_time"
    reset_failure_count "$service_name"
}

close_circuit() {
    local service_name="$1"
    local current_time
    current_time=$(date +%s)
    
    log "Manually closing circuit for service: $service_name"
    set_circuit_state "$service_name" "$STATE_CLOSED" "$current_time"
    reset_failure_count "$service_name"
}

# Generate default configuration
generate_default_config() {
    cat > "$CIRCUIT_BREAKER_CONFIG_FILE" << 'EOF'
{
  "services": [
    {
      "name": "registry",
      "type": "registry",
      "url": "http://registry.registry.svc.cluster.local:5000"
    },
    {
      "name": "prometheus",
      "type": "prometheus",
      "url": "http://prometheus-k8s.monitoring.svc.cluster.local:9090"
    },
    {
      "name": "grafana",
      "type": "grafana",
      "url": "http://grafana.monitoring.svc.cluster.local:3000"
    },
    {
      "name": "llama-box",
      "type": "llama-box",
      "url": "http://llama-box-server.llama-box-system.svc.cluster.local:8080"
    },
    {
      "name": "openwebui",
      "type": "openwebui",
      "url": "http://openwebui.default.svc.cluster.local:8080"
    }
  ]
}
EOF
    log "Generated default configuration: $CIRCUIT_BREAKER_CONFIG_FILE"
}

# Usage function
usage() {
    cat <<'EOF'
Usage: circuit_breaker.sh [COMMAND] [OPTIONS]

Commands:
  monitor     Start continuous monitoring (default)
  status      Get status of a specific service
  list        List all services and their states
  open        Manually open circuit for a service
  close       Manually close circuit for a service
  config      Generate default configuration

Options:
  --config-file PATH    Configuration file path (default: ./circuit_breaker_config.json)
  --state-file PATH     State file path (default: /tmp/circuit_breaker_state.json)
  --log-file PATH       Log file path (default: /tmp/circuit_breaker.log)
  --failure-threshold N Failure threshold (default: 5)
  --recovery-timeout N  Recovery timeout in seconds (default: 300)
  --check-interval N    Check interval in seconds (default: 30)
  --monitoring-interval N Monitoring interval in seconds (default: 10)
  --help               Show this help

Examples:
  ./circuit_breaker.sh monitor
  ./circuit_breaker.sh status registry
  ./circuit_breaker.sh list
  ./circuit_breaker.sh open registry
  ./circuit_breaker.sh close registry
  ./circuit_breaker.sh config
EOF
}

# Main function
main() {
    local command="${1:-monitor}"
    
    # Parse command line arguments
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --config-file)
                CIRCUIT_BREAKER_CONFIG_FILE="$2"
                shift 2
                ;;
            --state-file)
                STATE_FILE="$2"
                shift 2
                ;;
            --log-file)
                LOG_FILE="$2"
                shift 2
                ;;
            --failure-threshold)
                FAILURE_THRESHOLD="$2"
                shift 2
                ;;
            --recovery-timeout)
                RECOVERY_TIMEOUT="$2"
                shift 2
                ;;
            --check-interval)
                CHECK_INTERVAL="$2"
                shift 2
                ;;
            --monitoring-interval)
                MONITORING_INTERVAL="$2"
                shift 2
                ;;
            --help|-h)
                usage
                exit 0
                ;;
            monitor|status|list|open|close|config)
                command="$1"
                shift
                ;;
            *)
                echo "Unknown option: $1" >&2
                usage
                exit 1
                ;;
        esac
    done
    
    # Initialize state file
    init_state_file
    
    case "$command" in
        monitor)
            monitor_services
            ;;
        status)
            if [[ -z "${1:-}" ]]; then
                echo "Usage: $0 status <service_name>" >&2
                exit 1
            fi
            get_service_status "$1"
            ;;
        list)
            list_services
            ;;
        open)
            if [[ -z "${1:-}" ]]; then
                echo "Usage: $0 open <service_name>" >&2
                exit 1
            fi
            open_circuit "$1"
            ;;
        close)
            if [[ -z "${1:-}" ]]; then
                echo "Usage: $0 close <service_name>" >&2
                exit 1
            fi
            close_circuit "$1"
            ;;
        config)
            generate_default_config
            ;;
        *)
            echo "Unknown command: $command" >&2
            usage
            exit 1
            ;;
    esac
}

# Run main function with all arguments
main "$@"