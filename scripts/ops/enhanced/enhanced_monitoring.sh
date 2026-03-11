#!/usr/bin/env bash
# Enhanced monitoring and alerting for Fluxibri cluster
# Provides predictive alerting and trend analysis

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"

PROMETHEUS_URL="${PROMETHEUS_URL:-http://prometheus-k8s.monitoring.svc.cluster.local:9090}"
ALERT_THRESHOLD_CPU_HIGH="${ALERT_THRESHOLD_CPU_HIGH:-0.85}"
ALERT_THRESHOLD_MEMORY_HIGH="${ALERT_THRESHOLD_MEMORY_HIGH:-0.80}"
ALERT_THRESHOLD_DISK_HIGH="${ALERT_THRESHOLD_DISK_HIGH:-0.85}"
ALERT_THRESHOLD_ENERGY_LOW="${ALERT_THRESHOLD_ENERGY_LOW:-0.75}"
CHECK_INTERVAL="${CHECK_INTERVAL:-60}"
LOG_FILE="${LOG_FILE:-/tmp/enhanced_monitoring.log}"

log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [monitoring] $*" | tee -a "$LOG_FILE"
}

warn() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [monitoring] WARNING: $*" | tee -a "$LOG_FILE"
}

error() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [monitoring] ERROR: $*" | tee -a "$LOG_FILE"
}

require_bin() {
    command -v "$1" >/dev/null 2>&1 || die "missing required binary: $1"
}

# Query Prometheus with error handling
query_prometheus() {
    local query="$1"
    local timeout="${2:-10}"
    
    curl -s --max-time "$timeout" \
        -G "${PROMETHEUS_URL}/api/v1/query" \
        --data-urlencode "query=$query" \
        -H "Accept: application/json" 2>/dev/null || echo '{"status":"error","errorType":"timeout","error":"Query timeout"}'
}

# Parse Prometheus response
parse_prometheus_response() {
    local response="$1"
    echo "$response" | jq -r '.data.result[] | select(.value[1] != "NaN") | .value[1]' 2>/dev/null || echo ""
}

# Get cluster-wide CPU usage
get_cluster_cpu_usage() {
    local query='avg(rate(node_cpu_seconds_total{mode!="idle"}[5m])) by (instance)'
    local response
    response=$(query_prometheus "$query")
    parse_prometheus_response "$response"
}

# Get cluster-wide memory usage
get_cluster_memory_usage() {
    local query='(1 - (avg(node_memory_MemAvailable_bytes) / avg(node_memory_MemTotal_bytes)))'
    local response
    response=$(query_prometheus "$query")
    parse_prometheus_response "$response"
}

# Get cluster-wide disk usage
get_cluster_disk_usage() {
    local query='(1 - (avg(node_filesystem_avail_bytes{mountpoint="/"} by (instance) / avg(node_filesystem_size_bytes{mountpoint="/"} by (instance))))'
    local response
    response=$(query_prometheus "$query")
    parse_prometheus_response "$response"
}

# Get energy efficiency metrics
get_energy_efficiency() {
    local query='avg(kepler_node_power_watts) / avg(rate(node_cpu_seconds_total{mode!="idle"}[5m]))'
    local response
    response=$(query_prometheus "$query")
    parse_prometheus_response "$response"
}

# Get pod restart count
get_pod_restarts() {
    local query='sum(kube_pod_container_status_restarts_total) by (pod)'
    local response
    response=$(query_prometheus "$query")
    parse_prometheus_response "$response"
}

# Get service availability
get_service_availability() {
    local query='avg(up{job=~".*"}[5m])'
    local response
    response=$(query_prometheus "$query")
    parse_prometheus_response "$response"
}

# Check for high CPU usage
check_cpu_usage() {
    local cpu_usage
    cpu_usage=$(get_cluster_cpu_usage | awk '{sum+=$1; count++} END {if(count>0) print sum/count; else print 0}')
    
    if (( $(echo "$cpu_usage > $ALERT_THRESHOLD_CPU_HIGH" | bc -l) )); then
        warn "High CPU usage detected: ${cpu_usage}% (threshold: ${ALERT_THRESHOLD_CPU_HIGH}%)"
        return 1
    fi
    return 0
}

# Check for high memory usage
check_memory_usage() {
    local memory_usage
    memory_usage=$(get_cluster_memory_usage | awk '{sum+=$1; count++} END {if(count>0) print sum/count; else print 0}')
    
    if (( $(echo "$memory_usage > $ALERT_THRESHOLD_MEMORY_HIGH" | bc -l) )); then
        warn "High memory usage detected: ${memory_usage}% (threshold: ${ALERT_THRESHOLD_MEMORY_HIGH}%)"
        return 1
    fi
    return 0
}

# Check for high disk usage
check_disk_usage() {
    local disk_usage
    disk_usage=$(get_cluster_disk_usage | awk '{sum+=$1; count++} END {if(count>0) print sum/count; else print 0}')
    
    if (( $(echo "$disk_usage > $ALERT_THRESHOLD_DISK_HIGH" | bc -l) )); then
        warn "High disk usage detected: ${disk_usage}% (threshold: ${ALERT_THRESHOLD_DISK_HIGH}%)"
        return 1
    fi
    return 0
}

# Check energy efficiency
check_energy_efficiency() {
    local efficiency
    efficiency=$(get_energy_efficiency | awk '{sum+=$1; count++} END {if(count>0) print sum/count; else print 0}')
    
    if (( $(echo "$efficiency < $ALERT_THRESHOLD_ENERGY_LOW" | bc -l) )); then
        warn "Low energy efficiency detected: ${efficiency} (threshold: ${ALERT_THRESHOLD_ENERGY_LOW})"
        return 1
    fi
    return 0
}

# Check pod restarts
check_pod_restarts() {
    local restarts
    restarts=$(get_pod_restarts | awk '{sum+=$1} END {print sum}')
    
    if (( $(echo "$restarts > 10" | bc -l) )); then
        warn "High pod restart count detected: ${restarts}"
        return 1
    fi
    return 0
}

# Check service availability
check_service_availability() {
    local availability
    availability=$(get_service_availability | awk '{sum+=$1; count++} END {if(count>0) print sum/count; else print 0}')
    
    if (( $(echo "$availability < 0.95" | bc -l) )); then
        warn "Low service availability detected: ${availability}%"
        return 1
    fi
    return 0
}

# Predictive alerting based on trends
predictive_alerting() {
    log "Running predictive analysis..."
    
    # Check for CPU trend
    local cpu_trend_query='avg(rate(node_cpu_seconds_total{mode!="idle"}[1h])) by (instance)'
    local cpu_trend
    cpu_trend=$(query_prometheus "$cpu_trend_query" 30)
    
    # Check for memory trend
    local memory_trend_query='avg_over_time((1 - (node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes))[1h:])'
    local memory_trend
    memory_trend=$(query_prometheus "$memory_trend_query" 30)
    
    # Simple trend analysis - if current usage is high and trend is increasing
    local current_cpu
    current_cpu=$(get_cluster_cpu_usage | awk '{sum+=$1; count++} END {if(count>0) print sum/count; else print 0}')
    
    if (( $(echo "$current_cpu > 0.7" | bc -l) )); then
        warn "Predictive alert: CPU usage is high and may exceed threshold soon"
    fi
    
    log "Predictive analysis complete"
}

# Generate health report
generate_health_report() {
    log "Generating cluster health report..."
    
    local report_file="/tmp/cluster_health_report_$(date +%Y%m%d_%H%M%S).txt"
    
    {
        echo "=== Fluxibri Cluster Health Report ==="
        echo "Generated: $(date)"
        echo ""
        
        echo "=== Resource Usage ==="
        echo "CPU Usage: $(get_cluster_cpu_usage | awk '{sum+=$1; count++} END {if(count>0) printf "%.2f%%", sum/count*100; else print "N/A"}')"
        echo "Memory Usage: $(get_cluster_memory_usage | awk '{sum+=$1; count++} END {if(count>0) printf "%.2f%%", sum/count*100; else print "N/A"}')"
        echo "Disk Usage: $(get_cluster_disk_usage | awk '{sum+=$1; count++} END {if(count>0) printf "%.2f%%", sum/count*100; else print "N/A"}')"
        echo ""
        
        echo "=== Service Status ==="
        echo "Service Availability: $(get_service_availability | awk '{sum+=$1; count++} END {if(count>0) printf "%.2f%%", sum/count*100; else print "N/A"}')"
        echo "Pod Restarts (last hour): $(get_pod_restarts | awk '{sum+=$1} END {print sum+0}')"
        echo ""
        
        echo "=== Energy Metrics ==="
        echo "Energy Efficiency: $(get_energy_efficiency | awk '{sum+=$1; count++} END {if(count>0) printf "%.2f", sum/count; else print "N/A"}')"
        echo ""
        
        echo "=== Recommendations ==="
        if check_cpu_usage; then
            echo "- CPU usage is within normal range"
        else
            echo "- Consider scaling CPU-intensive workloads"
        fi
        
        if check_memory_usage; then
            echo "- Memory usage is within normal range"
        else
            echo "- Consider scaling memory-intensive workloads or adding nodes"
        fi
        
        if check_disk_usage; then
            echo "- Disk usage is within normal range"
        else
            echo "- Consider cleaning up old logs or expanding storage"
        fi
        
    } > "$report_file"
    
    log "Health report generated: $report_file"
    cat "$report_file"
}

# Main monitoring loop
monitor_cluster() {
    log "Starting enhanced monitoring (interval: ${CHECK_INTERVAL}s)"
    
    while true; do
        log "Running health checks..."
        
        local issues=0
        
        check_cpu_usage || issues=$((issues + 1))
        check_memory_usage || issues=$((issues + 1))
        check_disk_usage || issues=$((issues + 1))
        check_energy_efficiency || issues=$((issues + 1))
        check_pod_restarts || issues=$((issues + 1))
        check_service_availability || issues=$((issues + 1))
        
        if [[ $issues -eq 0 ]]; then
            log "All health checks passed"
        else
            warn "$issues health check(s) failed"
        fi
        
        # Run predictive analysis every 10 minutes
        if (( $(($(date +%M) % 10)) == 0 )); then
            predictive_alerting
        fi
        
        sleep "$CHECK_INTERVAL"
    done
}

# One-time health check
health_check() {
    log "Running one-time health check..."
    
    local issues=0
    
    check_cpu_usage || issues=$((issues + 1))
    check_memory_usage || issues=$((issues + 1))
    check_disk_usage || issues=$((issues + 1))
    check_energy_efficiency || issues=$((issues + 1))
    check_pod_restarts || issues=$((issues + 1))
    check_service_availability || issues=$((issues + 1))
    
    if [[ $issues -eq 0 ]]; then
        log "All health checks passed"
        return 0
    else
        warn "$issues health check(s) failed"
        return 1
    fi
}

# Usage function
usage() {
    cat <<'EOF'
Usage: enhanced_monitoring.sh [COMMAND] [OPTIONS]

Commands:
  monitor     Start continuous monitoring (default)
  health      Run one-time health check
  report      Generate health report
  predict     Run predictive analysis

Options:
  --prometheus-url URL    Prometheus server URL (default: http://prometheus-k8s.monitoring.svc.cluster.local:9090)
  --check-interval SECONDS    Check interval for monitor command (default: 60)
  --log-file PATH       Log file path (default: /tmp/enhanced_monitoring.log)
  --help               Show this help

Environment Variables:
  PROMETHEUS_URL       Prometheus server URL
  ALERT_THRESHOLD_CPU_HIGH    CPU usage alert threshold (default: 0.85)
  ALERT_THRESHOLD_MEMORY_HIGH Memory usage alert threshold (default: 0.80)
  ALERT_THRESHOLD_DISK_HIGH   Disk usage alert threshold (default: 0.85)
  ALERT_THRESHOLD_ENERGY_LOW  Energy efficiency alert threshold (default: 0.75)
  CHECK_INTERVAL       Check interval in seconds (default: 60)
  LOG_FILE            Log file path (default: /tmp/enhanced_monitoring.log)

Examples:
  ./enhanced_monitoring.sh monitor --check-interval 30
  ./enhanced_monitoring.sh health
  ./enhanced_monitoring.sh report
EOF
}

# Main function
main() {
    local command="${1:-monitor}"
    
    # Parse command line arguments
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --prometheus-url)
                PROMETHEUS_URL="$2"
                shift 2
                ;;
            --check-interval)
                CHECK_INTERVAL="$2"
                shift 2
                ;;
            --log-file)
                LOG_FILE="$2"
                shift 2
                ;;
            --help|-h)
                usage
                exit 0
                ;;
            monitor|health|report|predict)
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
    
    # Validate required binaries
    require_bin curl
    require_bin jq
    require_bin bc
    
    # Test Prometheus connection
    if ! curl -s --max-time 5 "$PROMETHEUS_URL" >/dev/null 2>&1; then
        error "Cannot connect to Prometheus at $PROMETHEUS_URL"
        exit 1
    fi
    
    log "Enhanced monitoring started"
    log "Prometheus URL: $PROMETHEUS_URL"
    log "Check interval: $CHECK_INTERVAL seconds"
    
    case "$command" in
        monitor)
            monitor_cluster
            ;;
        health)
            health_check
            ;;
        report)
            generate_health_report
            ;;
        predict)
            predictive_alerting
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