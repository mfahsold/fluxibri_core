#!/bin/bash
set -e
# Idempotentes Skript zum Starten des Petals-Master-Servers.

# --- Konfiguration ---
# Ein eindeutiger Name für den DHT-Präfix unseres privaten Swarms.
# HINWEIS (Nov 2025): Die Petals-Version 2.2.0 ignoriert diesen Wert und verwendet
# standardmäßig einen vom Modellnamen abgeleiteten Präfix.
DHT_PREFIX="Llama-2-7b-chat-hf"
# Das Modell, das der Swarm ausführt. Muss auf allen Peers gleich sein.
MODEL_NAME="NousResearch/Llama-2-7b-chat-hf"
# Python-Umgebung und Installationsverzeichnis
VENV_DIR="$HOME/petals-uv-venv"
LOG_FILE="/tmp/petals_server.log"

# --- Paketversionen (Lockfile) ---
# Diese Versionen sind als kompatibel bekannt.
TORCH_VERSION="2.1.2"
HUGGINGFACE_HUB_VERSION="0.17.3"
TRANSFORMERS_VERSION="4.34.1"
ACCELERATE_VERSION="0.24.1"
HIVEMIND_VERSION="1.1.10.post2"
PETALS_VERSION="2.2.0.post1"

echo "🚀 Starte die Konfiguration des Petals-Master-Servers..."

# 1. `uv` installieren (idempotent)
if ! command -v ~/.local/bin/uv &> /dev/null; then
    echo "📦 'uv' wird installiert..."
    curl -LsSf https://astral.sh/uv/install.sh | sh
else
    echo "✅ 'uv' ist bereits installiert."
fi
# PATH für diese Sitzung exportieren
export PATH="$HOME/.local/bin:$PATH"

# 2. Python-Umgebung erstellen (idempotent)
if [ ! -d "$VENV_DIR" ]; then
    echo "🐍 Erstelle Python-Umgebung mit uv..."
    uv venv "$VENV_DIR" --python 3.11
else
    echo "✅ Python-Umgebung existiert bereits."
fi

# 3. Abhängigkeiten installieren (idempotent)
echo "🧩 Installiere Abhängigkeiten mit 'Lockfile'-Versionen..."
uv pip install --python "$VENV_DIR/bin/python" \
    "torch==$TORCH_VERSION" \
    "huggingface-hub==$HUGGINGFACE_HUB_VERSION" \
    "transformers==$TRANSFORMERS_VERSION" \
    "accelerate==$ACCELERATE_VERSION" \
    "hivemind==$HIVEMIND_VERSION" \
    "petals==$PETALS_VERSION"

# 4. Petals-Server starten
echo "🔥 Starte Petals-Server..."
# Wir verwenden nohup, um den Prozess im Hintergrund laufen zu lassen.
# Der erste Server in einem Swarm benötigt keine --initial_peers.
nohup "$VENV_DIR/bin/python" -m petals.cli.run_server "$MODEL_NAME" \
    --dht_prefix "$DHT_PREFIX" \
    --torch_dtype float32 > "$LOG_FILE" 2>&1 &

echo "✅ Petals-Server gestartet. Logs werden in '$LOG_FILE' geschrieben."
echo "🎉 Setup abgeschlossen!"
