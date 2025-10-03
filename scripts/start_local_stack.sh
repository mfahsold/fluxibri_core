#!/usr/bin/env bash
# Start Fluxibri stack locally (without Docker)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_ROOT"

# Load environment
if [ -f .env ]; then
    set -a
    source .env
    set +a
fi

# Override with .env.local if exists
if [ -f .env.local ]; then
    set -a
    source .env.local
    set +a
fi

# Create logs directory
mkdir -p logs

# Default ports
REDIS_PORT="${REDIS_PORT:-6379}"
REDIS_PASSWORD="${REDIS_PASSWORD:-}"
RETRIEVER_PORT="${RETRIEVER_PORT:-9001}"
ORCHESTRATOR_PORT="${ORCHESTRATOR_GRPC_PORT:-9000}"
API_SERVER_PORT="${API_SERVER_PORT:-8080}"
LATENT_REASONER_PORT="${LATENT_REASONER_PORT:-9105}"
WORKER_PICO_PORT="${WORKER_PICO_PORT:-9102}"
WORKER_SMALL_PORT="${WORKER_SMALL_PORT:-9103}"

# Model paths
MODEL_CACHE="${MODEL_CACHE:-/home/matthias/fluxibri-models}"
MICRO_MODEL_PATH="${MICRO_MODEL_PATH:-$MODEL_CACHE/gemma-3n-E2B-it/gemma-3n-E2B-it-Q4_K_M.gguf}"
SMALL_MODEL_PATH="${SMALL_MODEL_PATH:-$MODEL_CACHE/gemma-3n-E2B-it/gemma-3n-E2B-it-Q4_K_M.gguf}"
LATENT_MODEL_REFINE="${LATENT_MODEL_PATH:-$MODEL_CACHE/latent/perceiver/model_refine.onnx}"
LATENT_MODEL_DECODE="${LATENT_MODEL_DECODE_PATH:-$MODEL_CACHE/latent/perceiver/model_decode.onnx}"

# Normalize provider selection early so downstream services receive a valid value.
LATENT_MODEL_PROVIDER="${LATENT_MODEL_PROVIDER:-cpu}"
case "${LATENT_MODEL_PROVIDER,,}" in
    ""|cpu)
        LATENT_MODEL_PROVIDER="cpu"
        ;;
    onnx)
        echo "ℹ️  LATENT_MODEL_PROVIDER=onnx maps to the CPU provider. Update .env to use cpu/cuda/tensorrt."
        LATENT_MODEL_PROVIDER="cpu"
        ;;
    cuda|tensorrt)
        LATENT_MODEL_PROVIDER="${LATENT_MODEL_PROVIDER,,}"
        ;;
    *)
        echo "⚠️  Unknown LATENT_MODEL_PROVIDER '${LATENT_MODEL_PROVIDER}'. Falling back to cpu."
        LATENT_MODEL_PROVIDER="cpu"
        ;;
esac

# Redis URL with auth
if [ -n "$REDIS_PASSWORD" ]; then
    REDIS_URL="redis://:${REDIS_PASSWORD}@localhost:${REDIS_PORT}/0"
else
    REDIS_URL="redis://localhost:${REDIS_PORT}/0"
fi

# Check if Redis is running
if ! redis-cli -h localhost -p "$REDIS_PORT" ${REDIS_PASSWORD:+-a "$REDIS_PASSWORD"} ping >/dev/null 2>&1; then
    echo "❌ Redis is not running on port $REDIS_PORT"
    echo "   Start Redis with: docker compose -f deploy/compose/docker-compose.yml up -d redis"
    exit 1
fi

echo "✅ Redis is running"

# Check required binaries
for binary in orchestrator retriever worker_pico worker_small api_server latentreasoner; do
    if [ ! -x "./$binary" ]; then
        echo "❌ Binary $binary not found or not executable"
        echo "   Build with: CGO_ENABLED=1 go build -tags llama -o $binary ./cmd/$binary"
        exit 1
    fi
done

echo "✅ All binaries present"

# Check required models
if [ ! -f "$MICRO_MODEL_PATH" ]; then
    echo "❌ Micro model not found: $MICRO_MODEL_PATH"
    exit 1
fi

if [ ! -f "$LATENT_MODEL_REFINE" ]; then
    echo "⚠️  Latent refine model not found: $LATENT_MODEL_REFINE"
    echo "   Latent reasoning will use PerceiverLite fallback"
fi

echo "✅ Models present"

# Kill existing services
echo "🔄 Stopping existing services..."
pkill -f "./retriever" || true
pkill -f "./orchestrator" || true
pkill -f "./worker_pico" || true
pkill -f "./worker_small" || true
pkill -f "./api_server" || true
pkill -f "./latentreasoner" || true
sleep 2

echo "🚀 Starting services..."

# 1. Start Retriever
echo "  ▶ Starting Retriever on port $RETRIEVER_PORT..."
RETRIEVER_GRPC_PORT="$RETRIEVER_PORT" \
REDIS_URL="$REDIS_URL" \
    ./retriever > logs/retriever.log 2>&1 &
RETRIEVER_PID=$!
sleep 1

# 2. Start Latent Reasoner
echo "  ▶ Starting Latent Reasoner on port $LATENT_REASONER_PORT..."
LATENT_REASONER_PORT="$LATENT_REASONER_PORT" \
LATENT_MODEL_PROVIDER="$LATENT_MODEL_PROVIDER" \
LATENT_MODEL_PATH="$LATENT_MODEL_REFINE" \
LATENT_MODEL_DECODE_PATH="$LATENT_MODEL_DECODE" \
REDIS_URL="$REDIS_URL" \
    ./latentreasoner > logs/latentreasoner.log 2>&1 &
LATENT_PID=$!
sleep 1

# 3. Start Worker Pico
echo "  ▶ Starting Worker Pico on port $WORKER_PICO_PORT..."
WORKER_GRPC_PORT="$WORKER_PICO_PORT" \
WORKER_TYPE="pico" \
FLUXIBRI_BACKEND="${FLUXIBRI_BACKEND:-llama-native}" \
MICRO_MODEL_PATH="$MICRO_MODEL_PATH" \
REDIS_URL="$REDIS_URL" \
RETRIEVER_ADDR="localhost:$RETRIEVER_PORT" \
LATENT_REASONER_ADDR="localhost:$LATENT_REASONER_PORT" \
    ./worker_pico --insecure > logs/worker_pico.log 2>&1 &
WORKER_PICO_PID=$!
sleep 1

# 4. Start Worker Small
echo "  ▶ Starting Worker Small on port $WORKER_SMALL_PORT..."
WORKER_GRPC_PORT="$WORKER_SMALL_PORT" \
WORKER_TYPE="small" \
FLUXIBRI_BACKEND="${FLUXIBRI_BACKEND:-llama-native}" \
SMALL_MODEL_PATH="$SMALL_MODEL_PATH" \
REDIS_URL="$REDIS_URL" \
RETRIEVER_ADDR="localhost:$RETRIEVER_PORT" \
    ./worker_small --insecure > logs/worker_small.log 2>&1 &
WORKER_SMALL_PID=$!
sleep 1

# 5. Start Orchestrator
echo "  ▶ Starting Orchestrator on port $ORCHESTRATOR_PORT..."
ORCHESTRATOR_GRPC_PORT="$ORCHESTRATOR_PORT" \
REDIS_URL="$REDIS_URL" \
RETRIEVER_ADDR="localhost:$RETRIEVER_PORT" \
LATENT_REASONER_ADDR="localhost:$LATENT_REASONER_PORT" \
FLUXIBRI_BACKEND="${FLUXIBRI_BACKEND:-llama-native}" \
MICRO_MODEL_PATH="$MICRO_MODEL_PATH" \
SMALL_MODEL_PATH="$SMALL_MODEL_PATH" \
    ./orchestrator > logs/orchestrator.log 2>&1 &
ORCHESTRATOR_PID=$!
sleep 2

# 6. Start API Server
echo "  ▶ Starting API Server on port $API_SERVER_PORT..."
API_SERVER_PORT="$API_SERVER_PORT" \
ORCHESTRATOR_ADDR="localhost:$ORCHESTRATOR_PORT" \
    ./api_server > logs/api_server.log 2>&1 &
API_SERVER_PID=$!
sleep 1

echo ""
echo "✅ All services started!"
echo ""
echo "📊 Service Status:"
echo "  • Redis:             localhost:$REDIS_PORT"
echo "  • Retriever:         localhost:$RETRIEVER_PORT (PID: $RETRIEVER_PID)"
echo "  • Latent Reasoner:   localhost:$LATENT_REASONER_PORT (PID: $LATENT_PID)"
echo "  • Worker Pico:       localhost:$WORKER_PICO_PORT (PID: $WORKER_PICO_PID)"
echo "  • Worker Small:      localhost:$WORKER_SMALL_PORT (PID: $WORKER_SMALL_PID)"
echo "  • Orchestrator:      localhost:$ORCHESTRATOR_PORT (PID: $ORCHESTRATOR_PID)"
echo "  • API Server:        localhost:$API_SERVER_PORT (PID: $API_SERVER_PID)"
echo ""
echo "📝 Logs in: logs/"
echo ""
echo "🧪 Test with:"
echo "  ./fluxibri ask 'Was ist ONNX Runtime und wie hilft es bei der Inferenz?'"
echo ""
echo "🛑 Stop all services:"
echo "  pkill -f './retriever|./orchestrator|./worker|./api_server|./latentreasoner'"
echo ""

# Wait for interrupt
trap 'echo ""; echo "🛑 Stopping all services..."; kill $RETRIEVER_PID $LATENT_PID $WORKER_PICO_PID $WORKER_SMALL_PID $ORCHESTRATOR_PID $API_SERVER_PID 2>/dev/null; exit 0' INT TERM

# Tail all logs
echo "📋 Tailing logs (Ctrl+C to stop):"
tail -f logs/retriever.log logs/latentreasoner.log logs/worker_pico.log logs/worker_small.log logs/orchestrator.log logs/api_server.log
