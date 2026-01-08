#!/bin/bash
# Continuous Cluster Resource Monitoring
# Tracks CPU, Memory, Disk, Network to identify bottlenecks early

set -e

# Colors for output
RED='\033[0;31m'
YELLOW='\033[1;33m'
GREEN='\033[0;32m'
NC='\033[0m' # No Color

NAMESPACE="${1:-exo-system}"
INTERVAL="${2:-5}"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║      FLUXIBRI CLUSTER RESOURCE MONITOR (LIVE)                ║"
echo "║      Namespace: $NAMESPACE | Refresh: ${INTERVAL}s                       ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo

# Thresholds for alerts
CPU_WARN=70
CPU_CRIT=85
MEM_WARN=75
MEM_CRIT=90
DISK_WARN=80
DISK_CRIT=90

while true; do
    clear
    TIMESTAMP=$(date '+%Y-%m-%d %H:%M:%S')
    
    echo "╔════════════════════════════════════════════════════════════════╗"
    echo "║               CLUSTER MONITORING DASHBOARD                    ║"
    echo "║               $TIMESTAMP                             ║"
    echo "╚════════════════════════════════════════════════════════════════╝"
    echo
    
    # === NODE RESOURCES ===
    echo "═══ NODE RESOURCES (CPU/Memory/Age) ═══"
    NODE_DATA=$(kubectl top nodes --sort-by=cpu 2>/dev/null)
    if [ $? -eq 0 ]; then
        echo "$NODE_DATA" | head -1
        echo "$NODE_DATA" | tail -n +2 | while read -r line; do
            NODE=$(echo "$line" | awk '{print $1}')
            CPU=$(echo "$line" | awk '{print $2}' | sed 's/%//')
            MEM=$(echo "$line" | awk '{print $4}' | sed 's/%//')
            
            # Color code based on thresholds
            CPU_COLOR=$GREEN
            if [ "$CPU" -ge "$CPU_CRIT" ]; then
                CPU_COLOR=$RED
            elif [ "$CPU" -ge "$CPU_WARN" ]; then
                CPU_COLOR=$YELLOW
            fi
            
            MEM_COLOR=$GREEN
            if [ "$MEM" -ge "$MEM_CRIT" ]; then
                MEM_COLOR=$RED
            elif [ "$MEM" -ge "$MEM_WARN" ]; then
                MEM_COLOR=$YELLOW
            fi
            
            echo -e "${CPU_COLOR}$line${NC}"
        done
    else
        echo "⚠️  metrics-server not responding"
    fi
    echo
    
    # === POD RESOURCES ===
    echo "═══ TOP 10 PODS BY MEMORY ═══"
    kubectl top pods -A --sort-by=memory 2>/dev/null | head -11 || echo "⚠️  Pod metrics unavailable"
    echo
    
    # === STORAGE MONITORING ===
    echo "═══ STORAGE USAGE (Models Volume) ═══"
    DISK_INFO=$(kubectl exec -n $NAMESPACE deploy/ollama-cpu -- df -h /models 2>/dev/null | tail -1)
    if [ -n "$DISK_INFO" ]; then
        DISK_USAGE=$(echo "$DISK_INFO" | awk '{print $5}' | sed 's/%//')
        DISK_AVAIL=$(echo "$DISK_INFO" | awk '{print $4}')
        
        DISK_COLOR=$GREEN
        if [ "$DISK_USAGE" -ge "$DISK_CRIT" ]; then
            DISK_COLOR=$RED
        elif [ "$DISK_USAGE" -ge "$DISK_WARN" ]; then
            DISK_COLOR=$YELLOW
        fi
        
        echo -e "${DISK_COLOR}$DISK_INFO${NC}"
        echo "  Available: $DISK_AVAIL | Usage: $DISK_USAGE%"
    else
        echo "⚠️  Storage metrics unavailable"
    fi
    echo
    
    # === NETWORK CONNECTIVITY ===
    echo "═══ NETWORK CONNECTIVITY ═══"
    PING_RESULT=$(kubectl exec -n $NAMESPACE deploy/ollama-cpu -- timeout 3 ping -c 2 8.8.8.8 2>/dev/null | tail -2 || echo "⚠️  Network check failed")
    if echo "$PING_RESULT" | grep -q "0% packet loss"; then
        echo -e "${GREEN}✅ Network: OK${NC}"
        echo "$PING_RESULT" | grep "rtt" | awk '{print "  Latency: " $4}'
    else
        echo -e "${RED}❌ Network: DEGRADED${NC}"
        echo "$PING_RESULT"
    fi
    echo
    
    # === OLLAMA PROCESS ===
    echo "═══ OLLAMA SERVICE STATUS ═══"
    PROC_INFO=$(kubectl exec -n $NAMESPACE deploy/ollama-cpu -- ps aux 2>/dev/null | grep '/bin/ollama serve' | grep -v grep)
    if [ -n "$PROC_INFO" ]; then
        CPU_PROC=$(echo "$PROC_INFO" | awk '{print $3}')
        MEM_PROC=$(echo "$PROC_INFO" | awk '{print $4}')
        VSZ=$(echo "$PROC_INFO" | awk '{print $5}')
        RSS=$(echo "$PROC_INFO" | awk '{print $6}')
        
        echo -e "${GREEN}✅ Status: Running${NC}"
        echo "  CPU: $CPU_PROC% | Memory: $MEM_PROC% | RSS: ${RSS}KB"
    else
        echo -e "${RED}❌ Status: NOT RUNNING${NC}"
    fi
    echo
    
    # === ACTIVE DOWNLOADS ===
    echo "═══ ACTIVE MODEL DOWNLOADS ═══"
    DOWNLOAD_LOGS=$(kubectl logs -n $NAMESPACE -l app=ollama --tail=5 2>/dev/null | grep -E "pulling|downloading" || echo "No active downloads")
    if echo "$DOWNLOAD_LOGS" | grep -q "pulling"; then
        echo -e "${YELLOW}⏳ Download in progress:${NC}"
        echo "$DOWNLOAD_LOGS" | tail -3
    else
        echo "No active downloads"
    fi
    echo
    
    # === ALERTS ===
    echo "═══ ALERTS & WARNINGS ═══"
    ALERT_COUNT=0
    
    # Check node CPU
    HIGH_CPU=$(kubectl top nodes 2>/dev/null | tail -n +2 | awk -v warn=$CPU_WARN '{if (int($2) >= warn) print $1 " CPU: " $2}')
    if [ -n "$HIGH_CPU" ]; then
        echo -e "${YELLOW}⚠️  High CPU: $HIGH_CPU${NC}"
        ((ALERT_COUNT++))
    fi
    
    # Check node memory
    HIGH_MEM=$(kubectl top nodes 2>/dev/null | tail -n +2 | awk -v warn=$MEM_WARN '{if (int($4) >= warn) print $1 " Memory: " $4}')
    if [ -n "$HIGH_MEM" ]; then
        echo -e "${YELLOW}⚠️  High Memory: $HIGH_MEM${NC}"
        ((ALERT_COUNT++))
    fi
    
    # Check disk
    if [ -n "$DISK_USAGE" ] && [ "$DISK_USAGE" -ge "$DISK_WARN" ]; then
        echo -e "${YELLOW}⚠️  Disk usage high: ${DISK_USAGE}%${NC}"
        ((ALERT_COUNT++))
    fi
    
    if [ $ALERT_COUNT -eq 0 ]; then
        echo -e "${GREEN}✅ All systems normal${NC}"
    fi
    echo
    
    # === FOOTER ===
    echo "════════════════════════════════════════════════════════════════"
    echo "Press Ctrl+C to stop monitoring | Refresh: ${INTERVAL}s"
    echo "════════════════════════════════════════════════════════════════"
    
    sleep $INTERVAL
done
