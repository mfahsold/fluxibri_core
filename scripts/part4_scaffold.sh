#!/usr/bin/env bash
# scripts/part4_scaffold.sh  –  einmal ausführen
set -e
mkdir -p llm_local/context_builder llm_local/workers/llm_large tests .github/workflows
touch llm_local/context_builder/{__init__,faiss_retriever}.py
touch llm_local/workers/llm_large/{__init__,worker}.py
touch scripts/build_faiss_index.py
cat > .github/workflows/ci.yml <<'YML'
# (wird unten ausgefüllt)
YML
cat > tests/test_context_builder.py <<'PY'
# (kommt unten)
PY
cat > tests/test_big_worker_roundtrip.py <<'PY'
# (kommt unten)
PY
echo "✅  Part-4 scaffold ready"
