#!/usr/bin/env bash
set -euo pipefail

# Start script for Axera ax-llm services (main_api + tokenizer)
# Behavior:
#  - If Docker is available and an ax-llm image exists, try to run the container.
#  - Otherwise try to run the local Python bridge `cmd/axera_inference.py` with
#    flags to start API and tokenizer (development mode).
#  - Writes logs to /var/log/axera/ by default and creates PID files under /var/run/axera/

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
LOGDIR="${ROOT_DIR}/logs/axera"
RUNDIR="${ROOT_DIR}/.axera_run"
API_PORT=8000
TOKENIZER_PORT=12345

mkdir -p "$LOGDIR" "$RUNDIR" || true

info(){ printf "[INFO] %s\n" "$*"; }
err(){ printf "[ERROR] %s\n" "$*" >&2; }

docker_available(){ command -v docker >/dev/null 2>&1; }

start_docker_container(){
  info "Attempting to start docker container ax-llm-server"
  # Use bind mounts so user can provide models under ./models/ax_llm
  docker run -d --name ax-llm-server \
    -p ${API_PORT}:8000 -p ${TOKENIZER_PORT}:12345 \
    -v "$ROOT_DIR/models/ax_llm":/models \
    --restart unless-stopped \
    axera/ax-llm >/dev/null 2>&1 || return 1
  info "docker container started: ax-llm-server"
  return 0
}

start_local_bridge(){
  info "Starting local axera bridge using cmd/axera_inference.py"
  if [ ! -f "$ROOT_DIR/cmd/axera_inference.py" ]; then
    err "Bridge script not found: $ROOT_DIR/cmd/axera_inference.py"
    return 2
  fi

  # Start main API
  if ! curl -sS "http://127.0.0.1:${API_PORT}/health" >/dev/null 2>&1; then
    nohup python3 "$ROOT_DIR/cmd/axera_inference.py" --start-api >> "$LOGDIR/main_api.log" 2>&1 &
    echo $! > "$RUNDIR/axera_main_api.pid"
    info "Started main_api (pid $(cat $RUNDIR/axera_main_api.pid)) -> logs: $LOGDIR/main_api.log"
  else
    info "main_api already responding on port ${API_PORT}"
  fi

  # Start tokenizer
  if ! curl -sS "http://127.0.0.1:${TOKENIZER_PORT}/get_uid" >/dev/null 2>&1; then
    nohup python3 "$ROOT_DIR/cmd/axera_inference.py" --start-tokenizer >> "$LOGDIR/tokenizer.log" 2>&1 &
    echo $! > "$RUNDIR/axera_tokenizer.pid"
    info "Started tokenizer (pid $(cat $RUNDIR/axera_tokenizer.pid)) -> logs: $LOGDIR/tokenizer.log"
  else
    info "tokenizer already responding on port ${TOKENIZER_PORT}"
  fi
  return 0
}

wait_for_health(){
  local port="$1"
  local retries=30
  local i=0
  while [ $i -lt $retries ]; do
    if curl -sS "http://127.0.0.1:${port}/health" >/dev/null 2>&1; then
      info "Service on port ${port} is healthy"
      return 0
    fi
    i=$((i+1))
    sleep 1
  done
  err "Service on port ${port} did not become healthy after ${retries}s"
  return 1
}

usage(){
  cat <<EOF
Usage: $0 [start|stop|status|docker]

  start   Start ax-llm services (docker preferred, falls back to local bridge)
  stop    Stop services (docker container or PIDs created by this script)
  status  Check ports and show PIDs
  docker  Force starting via docker container

Logs: $LOGDIR
PID files: $RUNDIR
EOF
}

case "${1:-start}" in
  start)
    if docker_available && [ "${2:-}" != "local" ]; then
      if docker ps -a --format '{{.Names}}' | grep -q '^ax-llm-server$'; then
        info "Container ax-llm-server exists. Starting/restarting container."
        docker restart ax-llm-server >/dev/null 2>&1 || true
      else
        start_docker_container || info "docker run failed; falling back to local bridge" && exit 0
      fi
      wait_for_health $API_PORT || err "Docker container health check failed"
      exit 0
    else
      start_local_bridge || exit 2
      wait_for_health $API_PORT || err "main_api not healthy"
      # tokenizer has a different health endpoint; try get_uid
      if curl -sS "http://127.0.0.1:${TOKENIZER_PORT}/get_uid" >/dev/null 2>&1; then
        info "tokenizer responsive"
      else
        err "tokenizer not responsive"
      fi
    fi
    ;;
  stop)
    info "Stopping services"
    if docker_available && docker ps --format '{{.Names}}' | grep -q '^ax-llm-server$'; then
      docker stop ax-llm-server >/dev/null 2>&1 || true
      docker rm ax-llm-server >/dev/null 2>&1 || true
      info "Stopped docker container ax-llm-server"
    fi
    if [ -f "$RUNDIR/axera_main_api.pid" ]; then
      kill "$(cat $RUNDIR/axera_main_api.pid)" >/dev/null 2>&1 || true
      rm -f "$RUNDIR/axera_main_api.pid"
      info "Stopped main_api"
    fi
    if [ -f "$RUNDIR/axera_tokenizer.pid" ]; then
      kill "$(cat $RUNDIR/axera_tokenizer.pid)" >/dev/null 2>&1 || true
      rm -f "$RUNDIR/axera_tokenizer.pid"
      info "Stopped tokenizer"
    fi
    ;;
  status)
    info "Checking ports"
    ss -ltnp | egrep ":${API_PORT}|:${TOKENIZER_PORT}" || true
    [ -f "$RUNDIR/axera_main_api.pid" ] && echo "main_api pid: $(cat $RUNDIR/axera_main_api.pid)"
    [ -f "$RUNDIR/axera_tokenizer.pid" ] && echo "tokenizer pid: $(cat $RUNDIR/axera_tokenizer.pid)"
    ;;
  docker)
    start_docker_container || exit 2
    ;;
  *)
    usage
    exit 1
    ;;
esac

exit 0
