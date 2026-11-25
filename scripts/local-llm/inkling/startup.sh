#!/bin/bash
# Startup-Skript fuer die L4-VM: Ollama + Inkling 2 Mini (IQ4_NL), 32k Kontext.
set -euxo pipefail
export DEBIAN_FRONTEND=noninteractive

# 1) Ollama installieren (bringt eigenes systemd-Unit mit), gepinnt auf die
#    am 2026-11-24 aktuelle Version. Ohne OLLAMA_VERSION zieht install.sh die
#    jeweils neueste Version und der Lauf ist nicht reproduzierbar.
curl -fsSL https://ollama.com/install.sh | OLLAMA_VERSION=0.40.18 sh

# 2) Serving-Parameter setzen
mkdir -p /etc/systemd/system/ollama.service.d
cat > /etc/systemd/system/ollama.service.d/override.conf <<'EOF'
[Service]
Environment="OLLAMA_HOST=0.0.0.0:11434"
Environment="OLLAMA_NUM_PARALLEL=1"
Environment="OLLAMA_MAX_LOADED_MODELS=1"
Environment="OLLAMA_CONTEXT_LENGTH=32768"
Environment="OLLAMA_FLASH_ATTENTION=1"
Environment="OLLAMA_KV_CACHE_TYPE=q8_0"
Environment="OLLAMA_KEEP_ALIVE=30m"
EOF
systemctl daemon-reload
systemctl restart ollama

# 3) Modell im Hintergrund ziehen (17,6 GB)
nohup bash -c 'until ollama list >/dev/null 2>&1; do sleep 3; done; ollama pull inkling-2-mini:26b-a5b-iq4_NL' \
  > /var/log/inkling-pull.log 2>&1 &

echo "startup done $(date -Is)" >> /var/log/inkling-startup.log