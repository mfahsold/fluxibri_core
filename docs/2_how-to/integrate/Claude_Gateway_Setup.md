# Claude Code Gateway Setup (Unified Models)

Dieses Dokument beschreibt die harmonisierte Einrichtung des Claude Code Routers (CCR) als zentrales Gateway für deine Claude CLI.

## 1. Voraussetzungen

* **Claude Code CLI**: Installiert via `npm install -g @anthropic-ai/claude-code`
* **Claude Code Router (Lokal)**: Installiert via `npm install -g @musistudio/claude-code-router`

## 2. Cluster-Infrastruktur

Der Router läuft im Cluster unter `claude.fluxibri.lan`. Er ist so konfiguriert, dass er Anfragen an:

* **Anthropic** (direkt, falls Key vorhanden)
* **LiteLLM / Together AI** (Kimi, Ministral, etc.)

weiterleitet.

### Auth-Token

Der Cluster-Router verwendet den Token: `fluxibri-ccr-token`. Dieser muss in der lokalen Umgebung als `ANTHROPIC_API_KEY` gesetzt werden, wenn der Router angesprochen wird.

## 3. Lokale Einrichtung (ThinkPad)

Um zwischen deinem Claude Pro Abonnement und dem Cluster-Router zu wechseln, ohne jedes Mal die Konfiguration zu ändern, nutze Aliase in deiner `~/.bashrc`.

### Aliase hinzufügen

```bash
# In ~/.bashrc eintragen
# Standard-Modus (Abonnement/Login)
alias claude-pro='unset ANTHROPIC_API_KEY; unset ANTHROPIC_BASE_URL; claude'

# Cluster-Modus (Kimi, Ministral, local)
alias claude-cluster='export ANTHROPIC_BASE_URL="http://claude.fluxibri.lan"; export ANTHROPIC_API_KEY="fluxibri-ccr-token"; claude'
```

### Nutzung im Cluster-Modus

Wenn du `claude-cluster` startest, fragt die CLI:
`Detected a custom API key in your environment. Do you want to use this API key?`
Wähle **1. Yes**.

## 4. Modell-Wechsel in der CLI

Sobald du in der `claude-cluster` Session bist, kannst du Modelle wie folgt wechseln:

* **Kimi (Together)**: `/model fluxibri,together-kimi-k2`
* **Ministral (Together)**: `/model fluxibri,together-ministral-14b`
* **Local (Fluxibri)**: `/model fluxibri,fluxibri-big`

## 5. Troubleshooting

### 404 bei Modellen

Die `/v1/models` Route wird vom Router nicht unterstützt. Die Modelle werden direkt über die Provider-Namen (z.B. `fluxibri,together-kimi-k2`) angesprochen.

### 502 Bad Gateway

Stelle sicher, dass der Pod im Cluster läuft:
`kubectl get pods -n fluxibri-apps -l app=claude-router`
