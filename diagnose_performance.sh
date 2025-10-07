#!/bin/bash
# Fluxibri Performance & Quality Diagnostic Script
# Analyzes why Fluxibri might produce poor responses

set -e

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     Fluxibri Performance & Response Quality Diagnostic         ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# 1. Check if stack is running
echo "=== 1. Stack Status ==="
if ! docker ps | grep -q orchestrator; then
    echo "❌ ERROR: Orchestrator not running!"
    echo "Run: ./fluxibri up --quick"
    exit 1
fi
echo "✅ Stack is running"
docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}" | grep -E "(orchestrator|worker|llama_server|redis)" | head -10
echo ""

# 2. Check model availability
echo "=== 2. Model Configuration ==="
echo "Checking .env for model paths..."
if [ -f .env ]; then
    echo "SMALL_MODEL_PATH: $(grep SMALL_MODEL_PATH .env || echo 'NOT SET')"
    echo "BIG_MODEL_PATH: $(grep BIG_MODEL_PATH .env || echo 'NOT SET')"
    echo "MICRO_MODEL_PATH: $(grep MICRO_MODEL_PATH .env || echo 'NOT SET')"
    
    # Check if models exist
    SMALL_MODEL=$(grep SMALL_MODEL_PATH .env | cut -d'=' -f2 | tr -d '"' || echo "")
    if [ -n "$SMALL_MODEL" ] && [ -f "$SMALL_MODEL" ]; then
        echo "✅ Small model exists: $(ls -lh "$SMALL_MODEL" | awk '{print $5}')"
    else
        echo "❌ Small model NOT FOUND: $SMALL_MODEL"
    fi
    
    BIG_MODEL=$(grep BIG_MODEL_PATH .env | cut -d'=' -f2 | tr -d '"' || echo "")
    if [ -n "$BIG_MODEL" ] && [ -f "$BIG_MODEL" ]; then
        echo "✅ Big model exists: $(ls -lh "$BIG_MODEL" | awk '{print $5}')"
    else
        echo "❌ Big model NOT FOUND: $BIG_MODEL"
    fi
else
    echo "❌ .env file not found!"
fi
echo ""

# 3. Check llama_server health
echo "=== 3. llama_server Health ==="
if docker ps | grep -q llama_server; then
    echo "Container Status:"
    docker stats llama_server --no-stream --format "table {{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}"
    
    echo ""
    echo "Recent llama_server logs (last 20 lines):"
    docker logs llama_server --tail 20 2>&1 | grep -v "health check" || echo "No recent activity"
    
    echo ""
    echo "Checking for errors:"
    docker logs llama_server --tail 100 2>&1 | grep -iE "(error|fail|timeout|cancel)" | tail -10 || echo "✅ No errors found"
else
    echo "❌ llama_server not running!"
fi
echo ""

# 4. Check worker health
echo "=== 4. Worker Health ==="
for worker in worker_micro worker_small worker_big; do
    if docker ps | grep -q $worker; then
        echo "$worker:"
        docker logs $worker --tail 5 2>&1 | grep -v "health check" || echo "  No recent activity"
        echo ""
    fi
done

# 5. Check Redis connection
echo "=== 5. Redis Health ==="
if docker exec redis redis-cli ping 2>/dev/null | grep -q PONG; then
    echo "✅ Redis responding to PING"
    
    # Check for retrieval index
    echo "Checking retrieval index..."
    KEYS_COUNT=$(docker exec redis redis-cli DBSIZE 2>/dev/null | grep -oP '\d+')
    echo "Redis keys count: $KEYS_COUNT"
    
    if [ "$KEYS_COUNT" -lt 10 ]; then
        echo "⚠️  WARNING: Very few keys in Redis - retrieval index might be empty!"
        echo "Run context ingest: docker logs context_builder --tail 50"
    fi
else
    echo "❌ Redis not responding!"
fi
echo ""

# 6. Check retriever health
echo "=== 6. Retriever Health ==="
if docker ps | grep -q retriever; then
    echo "Recent retriever logs:"
    docker logs retriever --tail 10 2>&1 | grep -v "health check" || echo "No recent activity"
    
    echo ""
    echo "Checking for errors:"
    docker logs retriever --tail 50 2>&1 | grep -iE "(error|fail|panic)" | tail -5 || echo "✅ No errors found"
else
    echo "❌ Retriever not running!"
fi
echo ""

# 7. Check orchestrator for recent errors
echo "=== 7. Orchestrator Recent Activity ==="
echo "Last 20 log lines:"
docker logs orchestrator --tail 20 2>&1 | grep -v "health check"
echo ""
echo "Recent errors/warnings:"
docker logs orchestrator --tail 100 2>&1 | grep -iE "(error|warn|fail|timeout)" | tail -10 || echo "✅ No recent errors"
echo ""

# 8. Test simple query
echo "=== 8. Quick Response Test ==="
echo "Testing orchestrator ping..."
timeout 5 ./fluxibri ask --raw "Hello" 2>&1 | head -20 || echo "❌ Ping failed or timed out"
echo ""

# 9. Check for common issues
echo "=== 9. Common Issues Check ==="
echo "Checking for:"

# Check CPU usage
echo "- High CPU usage (llama_server):"
CPU=$(docker stats llama_server --no-stream --format "{{.CPUPerc}}" | grep -oP '\d+\.?\d*' || echo "0")
if (( $(echo "$CPU > 80" | bc -l) )); then
    echo "  ⚠️  HIGH CPU: ${CPU}% - might indicate stuck inference"
else
    echo "  ✅ CPU normal: ${CPU}%"
fi

# Check memory
echo "- Memory pressure:"
docker stats --no-stream --format "table {{.Name}}\t{{.MemPerc}}" | grep -E "(orchestrator|worker|llama)" | while read line; do
    MEM=$(echo "$line" | grep -oP '\d+\.?\d*' || echo "0")
    if (( $(echo "$MEM > 90" | bc -l) )); then
        echo "  ⚠️  $line"
    fi
done || echo "  ✅ Memory usage normal"

# Check for old processes
echo "- Orphaned processes:"
ps aux | grep -E "(llama_server|orchestrator|worker)" | grep -v docker | grep -v grep || echo "  ✅ No orphaned processes"

echo ""
echo "=== 10. Recommendations ==="
echo ""

# Analyze findings and give recommendations
if ! docker exec redis redis-cli DBSIZE 2>/dev/null | grep -qP '[1-9]\d+'; then
    echo "📌 ISSUE: Redis retrieval index appears empty"
    echo "   FIX: Check context_builder logs and re-run ingest"
    echo "   CMD: docker logs context_builder --tail 50"
    echo ""
fi

if [ "$CPU" != "0" ] && (( $(echo "$CPU > 80" | bc -l) )); then
    echo "📌 ISSUE: llama_server high CPU usage"
    echo "   FIX: Restart llama_server or check for stuck inference"
    echo "   CMD: docker restart llama_server"
    echo ""
fi

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                    Diagnostic Complete                         ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Next steps:"
echo "1. Review findings above"
echo "2. Run a test query: ./fluxibri ask 'What is Redis?'"
echo "3. Check logs: docker logs orchestrator --tail 50"
echo "4. If issues persist, run: ./fluxibri down && ./fluxibri up --quick"
