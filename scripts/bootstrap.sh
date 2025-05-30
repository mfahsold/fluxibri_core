#!/usr/bin/env bash
# scripts/bootstrap.sh
# Erstellt das Skeleton für llm_local von einer „grünen Wiese“ aus.

set -euo pipefail

ROOT_DIR="$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/.."

# Hilfsfunktion
mkmodule() {
  local path="${ROOT_DIR}/$1"
  mkdir -p "${path}"
  touch  "${path}/__init__.py"
}

echo "🔧  Creating llm_local package structure under ${ROOT_DIR}"

# Packages
mkmodule "llm_local"
mkmodule "llm_local/embeddings"
mkmodule "llm_local/infra"
mkmodule "llm_local/orchestrator"
mkmodule "llm_local/rpc"
mkmodule "llm_local/workers"
mkmodule "llm_local/workers/context_builder"
mkmodule "llm_local/workers/llm_large"
mkmodule "llm_local/workers/small_phi"
mkmodule "llm_local/workers/websearch"

# Static/config artefacts
install -Dm644 /dev/null "${ROOT_DIR}/llm_local/embeddings/models/.gitkeep"
install -Dm644 /dev/null "${ROOT_DIR}/llm_local/infra/compose.yml"
install -Dm644 /dev/null "${ROOT_DIR}/llm_local/infra/ports.yaml"
install -Dm644 /dev/null "${ROOT_DIR}/llm_local/orchestrator/config.yaml"
install -Dm644 /dev/null "${ROOT_DIR}/llm_local/orchestrator/grpc_api.proto"

# Worker placeholders
for f in builder.py worker.py agent.py; do
  : > "${ROOT_DIR}/llm_local/workers/context_builder/${f}" \
    "${ROOT_DIR}/llm_local/workers/llm_large/${f}" \
    "${ROOT_DIR}/llm_local/workers/small_phi/${f}" \
    "${ROOT_DIR}/llm_local/workers/websearch/${f}"
done

# Top-Level helper dirs
mkdir -p "${ROOT_DIR}/logs" "${ROOT_DIR}/scripts" "${ROOT_DIR}/tests"

touch "${ROOT_DIR}/logging.yml" \
      "${ROOT_DIR}/scripts/grpc_ping_server.py" \
      "${ROOT_DIR}/scripts/grpc_ping_client.py" \
      "${ROOT_DIR}/tests/retriever_smoke.py"

echo "✅  Skeleton created. Run 'chmod +x scripts/bootstrap.sh' once." :contentReference[oaicite:1]{index=1}
