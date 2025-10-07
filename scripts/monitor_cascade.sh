#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

# Monitor Worker Cascade in real-time
# Shows all cascade events with structured data

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR/.."

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

echo -e "${CYAN}🔀 Worker Cascade Monitor${NC}"
echo -e "${CYAN}═══════════════════════════════════════${NC}"
echo ""

# Check if jq is available for pretty JSON
if command -v jq &> /dev/null; then
    HAS_JQ=1
else
    HAS_JQ=0
    echo -e "${YELLOW}⚠️  jq not found - install for prettier output: sudo apt install jq${NC}"
    echo ""
fi

# Monitor function
monitor_logs() {
    docker logs -f orchestrator 2>&1 | while IFS= read -r line; do
        # Check for cascade events
        if echo "$line" | grep -qiE "CASCADE|worker tier|confidence"; then
            
            # Color-code by event type
            if echo "$line" | grep -qi "CASCADE INITIATED"; then
                echo -e "${GREEN}🔀 $line${NC}"
            elif echo "$line" | grep -qi "Enqueuing to worker"; then
                echo -e "${BLUE}📤 $line${NC}"
            elif echo "$line" | grep -qi "worker tier completed"; then
                echo -e "${GREEN}✅ $line${NC}"
            elif echo "$line" | grep -qi "worker tier failed"; then
                echo -e "${RED}❌ $line${NC}"
            elif echo "$line" | grep -qi "Low confidence"; then
                echo -e "${YELLOW}⚠️  $line${NC}"
            elif echo "$line" | grep -qi "Confidence estimation"; then
                echo -e "${CYAN}🧮 $line${NC}"
            elif echo "$line" | grep -qi "CASCADE_COMPLETE"; then
                echo -e "${GREEN}🏁 $line${NC}"
                echo "" # Blank line after cascade completion
            else
                echo "$line"
            fi
        fi
    done
}

# Parse Redis events (if available)
monitor_redis() {
    echo -e "${CYAN}📡 Monitoring Redis status:* events...${NC}"
    docker exec -it redis redis-cli PSUBSCRIBE 'status:*' | while IFS= read -r line; do
        if echo "$line" | grep -qi "CASCADE"; then
            if [ $HAS_JQ -eq 1 ]; then
                # Try to extract and pretty-print JSON
                json=$(echo "$line" | grep -oP '\{.*\}' || echo "")
                if [ -n "$json" ]; then
                    echo -e "${YELLOW}📡 Redis Event:${NC}"
                    echo "$json" | jq -C '.'
                    echo ""
                else
                    echo "$line"
                fi
            else
                echo -e "${YELLOW}📡 $line${NC}"
            fi
        fi
    done
}

# Help
show_help() {
    cat << EOF
Usage: $0 [OPTIONS]

Monitor Worker Cascade events in real-time

OPTIONS:
    -r, --redis     Monitor Redis Pub/Sub events (requires interactive terminal)
    -l, --logs      Monitor orchestrator logs (default)
    -h, --help      Show this help

EXAMPLES:
    # Monitor orchestrator logs (default)
    $0

    # Monitor Redis events
    $0 --redis

    # Filter specific job
    docker logs -f orchestrator | grep "job_id.*abc123"

    # Extract cascade metrics
    docker logs orchestrator | grep CASCADE_COMPLETE | jq '{tier: .final_tier, attempts, latency: .total_latency_ms}'

EOF
}

# Parse args
MODE="logs"
while [[ $# -gt 0 ]]; do
    case $1 in
        -r|--redis)
            MODE="redis"
            shift
            ;;
        -l|--logs)
            MODE="logs"
            shift
            ;;
        -h|--help)
            show_help
            exit 0
            ;;
        *)
            echo "Unknown option: $1"
            show_help
            exit 1
            ;;
    esac
done

# Check if orchestrator is running
if ! docker ps --format '{{.Names}}' | grep -q '^orchestrator$'; then
    echo -e "${RED}❌ Orchestrator container not running${NC}"
    echo -e "${YELLOW}Start the stack first: ./fluxibri up${NC}"
    exit 1
fi

# Start monitoring
case $MODE in
    logs)
        echo -e "${GREEN}📋 Monitoring orchestrator logs...${NC}"
        echo -e "${CYAN}Press Ctrl+C to stop${NC}"
        echo ""
        monitor_logs
        ;;
    redis)
        if ! docker ps --format '{{.Names}}' | grep -q '^redis$'; then
            echo -e "${RED}❌ Redis container not running${NC}"
            exit 1
        fi
        monitor_redis
        ;;
esac
