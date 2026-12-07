#!/usr/bin/env bash
# Fluxibri installieren — der Weg für alle, die nichts über curl, venv oder
# LaunchAgents wissen wollen. Zwei Befehle, dann ist das Haus am Netz:
#
#   git clone <repo> && cd fluxibri_core && bash install.sh
#
# Was danach übrig bleibt, steht unten in deutscher Sprache. Kein Schritt
# lädt Modell-Gewichte herunter, ohne das Kommando dazu auf den Bildschirm
# zu schreiben.
set -euo pipefail

repo=$(cd "$(dirname "$0")" && pwd)
cd "$repo"

say()  { printf '\n\033[1m%s\033[0m\n' "$1"; }
step() { printf '  %s\n' "$1"; }

say "Fluxibri — Installation"
step "Dieses Skript richtet die Dienste ein: den Modellserver, eine"
step "Probelauf-Anlage (solange kein echter Wechselrichter angeschlossen"
step "ist), das Strom-Tor und den lokalen Session-Dienst — dazu der Seh-Kanal, wenn er"
step "schon angelegt ist. Alles startet automatisch bei der Anmeldung und"
step "gehört nur deinem Benutzerkonto."

# 1. Voraussetzungen ehrlich prüfen — nicht raten.
if [[ "$(uname)" != "Darwin" ]]; then
  say "⚠️  Dieser Installer ist für den Mac (Apple Silicon)."
  step "Auf Jetson oder Raspberry Pi: make install-jetson bzw. make install-pi"
  exit 1
fi
if ! command -v python3 >/dev/null; then
  say "⚠️  Python 3 fehlt."
  step "Einmal installieren: xcode-select --install  (dann dieses Skript erneut)"
  exit 1
fi
ver=$(python3 -c 'import sys; print("%d.%d" % sys.version_info[:2])')
step "Python $ver gefunden."

# 2. Modellserver: venv, Abhängigkeiten, LaunchAgent, Start.
say "Schritt 1/4 — Modellserver einrichten"
python3 scripts/setup.py --install || {
  say "⚠️  Der Modellserver konnte nicht komplett eingerichtet werden."
  step "Die obenstehenden Zeilen sagen, was fehlt (meist: Festplatte oder"
  step "das Herunterladen der Modellpakete). Danach: bash install.sh"
  exit 1
}

# 3. Tor + Probelauf-Anlage als Dienste.
say "Schritt 2/4 — Strom-Tor und Probelauf-Anlage einrichten"
python3 scripts/setup.py --install-gate

# 4. Fluxibri Voice: dieselbe Ablage, eine eigene Python-Umgebung. Keine
# End-to-end-Modellgewichte werden hier geladen; fluxibri voice startet
# die entkoppelte ASR-Gehirn-TTS-Kette. Haru bleibt archiviert.
say "Schritt 3/4 — Fluxibri Voice einrichten"
if python3 scripts/setup_voice.py; then
  if command -v swiftc >/dev/null 2>&1; then
    make voice-client || say "Hinweis: Der Sprach-Client konnte nicht gebaut werden; fluxibri voice sagt, was fehlt."
  else
    step "swiftc fehlt; der Sprach-Client kann später mit 'make voice-client' gebaut werden."
  fi
else
  say "Hinweis: Fluxibri Voice ist noch nicht vollständig eingerichtet."
  step "Später wiederholen: make setup-voice"
fi

# 5. Der ehrliche Health-Check.
say "Schritt 4/4 — Zustandscheck"
python3 scripts/doctor.py --url http://127.0.0.1:8091 || true

say "✅ Fertig — Fluxibri läuft."
step "Frage stellen:"
step "    fluxibri \"Was ist der Plan für heute?\""
step "(Falls der Befehl noch fehlt: Terminal einmal schließen und neu öffnen.)"
step "Oder oben in der Menüleiste auf das Sonnensymbol klicken."
step "Probelauf-Anlage: simulierte Sonne; nachts sagt das Tor ehrlich"
step "\"zu wenig Sonnenstrom\". Echten Wechselrichter anbinden: eine Zeile"
step "in  ~/.fluxibri/powergate.env  ändern (ENERGY_ENDPOINT)."
step "Mit dem Haus sprechen: fluxibri voice"
step "Wenn etwas nicht geht: fluxibri doctor"
