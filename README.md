# Fluxibri

**Lokale KI, die nur läuft, wenn der Strom dafür da ist.**

Fluxibri ist die private Inferenz-Anlage eines Haushalts: ein Powergate vor
ersetzbaren Modellen auf Mac, Jetson, Raspberry Pi und der Omarchy-VM. Es
misst PV, Hausverbrauch und Batterie und antwortet ehrlich mit **jetzt** oder
**jetzt nicht**. Kein Cloud-Fallback, keine Web-Oberfläche, kein Cluster.

**Günther** ist die deutsche Sprachassistenz davor. **Haru-4B** bleibt der
Name des ursprünglichen End-to-End-Modells; es ist nicht die Bezeichnung der
gesamten Anlage.

```text
PV + Haus + Batterie ──► Energie-JSON ──► Powergate ──► lokales Modell
                                            │
                                            └── 503 + Retry-After

Mac: fluxibri / Günther / Menüleistensymbol
Pi:  Pi-Harness, ASR, TTS, Batch
Jetson: Sprachgehirn und Text
Omarchy: optionale, geleaste Zusatzleistung
```

## Für den Haushalt

Die kurze Anleitung ohne Fachchinesisch steht in
[docs/anleitung.md](docs/anleitung.md). Nach der Installation gibt es genau
zwei Wege:

- das **Sonnensymbol** in der Menüleiste: Status, Frage, Diagnose;
- den Befehl **`fluxibri`** in jedem Terminal:
  `fluxibri "…"`, `fluxibri status`, `fluxibri doctor`,
  `fluxibri task "…"`, `fluxibri talk`.

Sprachlich heißt der Assistent **Günther**. Er antwortet auf Deutsch, kurz
und ohne Werkzeug-Syntax. Eine konkrete Internetrecherche wird über ein
echtes Werkzeug ausgeführt; eine Frage nach seinen Fähigkeiten löst keine
Recherche aus.

## Installation und Betrieb

- [Installation](docs/install.md) — Mac, Jetson, Pi und frische Maschine
- [Betrieb und Diagnose](docs/operations.md) — `make doctor`, Logs, Dienste
- [Modelle und Messungen](docs/models.md) — welcher Pack auf welchem Host
- [Energiesignale](docs/power-signals.md) — der JSON-Vertrag des Zählers
- [Harness-Vertrag](docs/harness-contract.md) — OpenAI-kompatible Anbindung
- [ACP-Bridge](docs/harness-acp-bridge.md) — Anbindung an DeepAI Code

Das Gate selbst hat nur die Python-Standardbibliothek als Abhängigkeit und
läuft mit Python 3.9 oder neuer:

```bash
make setup-guenther   # einmalig: Python-Umgebung unter guenther/.venv
make guenther-client  # nativen Sprach-Client bauen
make verify           # Gate, Harness, Worker-Tests und Günther
make verify-local     # nur die hostunabhängigen Prüfungen
```

## Was im Repository liegt

| Pfad | Verantwortung |
|---|---|
| `powergate/` | Messwerte prüfen, Policy entscheiden lassen, Anfragen durchlassen oder ablehnen |
| `harness/` | Fragen, Erinnerungen und der sonnenabhängige Aufgaben-Scheduler |
| `guenther/` | Günthers Sprachlaufzeit, nativer Client und die Haru-Modellimplementierungen (PyTorch, MLX, vLLM) |
| `workers/` | Ersetzbare Modell- und Relay-Dienste für Apple Silicon und den ASM-Kanal |
| `bridges/acp/` | OpenAI-kompatibles Modell für DeepAI Code über das Gate |
| `deploy/hosts/` | Die Host-Profile: Workstation, Jetson, Pi 5, Omarchy |
| `deploy/harness/` | Anbindung des Referenz-Harness Pi |
| `app/`, `bin/fluxibri.py` | Native Menübar-App und der Befehl `fluxibri` |
| `scripts/` | Installer, Doctor, Exporter-Prüfung und Host-Werkzeuge |
| `tasks/` | Lokale Aufgaben und Erinnerungen; nie Modelle oder Geheimnisse |
| `docs/` | Produkt, Architektur, Betrieb und Entscheidungen |

Modelle sind Artefakte außerhalb von Git. Der Günther-Checkout ist Teil
desselben Repositorys; lokale Umgebungen (`guenther/.venv`,
`guenther/**/.build`) und eigene Stimmen bleiben draußen.

## Produkt und Architektur

- **[PRD](docs/prd.md)** — Zielgruppe, Anforderungen, Abnahmekriterien und
  bewusste Nicht-Ziele.
- **[Architektur](docs/architecture.md)** — Komponenten, Datenflüsse und
  Verantwortlichkeiten.
- **[Vision](docs/vision.md)** — wohin sich die Anlage entwickelt.
- **[Entscheidungen](docs/decisions.md)** — warum sie so geworden ist.

Die zentrale Regel bleibt: **Das Gate entscheidet, nicht das Modell.** Ein
fehlendes, veraltetes oder unlesbares Energiesignal ist ein Nein. Ohne Sonne
ist die Antwort nein — niemals ein stiller Wechsel zu einem Cloud-Anbieter.

## Status

Die Anlage läuft im Haushalt: Mac für Bedienung und Apple-Dienste, Jetson als
Sprachgehirn, Pi 5 für ASR/TTS und Batch, Omarchy bei Bedarf. Die Zahlen in
`docs/models.md` stammen von den dort genannten Geräten. Kleine Modelle
bleiben kleine Modelle: Ein Latenzgewinn ist kein Intelligenzbeweis.

Frühere Inkarnationen — K3s-Flotte, Go-Control-Plane, eigene Agenten-Frameworks
— liegen nur noch in der Git-Historie. Die Gründe stehen in
[docs/decisions.md](docs/decisions.md).