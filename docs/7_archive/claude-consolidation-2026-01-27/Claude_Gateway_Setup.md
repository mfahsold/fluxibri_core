# Claude Code Gateway Setup (Unified Models)

Dieses Dokument beschreibt die harmonisierte Einrichtung des Claude Code Routers (CCR) als zentrales Gateway für deine Claude CLI.

## 1. Voraussetzungen

* **Claude Code CLI**: Installiert via `npm install -g @anthropic-ai/claude-code`
* **Claude Code Router (Lokal)**: Installiert via `npm install -g @musistudio/claude-code-router`

## 2. Cluster-Infrastruktur

Der Router läuft im Cluster unter `claude.fluxibri.lan` (Ingress) und nutzt einen Nginx-Sidecar für Path-Rewrites und Streaming-Optimierung.

### Features des Gateways

* **Path Normalization**: Korrigiert redundante `/v1/v1/` Pfade, die von einigen MCP-Clients/CLI-Versionen gesendet werden.
* **Streaming Optimization**: Deaktiviert Nginx-Buffering (`proxy_buffering off`), um "Moonwalking" (hängendes Streaming) zu verhindern.
* **Model Mocking**: Liefert eine statische Modell-Liste unter `/v1/models`. Wichtig: Modelle müssen `owned_by: "anthropic"` gesetzt haben, damit die CLI sie in der `/model` Liste anzeigt.
* **Telemetry suppression**: Fängt `/api/event_logging/batch` ab, um unnötige 404-Fehler in den Logs zu vermeiden.

### Auth-Token

Der Cluster-Router verwendet den Token: `sk-ant-api-v1-fluxibri-ccr-token`. Dieser ist im Gateway-Runner hinterlegt.

## 3. Nutzung (ThinkPad)

Wir nutzen das Skript [scripts/ops/claude-cluster.sh](scripts/ops/claude-cluster.sh), um eine vollständig isolierte Umgebung für den Cluster-Modus zu starten.

### Isolation & Konfiguration

Das Skript führt folgende Schritte aus:

1. Setzt `HOME` auf `~/.claude-cluster`.
2. Initialisiert `.claude.json` mit `api: console` und der korrekten `apiBaseUrl`.
3. Setzt `ANTHROPIC_MODEL="fluxibri-7b-local"`, um die automatische Migration auf Sonnet 4.5 zu unterdrücken.
4. Exportiert `ANTHROPIC_BASE_URL` und `CLAUDE_BASE_URL` auf den Cluster-Ingress.

### Startbefehl

```bash
# Startet die CLI im Cluster-Modus
bash scripts/ops/claude-cluster.sh
```

## 4. Modell-Wechsel

In der Session kannst du wie gewohnt Modelle wechseln. Die Liste wird vom Gateway bereitgestellt:

* **fluxibri-7b-local**: Lokales Modell im Cluster via llama-box.
* **together-llama-3.3-70b**: High-Reasoning Modell via Together AI.
* **together-kimi-k2**: Modell mit Thinking-Support.

## 5. Troubleshooting

### Moonwalking (Hängendes Streaming)

Wenn Claude scheinbar antwortet, aber kein Text erscheint ("Moonwalking"), ist meist das Buffering im Proxy das Problem. In der `manifests.yaml` des `claude-router` muss `proxy_buffering off;` gesetzt sein.

### CLI ignoriert Base URL

Falls die CLI trotz `ANTHROPIC_BASE_URL` versucht, `api.anthropic.com` zu erreichen, stelle sicher, dass `sonnet45MigrationComplete: true` in der `.claude.json` steht (wird vom Skript automatisch gesetzt).
