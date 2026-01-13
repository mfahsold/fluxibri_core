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
                # Extract initial tier and threshold
                tier=$(echo "$line" | grep -oP 'initial_tier":\K[^,}]+' | tr -d '"' || echo "")
                threshold=$(echo "$line" | grep -oP 'confidence_threshold":\K[^,}]+' | tr -d '"' || echo "")
                if [ -n "$tier" ]; then
                    echo -e "  ${CYAN}→ Starting at tier: $tier | Threshold: $threshold${NC}"
                fi
            elif echo "$line" | grep -qi "Enqueuing to worker"; then
                echo -e "${BLUE}📤 $line${NC}"
                tier=$(echo "$line" | grep -oP 'tier":\K[^,}]+' | tr -d '"' || echo "")
                attempt=$(echo "$line" | grep -oP 'attempt":\K[^,}]+' | tr -d '"' || echo "")
                if [ -n "$tier" ]; then
                    echo -e "  ${BLUE}→ Tier: $tier | Attempt: $attempt${NC}"
                fi
            elif echo "$line" | grep -qi "worker tier completed"; then
                echo -e "${GREEN}✅ $line${NC}"
                # Extract tier completion metrics
                tier=$(echo "$line" | grep -oP 'tier":\K[^,}]+' | tr -d '"' || echo "")
                confidence=$(echo "$line" | grep -oP 'confidence":\K[^,}]+' | tr -d '"' || echo "")
                latency=$(echo "$line" | grep -oP 'tier_latency_ms":\K[^,}]+' | tr -d '"' || echo "")
                # Extract token metrics
                prompt_tokens=$(echo "$line" | grep -oP 'prompt_tokens":\K[^,}]+' | tr -d '"' || echo "0")
                completion_tokens=$(echo "$line" | grep -oP 'completion_tokens":\K[^,}]+' | tr -d '"' || echo "0")
                tokens_per_sec=$(echo "$line" | grep -oP 'tokens_per_second":\K[^,}]+' | tr -d '"' || echo "0")
                gen_ms=$(echo "$line" | grep -oP 'generation_ms":\K[^,}]+' | tr -d '"' || echo "0")
                if [ -n "$tier" ]; then
                    echo -e "  ${GREEN}→ Tier: $tier | Confidence: $confidence | Latency: ${latency}ms${NC}"
                fi
                # Show token metrics if available
                if [ "$prompt_tokens" != "0" ] || [ "$completion_tokens" != "0" ]; then
                    total=$((prompt_tokens + completion_tokens))
                    echo -e "  ${YELLOW}⚡ Tokens: ${prompt_tokens}p + ${completion_tokens}c = ${total} | ${tokens_per_sec} tok/s | ${gen_ms}ms gen${NC}"
                fi
            elif echo "$line" | grep -qi "worker tier failed"; then
                echo -e "${RED}❌ $line${NC}"
            elif echo "$line" | grep -qi "Low confidence"; then
                echo -e "${YELLOW}⚠️  $line${NC}"
                current=$(echo "$line" | grep -oP 'current_tier":\K[^,}]+' | tr -d '"' || echo "")
                next=$(echo "$line" | grep -oP 'next_tier":\K[^,}]+' | tr -d '"' || echo "")
                gap=$(echo "$line" | grep -oP 'confidence_gap":\K[^,}]+' | tr -d '"' || echo "")
                if [ -n "$current" ]; then
                    echo -e "  ${YELLOW}→ Escalating: $current → $next | Gap: $gap${NC}"
                fi
            elif echo "$line" | grep -qi "Confidence estimation"; then
                echo -e "${CYAN}🧮 $line${NC}"
            elif echo "$line" | grep -qi "CASCADE.*COMPLETE"; then
                echo -e "${GREEN}🏁 $line${NC}"
                # Extract final metrics
                tier=$(echo "$line" | grep -oP 'final_tier":\K[^,}]+' | tr -d '"' || echo "")
                attempts=$(echo "$line" | grep -oP 'attempts":\K[^,}]+' | tr -d '"' || echo "")
                latency=$(echo "$line" | grep -oP 'total_latency_ms":\K[^,}]+' | tr -d '"' || echo "")
                confidence=$(echo "$line" | grep -oP 'final_confidence":\K[^,}]+' | tr -d '"' || echo "")
                # Extract token metrics
                prompt_tokens=$(echo "$line" | grep -oP 'prompt_tokens":\K[^,}]+' | tr -d '"' || echo "0")
                completion_tokens=$(echo "$line" | grep -oP 'completion_tokens":\K[^,}]+' | tr -d '"' || echo "0")
                total_tokens=$(echo "$line" | grep -oP 'total_tokens":\K[^,}]+' | tr -d '"' || echo "0")
                tokens_per_sec=$(echo "$line" | grep -oP 'tokens_per_second":\K[^,}]+' | tr -d '"' || echo "0")
                gen_ms=$(echo "$line" | grep -oP 'generation_ms":\K[^,}]+' | tr -d '"' || echo "0")
                if [ -n "$tier" ]; then
                    echo -e "  ${GREEN}✓ Final: $tier | Attempts: $attempts | Total Latency: ${latency}ms | Confidence: $confidence${NC}"
                fi
                # Show total token metrics
                if [ "$total_tokens" != "0" ]; then
                    echo -e "  ${YELLOW}⚡ Total Tokens: $total_tokens (${prompt_tokens}p + ${completion_tokens}c) | ${tokens_per_sec} tok/s | ${gen_ms}ms${NC}"
                fi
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
