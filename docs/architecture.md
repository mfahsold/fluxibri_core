# Architektur

Fluxibri ist eine kleine, verteilte Inferenz-Anlage mit einer einzigen
Entscheidungsinstanz. Die Workstation orchestriert und bedient; sie muss
nicht alle Gewichte halten. Modelle sind austauschbar, die Energiezusage
nicht.

```text
                 ┌──────────────────────────────┐
  PV, Haus,      │ Exporter: ein JSON-Snapshot  │
  Batterie ─────►│ pv, last, soc, laden, preis  │
                 └──────────────┬───────────────┘
                                │ HTTP, zwischengespeichert
                                ▼
  fluxibri / Pi / ACP ──► ┌─────────────────────┐
  Scheduler / Sprache     │ Powergate           │
                          │ prüfen → entscheiden│
                          │ routen → messen     │
                          └───┬────────┬────┬───┘
                              │Text    │Bild│Sprach-Grant
                              ▼        ▼    ▼
                         ┌────────┐┌──────┐┌───────────────┐
  Mac (MLX) ────────────►│ Text   ││Vision││ Günther       │
  Jetson (CUDA) ────────►│ Worker │└──────┘│ ASR→Brain→TTS │
  Pi 5 (CPU/NPU) ───────►└────────┘        └───────────────┘
  Omarchy (Lease) ──────► optional          Audio nicht über Gate
```

## Verantwortlichkeiten

| Komponente | Verantwortung | Code |
|---|---|---|
| **Powergate** | Signal validieren, Policy auswerten, Kanal wählen, Anfrage weiterreichen oder ablehnen | `powergate/server.py` |
| **Policy** | Schwellen, Klassen, Aliase, Token- und Session-Grenzen | `powergate/policy.py` |
| **Konfiguration** | Env-Datei und Kanal-Tabelle prüfen, bevor ein Port geöffnet wird | `powergate/config.py` |
| **Front Door** | `fluxibri ask/status/doctor/task/talk` aus jedem Verzeichnis | `bin/fluxibri.py` |
| **Menübar-App** | Nativer Zustand und deutsche Kurzbefehle auf dem Mac | `app/` |
| **Harness** | Fragen, Journal, Fakten, Abruf und solar gesteuerte Aufgaben | `harness/` |
| **Worker** | Genau einen Modelldienst laden und bedienen | `workers/` |
| **ACP-Bridge** | Das Gate als DeepAI-Code-Modell anbieten | `bridges/acp/bridge.py` |
| **Host-Profile** | launchd-/systemd-Einheiten und Kanal-Umgebungen | `deploy/hosts/` |
| **Harness-Profil** | Pi als Referenz-Harness an das Gate binden | `deploy/harness/pi/` |
| **Günther / Stimme** | Nativer Client, Sprachkette und die Haru-Modellimplementierungen | `guenther/` |
| **Doctor** | Laufende Kette lesen und eine verständliche Diagnose liefern | `scripts/doctor.py` |

## Der Text- und Bildpfad

1. Ein Aufrufer sendet eine OpenAI-kompatible Anfrage an
   `/v1/chat/completions`. `X-Job-Class` unterscheidet interaktive Arbeit,
   Hintergrundarbeit und Batch.
2. Ein Bildteil macht die Anfrage zu einem Vision-Durchlauf. Ein
   Sprachmodellname ist hier ungültig; Sprache beginnt mit
   `POST /v1/session`.
3. Das Gate verwendet einen frischen Messwert. Ist er zu alt, wird neu
   gelesen. Schlägt das fehl und ist der Snapshot älter als
   `ENERGY_STALE_MAX`, ist die Antwort **Nein**.
4. Die Policy liefert Klasse, Modellname und Token-Obergrenze.
   Hintergrundarbeit bekommt nur bei ausreichendem Überschuss ein Ja;
   Batteriepuffer und günstige Tarife sind interaktive Zugeständnisse.
5. Ein bekanntes Kanalmodell behält seinen Namen. Routing ist Konfiguration,
   keine stillschweigende Modellwahl durch das LLM.
6. Bei einem Nein folgt `503` mit Grund und `Retry-After`. Bei einem Ja
   werden Modell und Token-Grenze gesetzt, die Anfrage weitergereicht und
   die Entscheidung in `X-Power-*`-Headern zurückgegeben.

`/power` liefert denselben Zustand für Menschen, Menübar, Scheduler und
Doctor. Ein Client muss nicht raten, warum er warten soll.

## Der Sprachpfad

Günther besteht aus drei entkoppelten Arbeitern:

```text
Mikrofon → ASR → Gehirn über Gate → TTS → Lautsprecher
           Pi       Jetson          Pi
```

1. Der Client bittet das Gate um eine Sprachreservierung. Das Gate vergibt
   den einen Haushaltsslot und liefert Ziel und Laufzeit.
2. ASR und TTS laufen als eigene Prozesse; das Gehirn ist ein normaler
   Gate-Kanal. Audio wird nicht durch das Gate geschleift.
3. Die Reservierung wird an Turn-Grenzen erneuert. Bei Entzug oder Verlust
   endet die Sitzung hörbar.
4. Vollständig bestimmte Rechercheaufträge werden direkt in einen echten
   Werkzeugaufruf übersetzt. Das spart eine langsame Modellentscheidung.
5. Reine Fähigkeitsfragen bleiben werkzeugfrei. Werkzeugrunden sind stumm;
   nur die feste Ansage nach einem realen Web-Aufruf wird gesprochen und
   bleibt aus Verlauf und Antwortprotokoll heraus.

Der Code der Sprachkette liegt in `guenther/` im selben Repository. Der
Unterordner enthält Günthers produktive MLX-Laufzeit (`haru_mlx.guenther`),
den nativen Client sowie die ursprünglichen Haru-Implementierungen für
PyTorch, MLX und vLLM. Die Paketnamen bleiben `haru`, `haru_mlx` und
`haru_vllm`, weil sie zum Modell gehören; der Checkout-Pfad und der
produktseitige Name sind davon unabhängig.

## Platzierung der Modelle

- **Mac:** Bedienung, Menübar, Fluxibri-Befehl, Apple-Text/Vision und lokale
  Entwicklung. Kein produktiver Zwang, das Sprachgehirn hier zu halten.
- **Jetson:** das gemessene Sprachgehirn und ein CUDA-Textkanal.
- **Pi 5:** ASR, TTS, CPU-Text, NPU-Vision und der Referenz-Harness.
- **Omarchy:** ein optionaler Kanal beziehungsweise eine zeitlich begrenzte
  Lease; bei fehlender Erlaubnis wird die Maschine gestoppt.

Die tatsächlichen Modelle, Quantisierungen und Messwerte stehen in
[models.md](models.md). Eine schnellere kleine Antwort ist kein Beleg für
allgemein höhere Intelligenz.

## Warum diese Form

- **Ein Gate statt eines Clusters.** Ein Haushalt braucht eine nachvollziehbare
  Entscheidung, kein Orchestrierungsprodukt.
- **Fail closed.** Ein stiller Ja-Fehler kostet Strom und Vertrauen.
- **Offene Nähte.** OpenAI-HTTP, ein JSON-Energievertrag und einfache
  Prozessgrenzen halten Modelle und Harness ersetzbar.
- **Keine Cloud.** Wenn kein lokaler Worker arbeiten darf, ist die Antwort
  nein.
- **Standardbibliothek im Gate.** Die Policy-Autorität bekommt keine neue
  Laufzeitabhängigkeit; schwere Abhängigkeiten bleiben bei den Workern.

## Bewusste Grenzen

- Keine eigene Authentisierung: Loopback oder vertrauenswürdiges Netz.
- Keine versteckte Warteschlange: der Scheduler des Aufrufers besitzt sie.
- Keine Modelle in Git und keine automatischen Gewichtsdownloads.
- Keine Web-UI, keine Hausautomations-Aktionen ohne eigenen Werkzeugvertrag.
- Keine Aussage über die elektrische Sicherheit der realen Anlage.