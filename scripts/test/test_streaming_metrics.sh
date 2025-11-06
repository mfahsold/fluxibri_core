#!/usr/bin/env bash
# Test Ollama streaming with comprehensive metrics logging

set -euo pipefail

MODEL="${1:-qwen2.5-coder:7b-instruct}"
PROMPT="${2:-Write a Python hello world function with docstring}"

echo "=== Ollama Streaming Test with Metrics ==="
echo "Model: $MODEL"
echo "Prompt: $PROMPT"
echo ""

# Create log file with timestamp
LOGFILE="logs/streaming_test_$(date +%Y%m%d_%H%M%S).log"
mkdir -p logs

echo "📝 Logging to: $LOGFILE"
echo ""

# Start time
START_TIME=$(date +%s.%N)

# Stream response with metrics
echo "🚀 Starting streaming request..."
curl -s http://localhost:11434/api/generate \
  -d "{
    \"model\": \"$MODEL\",
    \"prompt\": \"$PROMPT\",
    \"stream\": true
  }" | while IFS= read -r line; do
    
    # Parse JSON line
    if echo "$line" | jq -e . >/dev/null 2>&1; then
        # Extract response text
        RESPONSE=$(echo "$line" | jq -r '.response // empty')
        
        # Extract metrics
        DONE=$(echo "$line" | jq -r '.done // false')
        
        # Print response chunk
        if [ -n "$RESPONSE" ]; then
            echo -n "$RESPONSE"
            echo "$RESPONSE" >> "$LOGFILE"
        fi
        
        # If this is the final chunk, extract metrics
        if [ "$DONE" = "true" ]; then
            echo ""
            echo ""
            echo "=== Performance Metrics ===" | tee -a "$LOGFILE"
            
            # Extract all metrics
            TOTAL_DURATION=$(echo "$line" | jq -r '.total_duration // 0')
            LOAD_DURATION=$(echo "$line" | jq -r '.load_duration // 0')
            PROMPT_EVAL_COUNT=$(echo "$line" | jq -r '.prompt_eval_count // 0')
            PROMPT_EVAL_DURATION=$(echo "$line" | jq -r '.prompt_eval_duration // 0')
            EVAL_COUNT=$(echo "$line" | jq -r '.eval_count // 0')
            EVAL_DURATION=$(echo "$line" | jq -r '.eval_duration // 0')
            
            # Convert nanoseconds to seconds
            TOTAL_SEC=$(echo "scale=3; $TOTAL_DURATION / 1000000000" | bc)
            LOAD_SEC=$(echo "scale=3; $LOAD_DURATION / 1000000000" | bc)
            PROMPT_EVAL_SEC=$(echo "scale=3; $PROMPT_EVAL_DURATION / 1000000000" | bc)
            EVAL_SEC=$(echo "scale=3; $EVAL_DURATION / 1000000000" | bc)
            
            # Calculate tokens/second
            if [ "$EVAL_DURATION" != "0" ] && [ "$EVAL_COUNT" != "0" ]; then
                TOKENS_PER_SEC=$(echo "scale=2; $EVAL_COUNT * 1000000000 / $EVAL_DURATION" | bc)
            else
                TOKENS_PER_SEC="N/A"
            fi
            
            if [ "$PROMPT_EVAL_DURATION" != "0" ] && [ "$PROMPT_EVAL_COUNT" != "0" ]; then
                PROMPT_TOKENS_PER_SEC=$(echo "scale=2; $PROMPT_EVAL_COUNT * 1000000000 / $PROMPT_EVAL_DURATION" | bc)
            else
                PROMPT_TOKENS_PER_SEC="N/A"
            fi
            
            # End time
            END_TIME=$(date +%s.%N)
            WALL_CLOCK_TIME=$(echo "scale=3; $END_TIME - $START_TIME" | bc)
            
            # Print metrics
            echo "⏱️  Total Duration: ${TOTAL_SEC}s" | tee -a "$LOGFILE"
            echo "📥 Model Load Time: ${LOAD_SEC}s" | tee -a "$LOGFILE"
            echo "🧮 Prompt Evaluation:" | tee -a "$LOGFILE"
            echo "   - Tokens: $PROMPT_EVAL_COUNT" | tee -a "$LOGFILE"
            echo "   - Time: ${PROMPT_EVAL_SEC}s" | tee -a "$LOGFILE"
            echo "   - Speed: ${PROMPT_TOKENS_PER_SEC} tokens/sec" | tee -a "$LOGFILE"
            echo "✨ Generation:" | tee -a "$LOGFILE"
            echo "   - Tokens: $EVAL_COUNT" | tee -a "$LOGFILE"
            echo "   - Time: ${EVAL_SEC}s" | tee -a "$LOGFILE"
            echo "   - Speed: ${TOKENS_PER_SEC} tokens/sec" | tee -a "$LOGFILE"
            echo "🕐 Wall Clock Time: ${WALL_CLOCK_TIME}s" | tee -a "$LOGFILE"
            echo "" | tee -a "$LOGFILE"
            
            # Performance assessment
            if [ "$TOKENS_PER_SEC" != "N/A" ]; then
                TOKENS_PER_SEC_INT=$(echo "$TOKENS_PER_SEC" | cut -d. -f1)
                if [ "$TOKENS_PER_SEC_INT" -gt 50 ]; then
                    echo "✅ Excellent performance (>50 tok/s)" | tee -a "$LOGFILE"
                elif [ "$TOKENS_PER_SEC_INT" -gt 20 ]; then
                    echo "✅ Good performance (20-50 tok/s)" | tee -a "$LOGFILE"
                elif [ "$TOKENS_PER_SEC_INT" -gt 10 ]; then
                    echo "⚠️  Moderate performance (10-20 tok/s)" | tee -a "$LOGFILE"
                else
                    echo "⚠️  Slow performance (<10 tok/s)" | tee -a "$LOGFILE"
                fi
            fi
        fi
    fi
done

echo ""
echo "📊 Full metrics saved to: $LOGFILE"
