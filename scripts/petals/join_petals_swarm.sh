#!/bin/bash
set -e
# Idempotentes Skript zum Hinzufügen eines neuen Workers zum Petals-Swarm.

# --- Konfiguration ---
# Der erste Peer, mit dem sich dieser Worker verbinden soll.
# Dies sollte die IP-Adresse des Master-Knotens sein.
INITIAL_PEER_IP="192.168.1.13"
# Ein eindeutiger Name für den DHT-Präfix unseres privaten Swarms.
DHT_PREFIX="fluxibri-petals-poc"
# Das Modell, das der Swarm ausführt. Muss auf allen Peers gleich sein.
MODEL_NAME="meta-llama/Llama-2-7b-chat-hf"
# Python-Umgebung und Installationsverzeichnis
VENV_DIR="$HOME/petals-uv-venv"

# --- Paketversionen (Lockfile) ---
# Diese Versionen sind als kompatibel bekannt.
TORCH_VERSION="2.1.2"
HUGGINGFACE_HUB_VERSION="0.17.3"
TRANSFORMERS_VERSION="4.34.1"
ACCELERATE_VERSION="0.24.1"
HIVEMIND_VERSION="1.1.10.post2"
PETALS_VERSION="2.2.0.post1"

echo "🚀 Starte die Konfiguration des Petals-Workers..."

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

# 4. Initialen Peer finden
echo "🌐 Suche nach dem initialen Peer unter $INITIAL_PEER_IP..."
# Wir müssen die Multiaddresse des ersten Peers abrufen.
# Wir gehen davon aus, dass der erste Peer seine Informationen in einer Log-Datei speichert.
# In einem robusten System würde dies über einen Discovery-Service geschehen.
INITIAL_PEER_ADDR=$(ssh -o StrictHostKeyChecking=no -o ConnectTimeout=5 "codeai@$INITIAL_PEER_IP" "grep 'Running DHT node' ~/petals_server.log | head -n 1 | sed -E 's/.*(p2p.*).*/\1/'")

if [ -z "$INITIAL_PEER_ADDR" ]; then
    echo "❌ Fehler: Konnte die Adresse des initialen Peers nicht finden. Läuft der Server auf $INITIAL_PEER_IP?"
    exit 1
fi
echo "✅ Initialer Peer gefunden: $INITIAL_PEER_ADDR"

# 5. Petals-Worker starten
echo "🔥 Starte Petals-Worker und verbinde mit dem Swarm..."
# Wir verwenden nohup, um den Prozess im Hintergrund laufen zu lassen.
nohup "$VENV_DIR/bin/python" -m petals.cli.run_server "$MODEL_NAME" \
    --dht_prefix "$DHT_PREFIX" \
    --initial_peers "$INITIAL_PEER_ADDR" \
    --torch_dtype float32 > "$HOME/petals_worker.log" 2>&1 &

echo "✅ Petals-Worker gestartet. Logs werden in '$HOME/petals_worker.log' geschrieben."
echo "🎉 Setup abgeschlossen!"
