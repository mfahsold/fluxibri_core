#!/bin/bash
# Query Monitoring Script
# Usage: ./test_query_monitoring.sh

echo "=== Starting Query Test & Monitoring ==="
echo "Stack Status:"
docker ps --format "table {{.Names}}\t{{.Status}}" | grep -E "(orchestrator|worker|redis|llama)" | head -10
echo ""
echo "=== Orchestrator Logs (following) ==="
echo "Press Ctrl+C to stop monitoring"
echo ""

# Follow orchestrator logs in background
docker logs orchestrator --follow 2>&1 | grep -E "(Ask|CASCADE|tier|job|announce|error|WARN|Generate)" -i &
LOGS_PID=$!

# Wait a bit
sleep 2

# Run query in background
echo ""
echo "=== Executing Query: 'What is Redis?' ==="
timeout 60 ./fluxibri ask "What is Redis?" 2>&1 | tee /tmp/test_query_$(date +%H%M%S).log &
QUERY_PID=$!

# Wait for query or timeout
wait $QUERY_PID
QUERY_EXIT=$?

echo ""
echo "=== Query finished with exit code: $QUERY_EXIT ==="

# Stop log following
kill $LOGS_PID 2>/dev/null

# Show summary
echo ""
echo "=== Summary ==="
echo "Query log: /tmp/test_query_*.log"
echo "Orchestrator logs since test start:"
docker logs orchestrator --since 2m 2>&1 | grep -E "(Ask|CASCADE|tier|job|announce)" -i | head -20
