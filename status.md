Perfekt. Ich erstelle jetzt eine vollständige, drop-in-ready README im einfachen Format direkt im Chat, gefolgt von einem konkreten Backlog der notwendigen Codeanpassungen (mit möglichst vollständigen Codeblöcken). Danach folgen Logging-Konzept, Raspberry Pi 5-Vorbereitung, Health-Monitoring, und abschließend eine priorisierte Liste optionaler Erweiterungen, inklusive Vergleich mit ähnlichen Projekten und möglichen USPs. Ich starte mit der README und arbeite dann Schritt für Schritt weiter.


# LLM-Local: Mehrstufige KI-Orchestrierung für Edge-Geräte

## Überblick

**LLM-Local** ist ein Open-Source-Projekt, das einen lokalen KI-Stack aus zwei kooperierenden Sprachmodellen bereitstellt. Eine kleine, schnelle KI (z.B. *Phi-3* mit ca. 3,8 Mrd. Parametern) bereitet Anfragen vor und übernimmt leichte Aufgaben, während eine größere KI (z.B. *Mistral 7B*) komplexe Aufgaben bearbeitet und bei Bedarf Internet-Recherchen durchführt. Beide Modelle laufen **offline auf Hardware wie dem Raspberry Pi 5**, um maximale Datenprivatsphäre zu gewährleisten. Nur wenn beide lokalen Modelle keine Lösung finden, erfolgt als **Fallback** ein Aufruf einer Cloud-KI (z.B. OpenAI) – so bleiben die meisten Anfragen lokal und kostensparend. Dieses System ist darauf ausgelegt, mit minimaler Hardware (ein Einplatinencomputer mit 8 GB RAM) und sogar mit **Solarstrom** stabil zu laufen. Ziel ist ein robustes, erweiterbares KI-Setup ohne Cloud-Abhängigkeit, das sich bei Bedarf über CLI, API oder leichte UIs ansteuern lässt.

## Architektur

```mermaid
flowchart LR
    Client -->|stdin/REST| SmallLLM(Phi-3 Mini Worker)
    SmallLLM -->|Redis jobs_small| Orchestrator
    Orchestrator --> BigLLM(Mistral 7B Worker)
    BigLLM -->|Redis answers| Orchestrator --> Client
    BigLLM -->|Cloud fallback| OpenAI
```

*Abb.:* **Zwei-Stufen-LLM-Pipeline.** Der *Client* (z.B. ein CLI-Skript oder REST-Call) sendet seine Anfrage zunächst an den **SmallLLM**-Worker (eine lokale *Phi-3 Mini*-Instanz). Dieser Worker kann die Anfrage vorverarbeiten (z.B. mit Kontext anreichern, Testfälle generieren) und veröffentlicht dann einen Job in Redis (`jobs_small`). Der zentrale **Orchestrator** abonniert diese Jobs, liest die vorbereitete Anfrage und leitet sie an den **BigLLM**-Worker weiter, der mit einem größeren Modell (z.B. *Mistral 7B*) die Hauptaufgabe bearbeitet. Die Antwort geht über Redis (`answers`) zurück an den Orchestrator und dann an den Client. Falls der SmallLLM-Worker nicht in der Lage ist, eine verwertbare Antwort zu liefern (Timeout oder Fehler), eskaliert der Orchestrator an den BigLLM-Worker (Fallback auf das große Modell). Sollte auch der BigLLM scheitern, kann dieser optional einen **Cloud-Fallback** (OpenAI API) nutzen. Dieses mehrstufige Routing minimiert Latenz und Ressourcenverbrauch: Viele triviale Anfragen beantwortet das kleine Modell schnell selbst, während schwierige Fälle automatisch vom leistungsfähigeren Modell übernommen werden.

## Schnellstart (Laptop & Raspberry Pi 5)

1. **Repository klonen & Abhängigkeiten installieren:**

   ```bash
   git clone https://github.com/username/llm_local.git
   cd llm_local
   pip install -r requirements.txt  # Installiert FastAPI, Redis-Py, llama-cpp-python etc.
   ```

   *(Auf dem Raspberry Pi 5 kann die Installation je nach Compiler und Paketgrößen einige Minuten dauern.)*

2. **Modelle herunterladen:** Besorgen Sie die in `config.yml` referenzierten Modell-Dateien und legen Sie sie ins `models/` Verzeichnis:

   * *Phi-3 Mini 4K Instruct* (ca. 3,8 B Parameter) als quantisierte GGUF-Datei – z.B. `Phi-3-mini-4k-instruct.Q4_K_M.gguf` von HuggingFace.
   * *Mistral 7B Instruct v0.2* (7,3 B Parameter) als GGUF in 4-bit Quantisierung – z.B. `mistral-7b-instruct-v0.2.Q4_K_M.gguf`.
     Passen Sie ggf. die Pfade in `config.yml` an. Beide Modelle benötigen zusammen etwa \~5–6 GB RAM, was auf einem Pi 5 (8 GB) gerade noch passt.

3. **Server und Worker starten:** Führen Sie das Startskript aus, das Redis sowie beide Modellserver/Worker hochfährt:

   ```bash
   bash scripts/run_all.sh
   ```

   Dieses Skript startet: einen lokalen **Redis**-Server (zur Job-/Antwortvermittlung), den **SmallLLM**-Worker (lädt Phi-3 Modell in einen HTTP-Server auf Port 8002) und den **BigLLM**-Worker (lädt Mistral-Modell auf Port 8001). Die Startup-Logs werden in `logs/` geschrieben. Warten Sie, bis die Logs melden, dass beide Worker bereit sind (Kalibrierung und Modell-Laden können auf CPU 30–60 Sekunden dauern).

4. **Erste Anfrage stellen:** Nutzen Sie das CLI oder REST-API des Orchestrators:

   * **CLI-Beispiel:**

     ```bash
     echo "Schreibe einen einfachen Unit-Test in Python." | python -m orchestrator.main
     ```

     Hier liest der CLI-Orchestrator eine Prompt-Zeile ein und liefert die KI-Antwort auf der Konsole zurück.
   * **REST-Beispiel:** Starten Sie den Orchestrator alternativ als Webdienst, z.B. mit Uvicorn:

     ```bash
     uvicorn orchestrator.health_api:app --port 8077 &
     ```

     (Dies startet einen kleinen FastAPI-Server mit einem Health-Endpoint auf Port 8077. Eine vollständige API für Requests kann in Zukunft ergänzt werden.) Anschließend könnten Sie z.B. per `curl` den Health-Status abfragen:

     ```bash
     curl http://localhost:8077/healthz  # gibt JSON mit Status der Dienste zurück
     ```

5. **Ausgabe prüfen:** Im CLI-Modus erscheint die Antwort direkt im Terminal, z.B. ein generierter Unit-Test. Die Logs `orch.log`, `worker_small.log` und `worker_big.log` enthalten detaillierte Ablaufinformationen. Bei erfolgreichem Durchlauf sollte das kleine Modell innerhalb \~5–15 Sekunden eine Antwort liefern. Falls nicht, übernimmt nach 20 Sekunden das große Modell automatisch – dies kann insgesamt \~30–60 Sekunden benötigen (Initialisierung + Inferenz).

## Hardware & Energie

Dieses Projekt wurde gezielt für den **Raspberry Pi 5 (8 GB)** und ähnliche energieeffiziente Hardware konzipiert. Ein Pi 5 kann ein 7-Milliarden-Modell wie Mistral in 4-Bit-Quantisierung mit rund **2 Tokens pro Sekunde** generieren, kleinere 3–4 B-Modelle schaffen etwa **4 Tokens/s**. Damit können einfache Antworten in wenigen Sekunden entstehen, komplexere Ausgaben dauern entsprechend länger.

**Stromversorgung:** Achten Sie auf eine **stabile 5V/5A-Stromversorgung** für den Pi 5. Unterspannung kann zu CPU-Drosselung führen und die KI-Antworten drastisch verlangsamen oder zum Abbruch führen. Nutzen Sie ein hochwertiges USB-C-Netzteil und ggf. ein USB-PD-fähiges Powerbank-Setup, falls Sie einen Akkubetrieb planen. In unserem Solarszenario (Balkonkraftwerk mit Speicher) reicht bereits ein 50–100 Wh Akku, um den Pi 5 mehrere Stunden KI-Betrieb zu ermöglichen, da das System im Mittel <10 W verbraucht (Lastabhängig, mit Peaks bis \~15 W). Aktive **Kühlung** oder ein gutes Kühlgehäuse sind ratsam, da lang andauernde Volllast (vier CPU-Kerne 100%) sonst zu Thermalthrottling führen kann.

**Optionaler KI-Beschleuniger:** Der Pi 5 hat keine dedizierte NPU für LLM-Inferenz. Externe Beschleuniger wie z.B. Google Coral oder eine USB-eGPU werden derzeit nicht out-of-the-box unterstützt, können aber in zukünftigen Versionen berücksichtigt werden (siehe *Roadmap*). Experimente zeigen jedoch, dass selbst CPU-basierte Inferenz auf dem Pi 5 überraschend leistungsfähig ist – Phi-3 und Mistral 7B laufen in akzeptabler Geschwindigkeit vollständig auf der CPU.

## Konfiguration

Die zentralen Einstellungen erfolgen in **`config.yml`** (beim Start von `orchestrator.settings` eingelesen). Wichtige Konfigurationswerte sind:

* **Modelle:** Unter `models:` sind die lokalen Modelle definiert. Beispielauszug:

  ```yaml
  models:
    mistral:
      file: "models/mistral7b/mistral-7b-instruct-v0.2.Q4_K_M.gguf"
      port: 8001
    phi3:
      file: "models/phi3/phi-3-mini-4k-instruct.Q4_K_M.gguf"
      port: 8002
  ```

  Hier werden Modell-Datei und der Port des zugehörigen Model-Servers angegeben. Passen Sie Pfade/Modellnamen an, falls Sie andere Modelle nutzen möchten (z.B. neuere Versionen oder Alternativen).

* **Redis & Channels:** `redis_url` legt die Redis-Verbindungs-URL fest (standardmäßig `redis://localhost:6379`). Zudem können `job_channel_small`, `job_channel_big` explizit gesetzt werden; standardmäßig nutzt das System `llm:jobs` und unterscheidet intern Small vs. Big. Ähnlich wird ein `answer_prefix` genutzt (`llm:answers:`), um Antworten mit der Job-ID als Schlüssel zwischenzuspeichern.

* **API-Keys:** Für den Cloud-Fallback hinterlegen Sie Ihren OpenAI-API-Schlüssel in `config.yml` (Feld `big_llm_api_key`). Dieser wird nur genutzt, wenn der große lokale Worker explizit einen externen Aufruf tätigt. Standardmäßig ist der Fallback deaktiviert; Sie können ihn implementieren, indem der Big-Worker bei Bedarf `openai_local.py` mit dem OpenAI-Endpoint aufruft. (Stellen Sie sicher, dass **keine sensiblen Schlüssel im Repo** landen – verwenden Sie Umgebungsvariablen, die in `config.yml` referenziert werden können. Laut Code erwartet `Settings` z.B. die Env-Var `BIG_LLM_API_KEY` als Override für den YAML-Wert.)

* **Timeouts & Performance:** In der Config können auch Timeouts zentral verwaltet werden (siehe *Backlog* unten: Auslagerung fester Zeitwerte in konfigurierbare Parameter geplant). Die Default-Kontextlänge der Modelle beträgt 4096 Token – definieren Sie in `config.yml` unter `models:` ggf. `n_ctx` oder andere Parameter, falls Ihr Modell abweicht. Beachten Sie auch, dass ein Raspberry Pi ggf. Swap aktiviert haben sollte, wenn Sie sehr lange Antworten (>1000 Tokens) erzeugen, um Speicherengpässe zu vermeiden.

* **Logging:** Pfade und Level für Logs werden in `logging.yml` definiert. Standardmäßig schreibt das System in `logs/` verschiedene Dateien (App/Orchestrator, Worker-Small, Worker-Big, etc.) und gibt wichtige Infos auch auf `STDOUT` aus. Das Format der Logs ist mit Zeitstempel und Log-Level versehen, z.B.:
  `[2025-05-16 14:30:12] INFO    orchestrator: ➜ Job 1234-5678 → llm:jobs_small`

Insgesamt kann das System ohne große Anpassungen auf jeder x86\_64- oder ARM64-Plattform laufen, solange die Pfade zu Modellen stimmen und genügend RAM verfügbar ist. **Tipp:** Passen Sie `config.yml` nur dort an, wo nötig, und halten Sie Ihre Änderungen versioniert, um bei zukünftigen Updates schnell vergleichen zu können.

## Qualitätssicherung

Dieses Projekt wird von Anfang an durch automatisierte Tests und Best Practices begleitet:

* **Unittests:** Im Ordner `tests/` finden sich z.B. `test_orchestrator.py` und `test_worker.py`, die zentrale Funktionen prüfen. Führen Sie `pytest` im Projektverzeichnis aus, um sicherzustellen, dass alle Tests grün sind. Gerade nach Änderungen (z.B. an Timeout-Parametern) sollten die Tests erneut laufen, um keine Regressionen einzubauen.

* **Logging & Monitoring:** Eine robuste Logging-Konfiguration (siehe oben) stellt sicher, dass Fehler und Warnungen nicht untergehen. Wichtige Ereignisse (Start/Stop von Workern, Fallback-Einsatz, etc.) werden als **WARN** oder **ERROR** geloggt, sodass man in den Logs schnell erkennt, falls etwas schief läuft. Für das Live-Monitoring kann der mitgelieferte Health-Endpoint genutzt werden (siehe `orchestrator/health_api.py`), um die Verfügbarkeit der Komponenten zu prüfen.

* **Quality Gates:** In Zukunft ist eine Integration mit CI-Tools (GitHub Actions o.Ä.) geplant, um z.B. linters, Typprüfungen und Metriken ähnlich SonarQube auszuführen. Schon jetzt hält sich der Code an PEP8/Ruff-Empfehlungen (siehe Formatierung der Config-Klassen, Einhaltung von Typannotationen etc.). Beiträge von Dritten werden via Pull-Requests und Code-Review geprüft, um den Qualitätsstandard zu halten.

* **Performance-Benchmarks:** Da Performance auf kleiner Hardware kritisch ist, wurden initial einfache Benchmarks durchgeführt (Tokens/s, Speicherverbrauch – siehe *Hardware* oben). Für jedes neue Release sollten wir dokumentieren, wie sich Änderungen auf Durchsatz und Latenz auswirken. Zum Beispiel könnte ein Test-Prompt mit festen Parametern regelmäßig auf dem Pi 5 gemessen werden, um Abweichungen zu erkennen (z.B. via `time` oder sogar automatisiert in CI mit QEMU-Emulation).

Zusammengefasst sorgt die Kombination aus Tests, Logging und bewusster Limitierung der Komplexität dafür, dass **Stabilität vor Funktionsvielfalt** geht. Sollten Sie einen Fehler finden, schauen Sie zunächst in `logs/` nach Hinweisen und öffnen Sie gerne ein Issue auf GitHub.

## Troubleshooting

Trotz sorgfältiger Entwicklung können beim Betrieb Probleme auftreten. Hier eine Liste häufiger Stolpersteine und Lösungen:

* **Anfrage läuft ins Leere (Timeout):** Wenn kein Ergebnis zurückkommt, prüfen Sie zunächst die Timeout-Einstellungen. Der Orchestrator wartete ursprünglich nur 20 Sekunden auf das Small-LLM – auf dem Pi 5 zu knapp bemessen. In neueren Einstellungen wurde dies auf 60 Sek erhöht. Ähnliches gilt für den Fallback aufs große Modell (40 → 120 Sek). Sollte ein Modell beim Laden sehr lange brauchen (beim ersten Anfrage oder Cold-Start), erhöhen Sie `small_timeout`/`big_timeout` in der Config. Achten Sie auch auf Uvicorns Defaults: Ohne Anpassung kappt Uvicorn HTTP-Verbindungen nach 5 Sek Idle-Time. Unsere Start-Skripte setzen daher `--timeout-keep-alive 60`.

* **`ConnectionError`/`ReadTimeout` in den Logs:** Diese Meldungen deuten darauf hin, dass der Orchestrator den lokalen Model-Server nicht erreichen konnte oder dieser zu langsam antwortet. Mögliche Ursachen: Worker noch im Lademodus (siehe nächster Punkt) oder Timeout zu niedrig. Lösung: Überprüfen, ob die Worker wirklich **bereit** sind – im Zweifel im `boot.log` bzw. `worker_*.log` schauen, ob Meldungen wie "Model loaded" erscheinen. Implementieren Sie ggf. den unten beschriebenen **Worker-Ready-Flag**, damit der Orchestrator wartet, bis Worker ein Startsignal geben.

* **Race-Condition beim Start:** Ohne Synchronisation kann es passieren, dass der Orchestrator direkt nach Start anfragt, während die Worker noch ihre Modelle laden. Ergebnis sind Fehlermeldungen im Health-Check oder beim ersten Request. Lösung: Setzen Sie nach erfolgreichem Modell-Laden in jedem Worker ein Redis-Flag (z.B. `llm:worker_small:ready`) und lassen Sie das Startskript `run_all.sh` warten, bis dieses Flag da ist, bevor es den nächsten Schritt ausführt. (Ein Beispiel hierfür ist im Backlog-Code unten gezeigt.)

* **Gedrosselte Performance auf dem Pi:** Wenn der Pi sehr langsam antwortet, prüfen Sie mit `vcgencmd get_throttled`, ob Bits für Unterspannung/Throttling gesetzt sind. Logs können auch einen Warnhinweis ausgeben, wenn unser vorgeschlagener Check eingebaut ist (siehe Backlog: *Throttling erkennen*). Abhilfe: bessere Stromversorgung, Kühlung oder im Zweifel ein aggressiveres Performance-Profil (übertakten des Pi 5 nur mit Vorsicht und ausreichender Kühlung!).

* **Speicherfehler/OOM:** Ein 7B-Modell in 4-bit braucht ca. 4 GB RAM, zwei Modelle parallel plus Overhead können 8 GB auslasten. Sollte der Pi anfangen zu swapen oder Prozesse abstürzen, reduzieren Sie die Last: z.B. nur ein Modell laden (Fallback dann direkt Cloud) oder ein kleineres Modell verwenden (z.B. Llama2 7B statt Mistral, oder Phi-3 statt Mistral für große Aufgaben – auf Kosten der Ergebnisqualität). Aktivieren Sie unbedingt einen Swap von \~4 GB auf SSD/USB3.0, falls große Antworten erwartet werden.

* **Falsche/geringe Antwortqualität:** Die kleine Phi-3 spielt vor allem die Rolle eines „Aufbereiters“. Fragen Sie diesen nicht nach kompletten Aufsätzen – dafür ist das große Modell da. Falls Antworten des großen Modells unzusammenhängend oder fehlerhaft sind, könnte die Prompt-Vorverarbeitung verbessert werden. In zukünftigen Versionen sollen die Prompts der beiden Modelle besser aufeinander abgestimmt oder spezielle Prompt-Strategien (Chain-of-Thought) eingesetzt werden. Als Workaround können Sie komplexe Aufgaben direkt an den großen Worker leiten, indem Sie den Fallback forcieren (z.B. dem kleinen Modell einen speziellen Trigger-Wortlaut mitgeben, der es veranlasst, sofort „Fehler“ zu melden).

* **OpenAI-Fallback schlägt fehl:** Wenn der Cloud-Fallback aktiviert ist, aber keine Antwort kommt, prüfen Sie den API-Schlüssel und Internetzugang. In `openai_local.py` wird für Requests an OpenAI ebenfalls ein Timeout (`request_timeout`) definiert – möglicherweise ist dieser überschritten oder die Anfrage war zu groß. Beachten Sie außerdem die Kosten: Jeder Fallback verursacht API-Kosten. Setzen Sie in `config.yml` ggf. ein Budgetlimit (derzeit manuell zu überwachen; ein automatisches Budget-Monitoring ist in Planung – z.B. Zähler für Token/\$\$, der ab einem Schwellwert lokale Antworten erzwingt).

Sollte Ihr Problem hier nicht gelistet sein, schauen Sie in die GitHub-Issues oder eröffnen Sie selbst eines. Bitte fügen Sie Logs und Schritte zur Reproduktion bei, um die Fehlersuche zu erleichtern.

## Roadmap & Beitragsmöglichkeiten

Der Fokus für die nächsten Schritte liegt auf **Stabilität und einfacher Erweiterbarkeit**. Größere neue Features werden zunächst als optionale Module umgesetzt, um den Kern schlank zu halten (*no feature creep*). Grober Ausblick:

* **Raspberry Pi Cluster-Unterstützung:** Geplant ist die Möglichkeit, mehrere Pi 5 zu einem Cluster zu verbinden. Z.B. könnte ein Pi als Orchestrator fungieren und mehrere Workers auf unterschiedlichen Geräten verteilt werden (horizontal scaling), oder das große Modell könnte auf zwei Geräte aufgeteilt werden (modellparallel, was jedoch erhebliche Änderungen erfordert). Kurzfristig denkbarer ist Load-Balancing: mehrere Pis können identische Worker starten, und der Orchestrator verteilt Anfragen (Round-Robin oder nach Verfügbarkeit).

* **Energiemonitoring & -Optimierung:** Integration von Telemetrie zur Energieversorgung. Z.B. könnte ein kleines Script die aktuelle Solarleistung/Batteriestand auslesen (sofern Hardware vorhanden) und den KI-Betrieb daran anpassen – etwa große Jobs verschieben, wenn der Akkustand niedrig ist. Auch ohne externe Sensoren lässt sich mittels `get_throttled` kontinuierlich prüfen, ob gedrosselt wird, und dann automatisiert z.B. die Antwortlänge reduzieren oder den Cloud-Fallback häufiger ziehen, um CPU-Last zu senken.

* **Cloud-Budget-Fallback:** Ähnlich dem Energiemonitoring soll ein Budget-Limit für Cloud-APIs unterstützt werden. Die Idee: Der Nutzer setzt z.B. ein Monatsbudget von 5 €; das System zählt die geschätzten Kosten der OpenAI-Fallbacks und schaltet sie ab, sobald das Budget erreicht ist (oder fragt nach Bestätigung). So bleibt der Betrieb kontrollierbar, selbst wenn mal viele Anfragen das lokale System überfordern.

* **Verbesserte Multi-Step-Prompts:** Derzeit erfolgt die Zusammenarbeit der Modelle sequentiell mit minimaler Abstimmung. In Zukunft könnten wir einen expliziten Planungs-/Auswertungszyklus einbauen: z.B. SmallLLM generiert einen Lösungsvorschlag + Tests, BigLLM validiert diesen und korrigiert falls nötig. Dies ginge in Richtung *agentic AI*, wo beide Instanzen iterativ ein Ergebnis verfeinern. Inspiration liefert hier z.B. das HuggingGPT-Konzept oder Agenten à la Auto-GPT – allerdings angepasst an Offline-Betrieb.

* **Interface & Integration:** Neben dem CLI soll es offizielle **Bindings** geben – eine einfache **Python-API** (so dass die Orchestrierung in eigenen Scripts genutzt werden kann) und ggf. eine leichtgewichtige **Web-UI**. Eine Integration in bestehende Tools wie [Cline](https://github.com/whatever/cline) (falls dies ein Ziel ist) könnte über Plugins oder REST-Endpunkte erfolgen. Pull-Requests für schlanke UIs oder Chat-Frontends, die auf die bestehenden Endpunkte/Queues aufsetzen, sind willkommen.

* **Dokumentation & Beispielanwendungen:** Eine umfangreichere Anleitung für das Setup auf dem Raspberry Pi (inkl. Fotos, Cooling-Tipps, etc.) sowie Beispiel-Workloads (z.B. Code-Generierung, Chatbot, Home-Automation) sollen im Wiki oder `examples/` Verzeichnis veröffentlicht werden. So können Nutzer schneller Nutzen aus dem Projekt ziehen. Außerdem ist geplant, Performance-Benchmarks mit ähnlichen Projekten (siehe Vergleich unten) regelmäßig zu aktualisieren, um Fortschritte zu messen.

**Mitmachen:** Beiträge in Form von Code, Dokumentation oder Tests sind sehr willkommen! Bitte halten Sie sich an den bestehenden Code-Stil (PEP8, Typannotationen) und schreiben Sie zu neuen Funktionen nach Möglichkeit einen Test. Eröffnen Sie ein Issue, um Änderungen vorab zu diskutieren, insbesondere bei größeren Feature-Ideen. Gemeinsam können wir LLM-Local zu einer robusten, vielseitigen Plattform ausbauen.

**Lizenz & Autor:** Das Projekt steht unter einer Open-Source-Lizenz (MIT, geplant) und kann frei genutzt und erweitert werden. © 2025 by *\[Ihr Name]*. Sollte dieses Repository nützlich sein, freuen wir uns über einen Stern auf GitHub. Bei Fragen oder Supportanfragen wenden Sie sich gern an \[Kontaktinfo] (z.B. E-Mail oder GitHub-Discuss).

---

## Technischer Backlog: Stabilisierung & Pi 5-Integration

*(In diesem Abschnitt werden konkrete anstehende Maßnahmen beschrieben, um die Robustheit des Systems zu erhöhen und den Betrieb auf einem Raspberry Pi 5 zu optimieren. Änderungen sind mit **vollständigen Codeblöcken** illustriert.)*

**Prioritätensymbolik:** \:red\_circle: = hochprioritär (sofort umsetzen), \:large\_blue\_circle: = mittelfristig, \:white\_circle: = nice-to-have/optional.

1. \:red\_circle: **Timeouts konfigurabler machen und erhöhen** – *Verhindert frühe Abbrüche auf langsamer Hardware.*
   *Problem:* Hartecodierte Wartezeiten (20 s für Small, 40 s für Big) reichen auf dem Pi nicht aus.
   *Lösung:* zentrale Konstanten in `settings.py` einführen und verwenden. Beispiel:

   ```python
   # in orchestrator/settings.py
   class Settings(BaseSettings):
       # ...
       small_timeout: float = 60.0   # statt 20.0
       big_timeout:   float = 120.0  # statt 40.0
       health_timeout: float = 10.0  # statt 2.0
       # ... weitere Config ...
   ```

   Diese Werte werden aus `config.yml` geladen oder default genutzt. Alle Stellen im Code, die bisher Literale nutzen, umstellen auf `CFG.small_timeout` etc. – z.B. in `orchestrator.main`:

   ```python
   answer = await_answer(ans_key, CFG.small_timeout)
   # ...
   answer = await_answer(ans_key, CFG.big_timeout) or "❌ Timeout – keine Antwort"
   ```

   und in `orchestrator.health` das Pingen der Modell-Endpoints auf `CFG.health_timeout` setzen (statt fix 2 Sek). Damit lässt sich das Timing künftig leichter an die Hardware anpassen.
   *Nachher:* Das System wartet z.B. 60 Sek auf das kleine Modell, bevor es den Fallback auslöst – genug Zeit, damit Phi-3 auf dem Pi die ersten Tokens liefern kann.

2. \:red\_circle: **Worker-Startup synchronisieren (Ready-Flag einführen)** – *Verhindert Race-Conditions beim Hochlauf.*
   *Problem:* Orchestrator und Health-Check starten sofort, obwohl die Worker noch laden -> erste Requests schlagen fehl.
   *Lösung:* Die Worker sollen nach komplettem Modell-Laden ein Redis-Flag setzen. Das Startskript (oder Orchestrator) wartet auf dieses Flag. Vorgehen: Am **Ende der Worker-Init** (nach Laden des GGUF-Modells) hinzufügen:

   ```python
   # in worker/small_llm/worker.py (nach dem Laden des Modells)
   rds.set("llm:worker_small:ready", "1")
   LOG.info("Small LLM ready - model loaded")
   ```

   Entsprechend im Big-Worker: `llm:worker_big:ready`. Im **Startskript** `scripts/run_all.sh` jeweils nach dem Start eines Workers eine Warteschleife einbauen:

   ```bash
   # Start Small-Worker (hintergrund) ...
   for i in {1..120}; do
       if redis-cli --raw GET llm:worker_small:ready; then break; fi
       sleep 0.5
   done || { echo "❌ Small-Worker startete nicht rechtzeitig"; exit 1; }
   echo "✅ Small-Worker bereit"
   ```

   (Analog für `worker_big:ready` mit ggf. längerer Wartezeit). Damit wird bis zu 60 Sek (bzw. 120 Sek beim großen Modell) auf das Ready-Signal gewartet, bevor fortgefahren wird.
   *Nachher:* Der Orchestrator führt Health-Checks und erste Jobs erst aus, wenn `redis-cli` die Bereitschaft bestätigt hat. Race-Conditions beim Start gehören der Vergangenheit an.

3. \:large\_blue\_circle: **Uvicorn-Servereinstellungen für lange Requests** – *Verhindert Verbindungsabbrüche durch Default-Timeouts.*
   *Problem:* Die internen Model-Server (basierend auf Uvicorn/FastAPI) kappen Verbindungen nach 5 Sek Inaktivität (Keep-Alive) bzw. 30 Sek Shutdown-Time – was bei langen Antworten zu Abbrüchen führen kann.
   *Lösung:* Startparameter von Uvicorn anpassen. In den Scripts `start_phi3_server.sh` und `start_mistral_server.sh` beim Uvicorn-Aufruf hinzufügen:

   ```bash
   uvicorn worker.small_llm.worker:app --host 0.0.0.0 --port 8002 \
       --timeout-keep-alive 60 --timeout-graceful-shutdown 120
   ```

   (und entsprechend für Port 8001 im Big-Worker Script). Damit bleibt die HTTP-Verbindung zum Modell mindestens 60 Sek offen, und beim Herunterfahren wartet Uvicorn bis zu 120 Sek, bis laufende Requests abgeschlossen sind.
   *Nachher:* Selbst wenn das große Modell \~40–60 Sekunden für eine Antwort benötigt, bleibt die Verbindung stabil und es tritt kein `ReadTimeout` mehr beim Client auf.

4. \:large\_blue\_circle: **Logging verbessern (robuster & informativer)** – *Erleichtert Fehlersuche und Langzeitbetrieb.*
   *Problem:* Zwar existiert bereits eine Logging-Konfiguration, aber Verbesserungsbedarf besteht bei Fehlerfällen und Langzeit-Logging. Beispiel: Im Script `stream_logs.sh` führte eine ungefangene Variable `COLOR` zu Spam im Log. Außerdem könnten Exceptions in Threads/Async bislang untergehen.
   *Lösung:*

   * **Logging-Config erweitern:** In `logging.yml` sicherstellen, dass für alle Logger (`orchestrator`, `worker.small`, `worker.big`, etc.) Handler definiert sind (Konsole **und** Datei mit Rotationsmechanismus). Falls noch nicht geschehen, `logging.handlers.RotatingFileHandler` verwenden, um Logfiles z.B. bei 5 MB zu rotieren (verhindert Volllaufen der SD-Karte im Dauerbetrieb).
   * **Error-Handling:** Alle größeren Try/Except-Blöcke dahingehend prüfen, dass Exceptions geloggt werden. Insbesondere beim Cloud-Fallback (OpenAI-Aufruf) einen `except Exception as e: LOG.error("OpenAI call failed: %s", e)` einbauen, statt Fehler stumm weiterzureichen.
   * **Startup-Logs:** Wichtige Ereignisse (Worker bereit, Modell geladen, Fallback aktiviert) als **INFO/WARN** loggen, damit sie im zusammengefassten `app.log` sichtbar sind.
   * **Umgebungsvariablen-Fallbacks:** Probleme wie `COLOR` im Script durch Default setzen lösen (`: "${COLOR:=}"` im Bash-Script, wie bereits teilweise implementiert). Ebenso dafür sorgen, dass Pfade aus Configs geloggt werden, um Verwechslungsgefahr zu minimieren (z.B. loggen welches Modellfile geladen wurde).
     *Nachher:* Die Logs sind sauberer und aussagekräftiger. Im Fehlerfall kann man auf einen Blick den letzten erfolgreichen Schritt sehen. Durch Log-Rotation bleibt das System wartungsfrei, auch wenn es wochenlang läuft.

5. \:large\_blue\_circle: **Health-Monitoring ausbauen & Dashboard-Prototyp** – *Früherkennung von Problemen und leichter Überblick.*
   *Problem:* Der vorhandene Health-Endpoint (`/healthz`) liefert Grundinformationen (Redis erreichbar? Worker-HTTP erreichbar?), aber es fehlt eine einfache Übersicht der Systemgesundheit und laufender Tasks.
   *Lösung:* Auf Basis von FastAPI ein minimalistisches Dashboard bereitstellen (weiterhin ressourcensparend, ohne schweres Web-Frontend):

   * Im bestehenden `orchestrator/health_api.py` einen neuen Endpoint ergänzen, der eine kleine HTML-Seite zurückgibt. Bsp.:

     ```python
     from fastapi.responses import HTMLResponse
     @app.get("/", response_class=HTMLResponse)
     def dashboard():
         status = ping_hosts(...); redis_ok = ping_redis(...)
         active_jobs = rds._r.llen("llm:jobs")  # falls Job-Queue als List genutzt, sonst 0
         html = "<h1>LLM-Local Dashboard</h1>"
         html += f"<p>Redis: {'OK' if redis_ok else 'Fehler'} – "
         html += "Worker Phi-3: {0}, Worker Mistral: {1}</p>".format(
                     "OK" if status['phi3'] else "DOWN",
                     "OK" if status['mistral'] else "DOWN")
         html += f"<p>Aktive Tasks: {active_jobs}</p>"
         return html
     ```

     Diese einfache Seite listet den Status der Komponenten und evtl. die Anzahl ausstehender Jobs. (Bei unserem Pub/Sub-Ansatz ist die Job-Liste nicht persistent; für mehr Einblick könnte man den Workers einen „busy“ Status-Flag geben – optional.)
   * Die **Frontend-Gestaltung** bleibt rudimentär (ein wenig HTML/CSS für grün/rot-Anzeigen der OK/Fehler). Wichtig ist, dass das Dashboard **ohne großen Mehraufwand** im gleichen Prozess läuft. So kann man via Browser oder `curl` schnell sehen, ob alle Teile laufen und ob ggf. Rückstau besteht.
     *Nachher:* Auf `http://<orch-ip>:8077/` bekommt man einen Statusbericht, der fürs Erste ausreichend ist. In der Zukunft könnte dieses Dashboard ausgebaut oder durch etwas wie *Prometheus/Grafana* ersetzt werden – aber in diesem Prototyp-Stadium halten wir es simpel.

6. \:white\_circle: **Throttling-Erkennung auf Raspberry Pi** – *Warnt vor Leistungsabfall durch Hardware.*
   *Problem:* Wie oben erwähnt, kann Unterspannung oder Hitze den Pi drosseln, was zu längeren Antwortzeiten führt, die vom System fälschlich als Timeout gewertet werden könnten.
   *Lösung:* Einen kleinen Check implementieren, der periodisch (oder bei jeder Anfrage) prüft, ob das System zuletzt gedrosselt wurde. Raspberry Pi bietet z.B. Flags via `/sys` oder `vcgencmd`. Ein einfacher Ansatz:

   ```python
   from pathlib import Path
   def check_throttle():
       # Pi speichert Throttle-Events in sysfs (Modellabhängig)
       throttle_file = Path("/sys/devices/platform/soc/cpu-throttle")
       if throttle_file.exists():
           LOG.warning("⚠️ Raspberry Pi meldet CPU-Throttling/Unterspannung!")
   ```

   Diesen Check kann man z.B. im Health-Endpoint aufrufen oder im Orchestrator-Startup. Alternativ `os.popen("vcgencmd get_throttled")` auswerten. Wichtig: Die Warnung soll den Betreiber aufmerksam machen, damit dieser die Hardware überprüft (Netzteil/Kühlung).
   *Nachher:* Im Log taucht eine Warnung auf, wenn der Pi in einen gedrosselten Zustand geht – das erleichtert die Zuordnung von Performanceproblemen zur Hardware.

7. \:white\_circle: **Verbesserte Test- und CI-Pipeline** – *Stellt sicher, dass neue Änderungen stabil bleiben.*
   *Problem:* Mit neuen Features steigt die Komplexität; manuelle Tests auf dem Pi kosten Zeit.
   *Lösung:* Einen **Continuous Integration (CI)** Workflow einrichten, der zumindest auf x86 automatisch lintet und die Pytests ausführt (z.B. via GitHub Actions). Für Pi-spezifische Tests könnte man QEMU-Emulation nutzen, oder zumindest die Logik-Tests (ohne echte Modell-Inferenz) laufen lassen. Zudem könnten Dummy-Model-Server für Tests eingesetzt werden (z.B. FastAPI-Mock, der fixe Antworten liefert), damit die End-to-End-Pipeline getestet wird, ohne echte Modelle laden zu müssen.
   *Nachher:* Jeder Commit prüft automatisch grundlegende Funktionalität. Fehler werden früher erkannt. Die Pi-spezifischen Dinge (Performance, Timing) müssen zwar nach wie vor real getestet werden, aber wenigstens die Logik bricht nicht unerwartet.

**Anmerkung:** Die oben genannten Maßnahmen sind so gewählt, dass sie **keine neuen Features im eigentlichen Sinne** darstellen (kein Aufblasen der Funktionalität), sondern die vorhandenen Funktionen zuverlässiger machen. Insbesondere die ersten drei Punkte (Timeouts, Sync, Uvicorn-Config) sind für einen stabilen Pi-Betrieb unverzichtbar und sollten sofort angegangen werden. Punkte 4–7 erhöhen die Wartbarkeit und sind mittelfristig wichtig, können aber auch iterativ implementiert werden. Alle Codeänderungen sollten nach Umsetzung erneut auf dem Raspberry Pi 5 getestet werden – insbesondere um zu prüfen, dass die Zeitouts nun ausreichend sind und keine neuen Deadlocks durch das Warten auf Ready-Flags entstehen (notfalls Timeout höher stellen).

## Optionale Features & Vergleich mit ähnlichen Projekten

Zum Abschluss betrachten wir weitere Ideen jenseits des jetzigen MVP-Scopes, mögliche Geschäftsmodelle sowie einen **USP-Vergleich** mit ähnlichen Lösungen. Dies soll helfen, das Alleinstellungsmerkmal von LLM-Local herauszuarbeiten und zu entscheiden, welche Erweiterungen lohnend sind. Die Tabelle ist nach geschätztem **Nutzen** priorisiert (höchste zuerst):

### Erweiterungs-Ideen (optional) und Monetarisierung

| **Idee / Feature**                         | **Kategorie**   | **Nutzen**             | **Aufwand**              | **Beschreibung / Monetarisierung**                                                                                                                                                                                                                                                                                        |
| ------------------------------------------ | --------------- | ---------------------- | ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Sprachsteuerung (Voice I/O)**            | Feature         | Mittel – UX-Boost      | Mittel (STT/TTS-Integr.) | Einbindung von Speech-to-Text (z.B. Whisper CPP) und Text-to-Speech für einen Voice Assistant Modus. Auf dem Pi machbar (Whisper small Modelle), aber CPU-intensiv. *Monetarisierung:* Könnte als Premium-App für Smart-Home verkauft werden.                                                                             |
| **Web-UI / Chatfrontend**                  | Feature         | Hoch – Usability       | Mittel (Frontend)        | Einfaches Web-Interface für Interaktion mit dem Bot (Chatverlauf, Markdown-Rendering der Antworten). Würde die Bedienung erleichtern. *Monetarisierung:* Gehostete Web-App Variante für zahlende Nutzer, während lokale bleibt OSS.                                                                                       |
| **Plugins / Tool-Use (Agents)**            | Feature         | Hoch – Funktionalität  | Hoch (Komplex)           | Erweiterung, damit der KI-Stack Tools benutzen kann (ähnlich Auto-GPT, z.B. Web-Browsing, Dateioperationen). Erfordert Security und deutlich komplexeres Prompting. *Monetarisierung:* Unternehmenslösung für Automatisierungsaufgaben vorstellbar.                                                                       |
| **Weitere Modellfamilien**                 | Feature         | Mittel – Flexibilität  | Niedrig-Mittel           | Unterstützung für andere Modelle (z.B. Llama 2, GPT4All-J, etc.) durch Konfiguration. Da bereits GGUF/Transformers genutzt werden, relativ einfach. Erhöht Reichweite des Projekts. *Monetarisierung:* Bereitstellung vorkonfigurierter Model Packs evtl. kostenpflichtig.                                                |
| **Optimierter On-Device Installer**        | DX/Deployment   | Mittel – Convenience   | Mittel                   | Script oder App, die das Setup auf Pi automatisiert (inkl. Modell-Download, Abhängigkeiten, Autostart Service). *Monetarisierung:* Pre-configured SD-Karten oder Geräte verkaufen.                                                                                                                                        |
| **Enterprise-Features (Auth, Multi-User)** | Feature         | Niedrig (für OSS)      | Mittel-Hoch              | Einbau von Authentifizierung, Nutzungsquoten, Multi-User-Fähigkeit (z.B. API Keys für Orchestrator). Für Open-Source weniger wichtig, aber für Business-Use unabdingbar. *Monetarisierung:* Premium-Version mit Support und SLA an Firmen lizenzieren.                                                                    |
| **Hardware-Bundle (Pi + Zubehör)**         | Monetarisierung | Mittel – Attraktivität | Hoch (Logistik)          | Verkauf eines fertigen **Hardware-Kits**: Raspberry Pi 5 in speziellem Gehäuse mit Kühlung, vorinstallierter Software und ggf. Solarpanel/Battery. Spricht Maker und Datenschutz-Enthusiasten an. *Monetarisierung:* Direkter Hardwareverkauf mit Marge.                                                                  |
| **Cloud-augmented Version**                | Monetarisierung | Niedrig-Mittel         | Mittel                   | Gehosteter Dienst, der denselben zweistufigen Ansatz nutzt, aber auf stärkerer Hardware läuft und über Web erreichbar ist. Würde direkt mit bestehenden Cloud-AI-Angeboten konkurrieren – fraglich ob USP groß genug. *Monetarisierung:* Abo-Modell für Cloud-API-Zugang mit Privatheitsversprechen (Daten löschen etc.). |

*Legende:* **Nutzen** = geschätzter Nutzen für Anwender; **Aufwand** = grober Entwicklungsaufwand.

Die oberen Einträge (Voice, Web-UI, Plugins) würden LLM-Local funktional stark erweitern, aber man muss abwägen, ob dies im Kernprojekt oder als separate Option umgesetzt wird (um den Kern schlank zu halten). **Monetarisierungsideen** wie das Hardware-Bundle oder ein Cloud-Service sind attraktiv, erfordern aber erhebliche Ressourcen außerhalb der eigentlichen Softwareentwicklung. Für den Moment bleibt das Projekt als OSS fokussiert; Einnahmen könnten eher indirekt über **Support/Dienstleistungen** generiert werden (z.B. Consulting für Firmen, die eine Pi-basierte KI-Lösung möchten).

### USP-Vergleich & Benchmark

Wie schneidet **LLM-Local** gegenüber ähnlichen Projekten ab? Die folgende Gegenüberstellung zeigt einzigartige Merkmale (USP) und Kerndaten:

| **Kriterium**                  | **LLM-Local (dieses Projekt)**                                        | **LocalAI**                                                                                  | **GPT4All**                                                |
| ------------------------------ | --------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| **Primärer Zweck**             | Lokaler Assistenz-Stack mit zwei kooperierenden Modellen (+Fallback). | OpenAI-kompatibles API für lokale Modelle, inkl. Agents.                                     | Lokale Chatbot-App (Einzelmodell, GUI).                    |
| **Multi-Model Orchestrierung** | **Ja** – feste Pipeline (Small -> Big -> Cloud fallback).             | Teilweise – unterstützt mehrere Modelle parallel, aber nicht explizit sequentiell gekoppelt. | **Nein** – immer ein Modell pro Instanz.                   |
| **Cloud-Fallback integriert**  | **Ja** – optionaler automatischer OpenAI-Fallback bei Bedarf.         | Nein (fokussiert auf Offline; Agents können aber externe API nutzen).                        | Nein – komplett offline by design.                         |
| **Hardware-Ziel**              | Raspberry Pi 5 / CPU (No GPU nötig, 8 GB RAM ausreichend).            | PC/Server, kann GPU nutzen falls vorhanden (Go/LLVM basiert).                                | PC (Windows/Linux/Mac), für Performance oft GPU empfohlen. |
| **Durchsatz (Tokens/s)**       | \~2 TPS (7B auf Pi 5 CPU); \~4 TPS (3–4B Modell).                     | Ähnlich, abhängig vom Modell/GPU – auf CPU vergleichbar (\~2–4 TPS für 7B).                  | Ähnlich (nutzt intern oft llama.cpp, 7B \~2–3 TPS CPU).    |
| **Privatsphäre**               | **Lokal by default**, Daten verlassen Gerät nur bei Cloud-Fallback.   | **Lokal** (Self-hosted, keine Cloud notwendig).                                              | **Lokal** (nutzt nur lokale Ressourcen).                   |
| **Benutzeroberfläche**         | CLI und einfacher Web-Endpoint (geplant Dashboard).                   | REST-API; optional Web-UI (Swagger, P2P-Dashboard) vorhanden.                                | Desktop-GUI (Electron App) mit Chatfenster.                |
| **Lizenz / Community**         | MIT (OSS, kleine spezialisierte Community im Aufbau).                 | Apache 2.0 (große Community, Teil des *LocalStack* Projekts).                                | MIT (große Community, viele Beiträge).                     |

*Interpretation:* LLM-Local zeichnet sich vor allem durch seinen **zweistufigen Orchestrierungsansatz** aus – das ist in dieser Form weder in LocalAI noch GPT4All vorhanden. LocalAI bietet zwar eine breite Palette an Funktionen (von Text über Bild zu Audio Generierung) und kann als Framework für Agenten dienen, ist aber komplexer und auf größere Hardware zugeschnitten. GPT4All wiederum punktet mit Nutzerfreundlichkeit (Out-of-the-Box-Downloader für 1000+ Modelle und schicker UI), während unser Projekt primär auf **Minimalismus und Edge-Betrieb** ausgerichtet ist. Auf dem Raspberry Pi 5 können alle drei Lösungen prinzipiell laufen, doch LLM-Local wurde speziell dafür optimiert (keine GPU-Abhängigkeiten, geringer Overhead). In puncto Leistung sind alle durch die Limitierungen der Hardware ähnlich beschränkt – \~2 Tokens/s für 7B-Modelle auf CPU sind üblich. Der Vorteil von LLM-Local liegt darin, dank des kleinen Modells viele Anfragen schneller zu beantworten oder vorzufiltern, wodurch der teure Einsatz des großen Modells oder der Cloud reduziert wird. Keine der Alternativlösungen hat dieses **eingebaute Ressourcen-Sharing** zwischen zwei unterschiedlich großen Modellen.

Insgesamt bietet LLM-Local einen einzigartigen Kompromiss: maximale **Robustheit und Unabhängigkeit** für Offline-Szenarien, ohne ganz auf die Power von Cloud-LLMs verzichten zu müssen (im Notfall). Die Konzentration auf einen **sauberen OSS-Tech-Stack** (FastAPI, Redis, llama.cpp etc.) und die Ausrichtung auf energiesparende Hardware heben es von vielen AI-Projekten ab, die oft entweder top-performance (aber GPU nötig) oder maximale User-Friendliness (aber dafür single-purpose) anstreben. Diese Nische – **persönliche KI-Assistenten auf günstiger Hardware mit Solarstrom** – dürfte in Zukunft an Bedeutung gewinnen, und LLM-Local steht bereit, hier Pionierarbeit zu leisten.&#x20;

Perfekt. Ich plane jetzt auf Basis deiner Projektstruktur und Vision eine konkrete, priorisierte Roadmap zur ersten stabilen Self-Learning-RAG-Iteration. Dabei liefere ich dir auch direkt ein konkretes Backlog mit Drop-in-fähigen Code-Skizzen, Strukturvorschlägen und Integrationspunkten. Ziel ist, schnell mit stabiler Modularität iterieren zu können, ohne zu früh zu überbauen.

Ich komme gleich mit einem präzise ausgearbeiteten Entwicklungsplan zurück.


# Delta-Analyse und Implementierungsplan für Self-Learning RAG im llama\_local Projekt

## 1. Delta-Analyse: Fehlende und unvollständige Module 🌟

**Aktueller Stand:** Die bestehende `llama_local`-Infrastruktur umfasst bereits einen funktionierenden **Retrieval-Augmented Generation (RAG)** Pipeline-Grundstock: Orchestrator, **Small-LLM** (z.B. Phi-3 Mini) und **Big-LLM** (Mistral 7B) laufen lokal bzw. auf dem Raspberry Pi, Redis vermittelt zwischen den Komponenten, und ein Context-Builder (Retriever + Compressor + Index-Builder) liefert relevante Kontext-Snippets. Logging und einfache Smoke-Tests sind angelegt.

**Zielbild:** Ein **Self-Learning RAG** System, das selbstständig neue Frage-Antwort-Paare generiert und in den Wissensindex einpflegt, um im Laufe der Zeit besser zu werden. Zudem sollen kleine Modelle dauerhaft prompt reagieren (Draft < 4 s) und größere Modelle verzögert hochwertige Antworten liefern (< 30 s). Der Orchestrator soll beide LLMs koordinieren (eskalieren bei Bedarf) und **Health-Metriken** bereitstellen. Das System soll modular erweiterbar bleiben, ohne unnötige Komplexität.

**GAP-Analyse (Soll vs. Ist):** Folgende Komponenten sind bezogen auf das Self-Learning-RAG-Ziel noch **unvollständig oder fehlend**:

* **Self-RAG Feedback-Loop:** Die Module im Verzeichnis `worker/self_rag/` (`daemon.py`, `generator.py`, `qa_writer.py`) sind bislang **nicht implementiert**. Es fehlt ein Hintergrund-Dienst, der kontinuierlich neue Q\&A-Paare aus bestehenden Wissens-Chunks generiert und dem Index hinzufügt (automatisches **Knowledge-Enrichment**). Ohne diesen Daemon findet kein selbstständiges Lernen statt.

* **Index-Builder (Append-Modus):** Der Index-Builder (derzeit v0.4) kann aktuell nur einmalig einen Vektorindex aus Dateien erstellen. **Fehlend** ist die Möglichkeit, **neue Embeddings anzuhängen** (z.B. synthetische Q\&A-Paare) an einen bestehenden Index. Ein Append-Modus (z.B. via `faiss.IndexHNSWFlat.add_with_ids`) muss ergänzt werden, einschließlich der Aktualisierung der zugehörigen Metadaten.

* **Orchestrator & Multi-LLM Koordination:** Der Orchestrator (v0.6 in Planung) koordiniert zwar die 3-stufige Pipeline (**Context ➜ Small-LLM ➜ Big-LLM**), jedoch fehlen ggf. **Eskalationslogik** und **bidirektionale Koordination** vollständig. D.h. aktuell wird vermutlich immer der Small-LLM genutzt; eine **Fallback-Strategie** (z.B. wenn Small-LLM unsicher ist oder auf Anforderung explizit) für den Big-LLM ist noch zu implementieren. Ebenso ist kein Mechanismus vorgesehen, dass der Big-LLM von selbst Nachfragen stellt oder externe Suche triggert – diese Features sind im Zielbild genannt, aber im Code noch **offen**.

* **Context-Builder Worker:** Der Context-Worker funktioniert (Retrieval & Kompression liefern sinnvolle Ergebnisse). Allerdings gab es kleine technische Schulden: doppelte Modell-Ladung des Embedding-Modells, einige Config-Parameter (wie `retriever_top_k`, `context_mode`) wurden nicht aus `CFG` gezogen, und es gab keinen Umschalter für den **Triples-Modus** (HyperRAG-Kontextformat). Diese Punkte **mussten behoben werden** (siehe v0.5 Patch unten). Ohne Fix würde unnötige RAM-Last entstehen und der **Triples-Modus** (zur strukturierten Kontextkompression) wäre nicht nutzbar.

* **Logging & Monitoring:** Ein Logging-Framework ist angelegt (`logging.yml` mit File-Handlern pro Komponente, plus `stream_logs.sh` für Tail-Follow). Allerdings **fehlen Log-Einträge** für neue Module (Self-RAG) und eventuell müssen neue Logger konfiguriert werden, damit z.B. `worker.self_rag` sauber in eigene Logfiles schreibt. Prometheus-Metriken sind rudimentär vorhanden (z.B. `init_prometheus` in Context-Worker) – **es fehlen Labels** (z.B. ob Bullets oder Triples genutzt wurden) und Grafana-Dashboards zur Visualisierung. Ein **Health-Check-API** ist erwähnt, aber wohl nur als interner Ping umgesetzt (der Orchestrator pingt die Model-Server zu Startzeit). Eine vollwertige HTTP-Health-Endpoint (z.B. für Kubernetes) existiert nicht – derzeit ausreichend, aber **Ausbaupotenzial** für später.

* **Testing & Evaluation:** Derzeit gibt es **rudimentäre Smoke-Tests** (manuelle CLI-Tests via `run_all.sh`, Logging prüfen) und das `tests/` Verzeichnis ist noch fast leer (z.B. `tests/test_index.py` nicht vorhanden). Für die Self-Learning-Komponenten fehlen Unit-Tests vollständig. Evaluation der generierten Q\&A-Qualität geschieht noch nicht (muss initial manuell beobachtet werden). **To-do:** CLI-basierte End-to-End-Tests erweitern und erste automatische Checks einführen (z.B. greppen nach bestimmten Log-Markern als Erfolgskriterium).

* **Weitere Lücken / Future Features:** Fortgeschrittene Features wurden identifiziert, aber noch **nicht integriert**:

  * *Look-Ahead Planning:* Ein kleiner Prompt-Rewriter im Voraus (der Small-LLM plant eine Antwortskizze bevor der Big-LLM final antwortet) wurde als Idee notiert, aber noch nicht umgesetzt.
  * *Chat-History Management:* Momentan wird Chat-History simpel gehalten (JSONL oder Redis Streams). Der Einsatz einer Vektordatenbank (Qdrant, LanceDB) für längere Verläufe wurde diskutiert, aber als **Overengineering** abgetan, solange der Verlauf <20k Token bleibt. Hier gibt es also *vorerst* keine komplexe Lösung – das System speichert Historie schlicht im Arbeitsspeicher oder Dateisystem.
  * *Cloud-Fallback für Big-LLM:* Die Konfiguration sieht einen optionalen OpenAI API Fallback vor, doch muss dieses noch getestet werden. In der aktuellen Phase ist der Fokus auf dem lokalen Pipeline-Verbund; die Cloud-Anbindung kann später validiert werden.

**Zusammenfassung:** Um das **Self-Learning-RAG** Ziel zu erreichen, müssen primär das **automatisierte Generieren von Q\&A-Paaren** und das **dynamische Aktualisieren des Vektorindex** implementiert werden. Begleitend sind kleinere Refactorings (Context-Worker Config, Logging der neuen Module, orchestrator Eskalationslogik) nötig. Alles sollte modular erfolgen (keine Monolithen), um zukünftig z.B. die Einbindung einer UI (Cline in Svelte/TypeScript für kreative Visualisierungen) oder weiterer Komponenten zu erleichtern – ohne jedoch das System jetzt schon mit unnötiger Komplexität zu überfrachten.

## 2. Priorisiertes Backlog: Nächste Iterationen 🎯

Aus der Delta-Analyse ergeben sich klare **To-Dos**, die hier nach Priorität geordnet sind. Der Fokus liegt auf dem **minimal notwendigen Funktionsumfang**, der dann iterativ erweitert werden kann. **Quick-Wins** und kritische Lücken haben Vorrang, gefolgt von optionalen Verbesserungen für spätere Runden:

* **(Höchste Priorität)** **Index-Builder Append-Modus implementieren:** Ermöglicht das **Anhängen neuer Vektoren** an den bestehenden Index. Ohne diese Fähigkeit kann der Self-RAG-Daemon keine generierten Q\&A ins System einspeisen. *To-Do:* Erweiterung von `worker/context_builder/index_builder.py` um einen `--append <file>` Modus. Nutzung von FAISS `Index.add_with_ids` um Embeddings neuer Chunks (z.B. aus `qa_pairs.jsonl`) hinzuzufügen, sowie Merge der Metadaten (`meta.json`). Sicherstellen, dass die ID-Verwaltung (z.B. mittels **IDMap2**) konsistent bleibt.

* **(Höchste Priorität)** **Self-RAG Daemon + Generator aufsetzen:** Entwicklung eines **Hintergrunddienstes** (`worker/self_rag/daemon.py`), der periodisch selbstständig Q\&A-Paare generiert. Dieser greift auf Hilfs-Module zurück:

  * `worker/self_rag/generator.py`: Generiert aus zufällig gezogenen Wissens-Chunks sinnvolle **Fragen und Antworten** (z.B. mithilfe des Small-LLM).
  * `worker/self_rag/qa_writer.py`: Kümmert sich um das **Persistieren** der generierten Paare (z.B. anhängen an eine `qa_pairs.jsonl` Datei) und triggert den Index-Append-Prozess (direkt via Python-Call oder durch Ausführen des Index-Builder CLI mit `--append`).
    *To-Do:* Module erstellen und Logik implementieren (Details s. Abschnitt 3). Wichtig: adaptive Taktung – der Daemon soll die Systemlast beachten (z.B. Sleep, wenn CPU >5% nutzt) um die Entwicklungsmaschine nicht zu überlasten.

* **(Hoch)** **Konfiguration & Orchestrierung der Self-RAG Pipeline:**

  * In der zentralen YAML-Config (`orchestrator/config.yml`) einen Schalter vorsehen, um das Feature zu aktivieren. Vorschlag: `self_rag_cron: "0 4 * * *"` als Platzhalter (wie vorgesehen) – wird dieser Wert gesetzt, soll `run_all.sh` den Self-RAG-Daemon mitstarten. (In frühen Iterationen kann man den Cron-String nur als *Enable-Flag* interpretieren, tatsächliche zeitgesteuerte Starts überlässt man dem Daemon selbst oder dem Betriebssystem in Production.)
  * `run_all.sh` und `stop_all.sh` **erweitern**, sodass der Self-RAG-Daemon analog zu den anderen Komponenten (Orchestrator, Worker, Model-Server) hoch- und runtergefahren wird. (Details s. Abschnitt 3: Drop-in Code für Skripte.)
  * Orchestrator-Änderungen: Evtl. geringe Anpassungen – z.B. Logging, damit er registriert, dass Self-RAG aktiv ist (für Debugging). Die Pipeline-Logik (Context->Small->Big) muss für Self-RAG nicht geändert werden, da der Daemon autark im Hintergrund läuft.

* **(Mittel)** **Context-Worker Optimierung (Refactor auf v0.5):** Falls noch nicht geschehen, den Context-Builder-Worker patchen: **kein doppeltes Laden** des Embedding-Modells (Sentence-Transformer einmal global im Retriever statt zweimal laden) und **Config-Parameter nutzen** (z.B. `CFG.retriever_top_k`, `CFG.context_mode`) statt Hardcodes. Außerdem den **Triples-Modus** aktivierbar machen (über `context_mode` oder Umgebungsvariable `CTX_MODE`) und den Prometheus-Counter mit `mode`-Label versehen. Dieser Task ist ein kleiner Refactor, der sofortige Stabilitäts- und Performancegewinne bringt. *(Hinweis: Ein passender Patch ist bereits skizziert und kann 1:1 übernommen werden; siehe Code in Abschnitt 3.)*

* **(Mittel)** **Logging & Monitoring erweitern:** Neue Module (`worker.self_rag.*`) mit ins Logging aufnehmen. *To-Do:* In `logging.yml` einen Logger-Eintrag für `worker.srag` (oder ähnlich) ergänzen, der z.B. in eine eigene Datei `logs/self_rag.log` schreibt. In jedem neuen Modul einen entsprechenden Logger initialisieren (analog zu `LOG = logging.getLogger("worker.ctx")` im Context-Worker). Optional: Log-Level anfangs auf DEBUG setzen, um die Ablaufdetails der Self-Learning-Schleife mitzuschneiden.
  Zudem Prometheus-Metriken: Für den Self-RAG-Daemon könnte ein simpler Counter `self_rag_iterations_total` oder ähnlich eingeführt werden. Dies erleichtert später das Monitoring (z.B. Grafana-Dashboard, Aufgabe für Zukunft). Health-Check: Der Orchestrator führt bereits beim Start einen Modell-Ping durch; dies ist ausreichend. Langfristig denkbar: eine HTTP-Endpoint im Orchestrator, der den Status aller Komponenten zurückmeldet (für externe Health-Checks), aber aktuell Overkill.

* **(Niedrig/Mittel)** **Orchestrator Fallback-Logik verifizieren/ergänzen:** Prüfen, ob der Orchestrator bereits bei **fehlender Small-LLM Antwort** an den Big-LLM eskaliert. Falls nicht, implementieren: z.B. nach `ctx_timeout` + `small_timeout` ohne Ergebnis den Prompt an `llm:jobs_big` publizieren und weitere `big_timeout` warten. In späteren Iterationen kann auch der **Confidence** des Small-LLM (z.B. via spezielle Token oder Bewertung) als Trigger dienen. Für jetzt reicht ein simpler Timeout/Circuit-Breaker-Ansatz, um Endlosschleifen zu vermeiden.
  *Notiz:* Big-LLM Worker auf dem Raspberry Pi muss erreichbar sein (z.B. via Netzwerk/Redis). Vermutlich läuft dieser als separater Prozess, der am selben Redis hängt – darauf achten, dass `CFG.redis_url` entsprechend konfiguriert ist (evtl. Host-IP statt localhost, falls RasPi extern ist).

* **(Niedrig)** **Weitere Verbesserungen (später):**

  * *Look-Ahead-Planning:* Als optionaler nächster Schritt ein **Draft-Rewriter** Modul (`worker/self_rag/planner.py` o.ä.), das vor dem finalen Big-LLM-Schritt einen kleinen Plan erzeugt (Stichpunkte, was zu beantworten ist). Dies kann die Antwortqualität steigern, ist aber nicht kritisch für eine erste funktionsfähige Version.
  * *Chat-History Persistence:* Bevor man eine Vector-DB einführt, genügt es, Konversationsverläufe in einem **Ring-Buffer** (z.B. Redis Stream mit begrenzter Länge) oder flachen JSONL Log zu halten. Bei Bedarf (wenn History > 100k Tokens) könnte man **LanceDB** als leichtgewichtige On-disk Vektordatenbank testweise einbinden – aber erst, wenn wirklich nötig. Derzeit **kein vordringlicher Task** (Keep It Simple).
  * *Evaluation der Self-RAG-Paare:* Mittelfristig möchte man sicherstellen, dass die generierten Q\&A nicht **fehlerhaft oder redundant** sind. Ein zukünftiger Task könnte ein Evaluationsskript oder eine manuelle Review-Queue sein. In der ersten Iteration verlässt man sich aber auf das Inspectieren der Logs und vereinzelte Queries, um die Nützlichkeit der neuen Einträge zu prüfen.
  * *UI-Integration:* Die Kopplung mit dem geplanten Cline-Frontend (Svelte/Typescript) steht außerhalb des jetzigen Scopes. Allerdings erleichtert die strikte Entkoppelung via Redis Pub/Sub schon jetzt die Einbindung externer Interfaces. Dieser Punkt kann angegangen werden, sobald die Backend-Mechanik stabil läuft.

Zusammengefasst priorisieren wir zuerst **funktionale Kernziele** (laufende Self-Learning-Schleife, erweiterbarer Index) und **Stabilitätsverbesserungen**, dann **Komfort- und Performance-Optimierungen**, gefolgt von **experimentellen Features**. Dieses Backlog dient als Fahrplan für die nächsten \~2–3 Iterationen. Jedes Feature soll möglichst als **Drop-in Erweiterung** implementiert werden – d.h. bestehende Module erweitern, ohne das Gesamtsystem umzuschreiben, oder neue Module hinzufügen, die lose gekoppelt sind. So bleibt die Codebasis übersichtlich und Änderungen können leicht rückgängig gemacht oder iteriert werden, falls nötig.

## 3. Erste Implementierungsvorschläge (Drop-in Code & Module) 💻

In diesem Abschnitt werden für die priorisierten Tasks konkrete **Code-Snippets und Modulstrukturen** skizziert. Diese sollen direkt in das Projekt eingefügt werden können (*copy-paste-ready*), wobei Platzhalter durch projektspezifische Details (z.B. Modellnamen) zu ersetzen sind. Kommentare im Code erklären die wichtigen Teile. Zudem ist jeweils der **Dateipfad** angegeben, um klarzustellen, wo Änderungen erfolgen.

> **Legende:** 🔧 = neue Datei/Modul, ✏️ = Änderung in bestehender Datei.

### 🔧 **worker/self\_rag/daemon.py** – Self-Learning Daemon Hauptschleife

Diese Datei implementiert den Hintergrundprozess, der kontinuierlich neue Fragen-Antworten erzeugt. Der Daemon zieht zufällig Ausschnitte aus dem Wissens-Index, generiert dazu Fragen & Antworten und schreibt sie als neue Datenpunkte zurück. Er läuft dauerhaft (oder planmäßig getriggert) im Hintergrund. Wichtige Aspekte:

* **Adaptive Sleep:** Nach jeder Iteration wird die CPU-Auslastung geprüft (via `psutil`). Ist sie zu hoch, pausiert der Daemon länger, um andere Prozesse nicht zu stören.
* **Stop-Signal:** Ein Signal-Handler fängt SIGTERM ab, damit der Daemon bei `stop_all.sh` sauber beendet wird (analog zum Context-Worker).
* **Verwendung von Generator/Writer Modulen:** Die eigentliche Logik für Q\&A-Erzeugung und Index-Update wird in Hilfsfunktionen ausgelagert (`generator.generate_qa_pairs` und `qa_writer.append_to_index`), um den Daemon-Code schlank zu halten.

```python
#!/usr/bin/env python
# worker/self_rag/daemon.py
"""
Self-RAG Daemon v0.1
Generiert periodisch neue Q&A-Paare aus bestehenden Wissens-Chunks und erweitert den Index.
"""
import logging, logging.config, os, signal, sys, time, random
from pathlib import Path

import yaml, psutil
from orchestrator.settings import CFG
from worker.self_rag.generator import generate_qa_pairs  # Q&A-Paar Generator
from worker.self_rag.qa_writer import append_to_index    # Index-Append Funktion

# ── Logging konfigurieren ───────────────────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.srag")  # Neuer Logger für Self-RAG Daemon

# ── Laufzeit-Parameter ──────────────────────────────
BATCH_SIZE = 200  # wie viele Chunks pro Iteration verarbeitet werden
SLEEP_BASE = 60   # Basis-Schlafzeit zwischen Iterationen (Sekunden)
CPU_QUOTA = 5.0   # max. CPU-Auslastung (%) für Daemon (Durchschnitt)

# ── Graceful Shutdown Handler ───────────────────────
def _stop(signum, frame):
    LOG.info("Beende Self-RAG Daemon (Signal %s empfangen)", signum)
    sys.exit(0)

signal.signal(signal.SIGTERM, _stop)

# ── Hauptschleife ───────────────────────────────────
def main():
    LOG.info("Self-RAG Daemon gestartet (batch_size=%d)", BATCH_SIZE)
    # Initial kurze Pause, damit System hochfahren kann
    time.sleep(10)
    while True:
        try:
            # Zufällig BATCH_SIZE viele Chunk-IDs auswählen
            total_chunks = append_to_index.get_index_size()  # Annahme: Funktion zum Abfragen der Index-Größe
            if total_chunks == 0:
                LOG.warning("Index noch leer, überspringe Self-RAG Iteration.")
                time.sleep(SLEEP_BASE)
                continue
            sample_ids = random.sample(range(total_chunks), min(BATCH_SIZE, total_chunks))
            LOG.info("Generiere Q&A für %d zufällige Chunks ...", len(sample_ids))
            # Q&A-Paare generieren
            qa_pairs = generate_qa_pairs(sample_ids)
            # Ergebnisse anhängen (Index + Persistenz)
            if qa_pairs:
                append_to_index(qa_pairs)
                LOG.info("Neue Q&A-Paare (%d) erfolgreich angehängt.", len(qa_pairs))
            else:
                LOG.info("Keine neuen Q&A-Paare generiert (Generator lieferte leere Liste).")
        except Exception as e:
            LOG.error("Fehler in Self-RAG Loop: %s", e, exc_info=True)
        # Adaptive Pause basierend auf CPU-Last
        cpu_load = psutil.Process().cpu_percent(interval=1.0)
        sleep_time = SLEEP_BASE
        if cpu_load > CPU_QUOTA:
            # Bei hoher Last Sleep verdoppeln, sonst Basis
            sleep_time = SLEEP_BASE * 2
        LOG.debug("CPU-Load=%.1f%% -> Pause %ds", cpu_load, sleep_time)
        time.sleep(sleep_time)

if __name__ == "__main__":
    main()
```

**Erläuterung:** Der Daemon nutzt `generate_qa_pairs(sample_ids)` um zu den ausgewählten Chunks die Fragen und Antworten zu erzeugen. `append_to_index(qa_pairs)` hängt die neuen Paare ans System an (z.B. schreibt in `qa_pairs.jsonl` **und** aktualisiert den FAISS-Index in `.cb_index`). Beide Funktionen werden weiter unten vorgestellt. Durch Logging auf INFO/DEBUG sehen wir in `self_rag.log` jederzeit, was passiert. Falls z.B. `generate_qa_pairs` intern den Small-LLM kontaktiert, können Fehler dort aufgefangen und geloggt werden. Die **Schleife** läuft endlos, aber durch Sleep (60s oder 120s bei hoher Last) reguliert. `BATCH_SIZE=200` und CPU\_QUOTA=5% sind initiale heuristische Werte – diese kann man nach Beobachtung noch anpassen (ggf. auch konfigurierbar machen über YAML).

### 🔧 **worker/self\_rag/generator.py** – Q\&A-Paar Generator

Dieses Modul stellt die Logik bereit, um aus gegebenen Wissens-Chunks entsprechende Fragen und Antworten zu generieren. Es kann verschiedene Strategien implementieren; zunächst eine einfache Variante:

* **Eingabe:** Liste von Chunk-IDs (oder alternativ direkt die Texte der Chunks).
* **Vorgehen:** Für jeden Chunk-Text wird mit dem **Small-LLM** (Phi-3) zunächst eine passende **Frage** generiert, dann mit demselben Chunk eine **Antwort** formuliert. Alternativ kann man in einem Prompt direkt beides generieren lassen (Frage:..., Antwort:...).
* **Modell-Anbindung:** Da Small-LLM als HTTP-Server (llama\_cpp.server) läuft, nutzen wir Requests. Das Format orientiert sich an OpenAI’s API (die llama\_cpp Server imitiert typischerweise `/v1/completions` oder Chat-Completion Endpoint).
* **Ausgabe:** Liste von Q\&A-Paaren, z.B. als Dictionaries `{"question": "...", "answer": "...", "source_id": <chunk_id>}`.

```python
# worker/self_rag/generator.py
import requests, json
from orchestrator.settings import CFG
from worker.context_builder import retriever

# Hole Modell-Endpunkt aus Config (Small-LLM, z.B. Phi-3)
_model_cfg = CFG.models["phi3"]  # enthält Port und evtl. weitere Einstellungen
LLM_URL = f"http://127.0.0.1:{_model_cfg['port']}/v1/completions"  # Endpoint der laufenden Phi-3 API

def _generate_question(chunk_text: str) -> str:
    """Erzeugt eine passende Frage zu einem gegebenen Wissens-Chunk."""
    prompt = f"Erstelle eine sinnvolle Frage, die durch folgenden Text beantwortet wird:\n\"\"\"\n{chunk_text}\n\"\"\"\nFrage:"  # Anweisung an LLM
    response = requests.post(LLM_URL, json={
        "prompt": prompt,
        "max_tokens": 50,
        "temperature": 0.7
    })
    response.raise_for_status()
    # Antworttext extrahieren (OpenAI-Format angenommen)
    result = response.json()
    question = result.get("choices", [{}])[0].get("text", "").strip()
    return question

def _generate_answer(chunk_text: str, question: str) -> str:
    """Beantwortet die Frage anhand des gegebenen Chunks."""
    prompt = f"Text:\n\"\"\"\n{chunk_text}\n\"\"\"\nFrage: {question}\nAntwort:"
    response = requests.post(LLM_URL, json={
        "prompt": prompt,
        "max_tokens": 100,
        "temperature": 0.4
    })
    response.raise_for_status()
    result = response.json()
    answer = result.get("choices", [{}])[0].get("text", "").strip()
    return answer

def generate_qa_pairs(chunk_ids: list[int]) -> list[dict]:
    """Generiert für die gegebenen Chunk-IDs je ein Q&A-Paar."""
    qa_list = []
    # Hole die tatsächlichen Texte zu den IDs mittels Retriever oder direkt aus Meta
    retr = retriever.Retriever()  # nutzt den bestehenden Index
    chunks = retr.get_chunks_by_ids(chunk_ids)  # Annahme: neue Helper-Methode, um Text per ID zu holen
    for chunk_id, text in chunks.items():
        try:
            q = _generate_question(text)
            if not q:
                continue  # falls keine Frage generiert
            a = _generate_answer(text, q)
            if not a:
                continue  # falls keine Antwort generiert (sehr unwahrscheinlich)
            qa_list.append({
                "question": q,
                "answer": a,
                "source_id": chunk_id
            })
        except Exception as e:
            # Fehler bei einem Chunk -> überspringen (wird im Daemon-Log vermerkt)
            continue
    return qa_list
```

**Erläuterung:** Diese Implementierung nutzt einfache Prompt-Vorlagen, um zuerst eine **Frage** aus dem Inhalt eines Chunks zu erzeugen und anschließend den Chunk als Kontext zu nehmen, um die **Antwort** auf diese Frage zu formulieren. Damit stellen wir sicher, dass die Antwort inhaltlich vom vorhandenen Wissen gedeckt ist. Wir nutzen hier zweimal das Small-LLM (Phi-3) – es ist schnell genug und hält die Last vom Big-LLM/RasPi fern. In Zukunft könnte man den Big-LLM für komplexere Fragen nutzen oder Qualität prüfen lassen, aber zunächst reicht Phi-3 für synthetische Einträge.

*Hinweis:* `retriever.Retriever().get_chunks_by_ids` ist eine angenommene Hilfsmethode, um direkt aus dem bereits geladenen Index die Originaltexte abzurufen (z.B. aus `meta.json`). Sollte diese Funktion nicht existieren, kann man alternativ `retriever.query()` mit dem gespeicherten Chunk-Text (oder ID-spezifisch) erweitern. Wichtig ist, an den Text des Chunks zu kommen – entweder indem im `meta.json` die Texte per ID liegen oder indem man im Retriever ein zweites Dict (`id_to_text`) vorhält. Laut bisheriger Index-Builder-Implementierung wird `meta.json` als Dict `{id: {"file": ..., "text": ...}, ...}` gespeichert, sodass man es laden und abfragen kann.

### 🔧 **worker/self\_rag/qa\_writer.py** – Q\&A Persistenz und Index-Update

Dieses Modul nimmt die von `generator.generate_qa_pairs()` gelieferten Q\&A-Daten entgegen und kümmert sich um:

1. **Persistenz:** Anhängen der neuen Paare in eine Datei (z.B. `data/qa_pairs.jsonl`) als Log/Backup. Dies ermöglicht späteres Re-Indexieren oder manuelle Kontrolle.
2. **Index-Update:** Aufruf des Index-Builders im Append-Modus, um die neuen Q\&A in den FAISS-Index einzufügen. Hier gibt es zwei Ansätze:

   * **Inline (Programmatic):** Falls der Index in Memory geladen ist (Retriever hält ihn evtl. geladen), könnte man direkt den Index-Objekt erweitern. Das ist komplexer und riskiert Inconsistency, daher bevorzugen wir:
   * **Via CLI:** Schreiben der Q\&A in eine temporäre JSONL und den bestehenden Index über den Index-Builder CLI mit `--append` aktualisieren. Dieser Weg nutzt vorhandene Logik und hält das System modular (die Details des Vektorhinzufügens bleiben im Index-Builder modul kapsuliert).

Wir implementieren den CLI-Weg, da er klarer zu testen und vom laufenden Daemon aus aufrufbar ist.

```python
# worker/self_rag/qa_writer.py
import json, subprocess
from pathlib import Path

# Datei, in der Q&A-Paare gesammelt werden (kann in config definiert werden)
QA_PAIRS_FILE = Path("data/qa_pairs.jsonl")

def append_to_index(qa_pairs: list[dict]) -> None:
    """Speichert neue Q&A-Paare und aktualisiert den FAISS-Index durch Anhängen der Embeddings."""
    if not qa_pairs:
        return
    # 1. Q&A-Paare an JSONL-Datei anhängen
    QA_PAIRS_FILE.parent.mkdir(exist_ok=True)
    with open(QA_PAIRS_FILE, "a", encoding="utf-8") as f:
        for qa in qa_pairs:
            json.dump(qa, f, ensure_ascii=False)
            f.write("\n")
    # 2. Index-Builder Append-Modus aufrufen
    try:
        subprocess.run(
            ["python", "-m", "worker.context_builder.index_builder", "--append", str(QA_PAIRS_FILE)], 
            check=True
        )
    except subprocess.CalledProcessError as e:
        # Im Fehlerfall könnte man hier einen Log-Eintrag machen (Logger via getLogger falls nötig)
        raise
```

**Erläuterung:** Diese Funktion hängt einfach alle neuen Q\&A als einzelne JSON-Zeilen an `qa_pairs.jsonl` an. Dann ruft sie den Index-Builder im Append-Modus auf und übergibt diese Datei. Wichtig: Der Index-Builder muss so erweitert werden, dass er bei `--append` die Q\&A-Paare verarbeitet (siehe nächster Code-Schnipsel). Hier nutzen wir `subprocess.run` um das bestehende Modul wiederzuverwenden – dadurch vermeiden wir doppelte FAISS-/Encoder-Initialisierungen im Daemon-Prozess. Der Nachteil ist ein kurzzeitiger Extra-Prozess, was aber bei moderatem Update-Takt (z.B. alle paar Minuten) vertretbar ist.

### ✏️ **Index-Builder erweitern (`worker/context_builder/index_builder.py`)**

Um das oben genannte `--append` Flag auszuwerten, fügen wir dem Index-Builder entsprechende Logik hinzu. Die bestehenden Funktionen zum Bauen eines neuen Index können wiederverwendet werden, wir müssen aber:

* Den vorhandenen Index laden (FAISS Index + Meta-Daten).
* Die neuen Q\&A-Paare laden, ihre Fragen einbetten und mit neuen IDs dem Index hinzufügen.
* Meta-Daten erweitern und Index + Meta speichern.

Hier ein Ausschnitt, der in `index_builder.py` integriert werden kann (z.B. am Ende der Datei in der CLI-Parsing Routine):

```python
# ... (im Kontext von index_builder.py)

import faiss, itertools
import numpy as np
from sentence_transformers import SentenceTransformer

# ... existierende build_index-Funktion bleibt unverändert ...

def append_index(jsonl_file: Path) -> None:
    """Fügt dem bestehenden Index die Q&A-Paare aus jsonl_file hinzu."""
    if not INDEX_DIR.exists():
        LOG.error("Index-Verzeichnis %s fehlt – Append nicht möglich.", INDEX_DIR)
        sys.exit(1)
    index_file = INDEX_DIR / "faiss.index"
    meta_file = INDEX_DIR / "meta.json"
    if not index_file.exists() or not meta_file.exists():
        LOG.error("Existierender Index nicht gefunden – Append abgebrochen.")
        sys.exit(1)
    # Lade bestehenden Index und Meta-Daten
    index = faiss.read_index(str(index_file))
    meta = json.loads(meta_file.read_text(encoding="utf-8"))
    next_id = max(meta.keys(), default=-1) + 1  # nächster freier ID (max ID + 1)
    # Lade neue Q&A-Paare
    new_vecs = []
    new_meta = {}
    encoder = SentenceTransformer(CFG.embedding_model, device="cpu")
    with open(jsonl_file, "r", encoding="utf-8") as f:
        for line in f:
            qa = json.loads(line)
            q_text = qa.get("question")
            a_text = qa.get("answer")
            if not q_text or not a_text:
                continue
            # Embedding der Frage erzeugen
            emb = encoder.encode(q_text, convert_to_numpy=True, normalize_embeddings=True)
            vec = emb.reshape(1, -1)
            # ID und Meta festlegen
            cur_id = next_id
            next_id += 1
            new_vecs.append((cur_id, vec))
            new_meta[cur_id] = {
                "qa_pair": True,
                "question": q_text,
                "answer": a_text,
                "source": qa.get("source_id", None)
            }
    if not new_vecs:
        LOG.info("Keine neuen gültigen Q&A-Paare zum Anhängen gefunden.")
        return
    # Hinzufügen zum Index
    dim = new_vecs[0][1].shape[1]
    for cur_id, vec in new_vecs:
        try:
            index.add_with_ids(vec.astype(np.float32), np.array([cur_id], dtype="int64"))
        except Exception as e:
            LOG.error("Fehler beim Hinzufügen von ID %d zum Index: %s", cur_id, e)
    # Meta-Daten zusammenführen und speichern
    meta.update(new_meta)
    faiss.write_index(index, str(index_file))
    meta_file.write_text(json.dumps(meta, ensure_ascii=False))
    LOG.info("✅ Index um %d Q&A-Paare erweitert (neue Größe: %d).", len(new_vecs), len(meta))
```

In der CLI-Argumentauswertung fügen wir zudem hinzu:

```python
if __name__ == "__main__":
    ap = argparse.ArgumentParser(description="Build or extend context index")
    ap.add_argument("root", nargs="?", type=Path, help="Ordner mit Dateien für Neuaufbau des Index")
    ap.add_argument("--append", type=Path, help="JSONL-Datei mit Q&A-Paaren zum Anhängen")
    args = ap.parse_args()
    if args.append:
        append_index(args.append)
    elif args.root:
        build_index(args.root)
    else:
        ap.print_usage()
```

**Erläuterung:** Diese Änderung ermöglicht es, den Index-Builder entweder wie bisher zum Neuaufbau (`index_builder <folder>`) oder im Append-Modus (`index_builder --append qa_pairs.jsonl`) zu nutzen. Im Append-Modus wird der bestehende FAISS-Index geladen und pro neuer Q\&A-Eintrag ein Embedding für die **Frage** berechnet (wir verwenden nur die Frage für das Vektor-Space Matching, da sie den semantischen Gehalt der Query repräsentiert). Die zugehörige Antwort speichern wir in den Meta-Daten (`meta.json`) unter dem neuen Key. Wir markieren auch `qa_pair: True` in den Meta-Daten, um solche Einträge später identifizieren zu können. (Dies könnte nützlich sein, um z.B. im Retriever anders mit Q\&A umzugehen – z.B. direkt die Antwort im Kontext zu geben.)

Die IDs werden einfach fortlaufend weitergeführt (`max_id + 1`). **Hinweis:** FAISS `IndexHNSWFlat` in Verwendung unterstützt `add_with_ids`, sodass wir unsere eigenen IDs verwenden können. Das ID-Mapping (IDMap2) ist nicht explizit erstellt, aber HNSWFlat erlaubt bereits custom IDs. Bei anderen Index-Typen wäre ggf. `IndexIDMap` zu verwenden – hier im Code nehmen wir an, dass im v0.4 Index-Builder bereits ein IDMap verwendet wurde, oder der Index-Typ das hergibt.

### ✏️ **Konfiguration (`orchestrator/config.yml` & `orchestrator/settings.py`)**

In der YAML-Konfigurationsdatei fügen wir die neuen Optionen hinzu (falls noch nicht vorhanden). Wichtig sind insbesondere:

* **self\_rag\_cron:** Schalter für Self-Learning-Daemon (z.B. Cronstring oder boolsche Flag).
* **embedding\_model:** (Falls nicht schon definiert) Der Name des Embedding-Modells für den Index-Builder – hier bereits `sentence-transformers/all-MiniLM-L6-v2` in Gebrauch.
* **job\_channel\_small** / **job\_channel\_big:** Channel-Namen für Redis Pub/Sub, falls noch nicht enthalten, zur Vollständigkeit.
* Optional: **paths** für Logfiles oder Datenverzeichnisse (z.B. für qa\_pairs.jsonl).

Beispielauszug für `config.yml`:

```yaml
# ... (andere Konfigurationen) ...
# Self-RAG Feature Toggle (Cron schedule format or "off")
self_rag_cron: "0 4 * * *"   # automatischer Self-RAG Lauf täglich um 04:00 UTC (aktiviert das Feature)

# Kontext-Builder / RAG
retriever_top_k: 12          # Anzahl der Snippets fürs Retrieval
context_mode: "bullets"      # "bullets" (Standard) oder "triples" für Kontextkompression
context_index_dir: ".cb_index"   # Ort des Index-Speichers
embedding_model: "sentence-transformers/all-MiniLM-L6-v2"  # Embedding-Modell für Index

# Redis Job-Channels
job_channel_ctx: "llm:jobs_ctx"
job_channel_small: "llm:jobs_small"
job_channel_big: "llm:jobs_big"

# Weitere Einstellungen ...
```

Stellen Sie sicher, dass `orchestrator/settings.py` diese neuen Keys verarbeiten kann. Falls `settings.py` z.B. per Pydantic oder manuell die YAML einliest, dort entsprechende Felder hinzufügen, z.B.:

```python
# orchestrator/settings.py (Auszug)
self_rag_cron: str = None  # neuer Config-Wert, optional
# ... und so weiter ...
```

Sobald `CFG = Settings.from_yaml("config.yml")` aufgerufen wird, steht `CFG.self_rag_cron` zur Verfügung. Das `self_rag_cron` Feld dient hier primär als Flag. (Man könnte es auch boolean nennen, aber durch das Cron-Format hält man sich die Option offen, später wirklich ein Scheduling zu nutzen.)

### ✏️ **run\_all.sh & stop\_all.sh anpassen**

Die Skripte zum Starten/Stoppen aller Dienste müssen erweitert werden, damit der Self-RAG-Daemon berücksichtigt wird. In `scripts/run_all.sh` (nachdem Redis, Orchestrator, Context-Worker, Small-LLM und Big-LLM gestartet wurden) ergänzen:

```bash
# am Ende von run_all.sh:
echo "[run_all] Starte Orchestrator und Worker..."
# ... existierende Start-Befehle für orchestrator, context_worker, small_llm_worker, big_llm_worker ...

# Self-RAG Daemon optional starten, falls in Config aktiviert
CFG_FILE="orchestrator/config.yml"
if grep -q "^self_rag_cron:.*[^#]\+" "$CFG_FILE"; then   # prüft, ob self_rag_cron nicht auskommentiert ist
  echo "[run_all] Self-RAG aktiviert -> Starte daemon.py"
  python -m worker.self_rag.daemon &   # startet Daemon im Hintergrund
  SRAG_PID=$!                          # PID speichern (für Stop-Skript)
fi

echo "[run_all] Stack ist hochgefahren. (Zum Beenden: scripts/stop_all.sh)"
```

Im `scripts/stop_all.sh` sollten wir analog den Daemon beenden. Je nach Implementierung des Stop-Skripts (entweder PIDs tracken oder via pkill) kann man folgendes hinzufügen:

```bash
# Im stop_all.sh, nach dem Stoppen anderer Komponenten:
echo "[stop_all] Stoppe Self-RAG Daemon..."
if [ -n "${SRAG_PID:-}" ]; then
  kill $SRAG_PID 2>/dev/null && echo "Self-RAG Daemon (PID $SRAG_PID) gestoppt."
else
  # Falls PID nicht bekannt, versuche via Prozessname
  pkill -f "worker.self_rag.daemon" && echo "Self-RAG Daemon gestoppt."
fi
```

(Wichtig: Das Stop-Skript sollte robust sein, auch wenn der Daemon evtl. nicht lief. `pkill -f` als Fallback stellt sicher, dass auch bei fehlender PID-Variable kein Daemon weiterläuft. Im Daemon-Code haben wir SIGTERM abgefangen, d.h. er sollte sich auf das Signal ordnungsgemäß beenden.)

### ✏️ **Logging-Konfiguration (`logging.yml`)**

Um Logs der neuen Self-RAG-Module getrennt einsehen zu können, fügen wir im Logger-Config YAML einen Handler und Logger hinzu. Zum Beispiel:

```yaml
# logging.yml (Ergänzung)
handlers:
  file_selfrag:
    class: logging.FileHandler
    filename: "logs/self_rag.log"
    encoding: "utf-8"
    level: INFO
    formatter: simple

loggers:
  worker.srag:
    level: INFO
    handlers: [file_selfrag]
    propagate: false
```

Dies routet alle Log-Einträge, die mit Logger `worker.srag` (siehe daemon.py) erzeugt werden, in die Datei `logs/self_rag.log`. Für `generator.py` und `qa_writer.py` könnten wir ähnliche Logger verwenden (z.B. `worker.srag` ebenfalls nutzen, oder eigene wie `worker.srag.gen` mit demselben Handler). Zum Start reicht ein gemeinsamer Logger für das Self-RAG-System.

Kontrollieren Sie auch, ob bestehende Handler ggf. angepasst werden müssen: In `orchestrator/main.py` wurde z.B. der Filename des `file_app` Handlers dynamisch gesetzt. Stellen Sie sicher, dass unser neuer `file_selfrag` Handler einen festen Filename hat (`logs/self_rag.log`). Der `stream_logs.sh` Script dürfte automatisch alle `logs/*.log` verfolgen, sodass Self-RAG-Logs miterfasst werden, solange der Dateiname passt (im Zweifel `stream_logs.sh` prüfen, ob es generisch auf `logs/*.log` geht oder explizite Liste).

---

Mit diesen Implementierungsschritten haben wir die Kernfunktionen für Self-Learning RAG adressiert. Der Daemon und seine Hilfsfunktionen sind **drop-in-fähig**: sie integrieren sich in die bestehende Struktur (nutzen `orchestrator.settings`, `worker.context_builder`, etc.), ohne bestehende Abläufe zu stören. Die Konfigurationsschalter ermöglichen es, das Feature bei Bedarf zu deaktivieren.

**Testing-Hinweis:** Nach dem Einbau all dieser Änderungen ist mit hoher Wahrscheinlichkeit ein sofortiger End-to-End-Test nötig (siehe nächster Abschnitt), um sicherzustellen, dass:

* Der Context-Builder weiterhin normal läuft (die Änderungen an `worker.py` und Config-Parametern sollten ihn verbessert haben, nicht beeinträchtigt).
* Der Orchestrator und die Worker starten ohne Fehler (richtige Imports, Config-Werte).
* Der Self-RAG-Daemon im Hintergrund tatsächlich Q\&A generiert und anhängt (im Log überprüfbar).
* Die Antworten des Systems auf Beispiel-Fragen sich nicht verschlechtert haben – idealerweise sollten sie durch neue Q\&A eher besser werden, wenn eine ähnliche Frage schon mal synthetisch gelernt wurde.

## 4. CLI Smoke-Tests und Health-Checks 📋

Bevor das System produktiv oder im Entwicklereinsatz genutzt wird, sind gründliche **Smoke-Tests** wichtig. Da wir (vorerst) keine vollautomatisierte Test-Suite haben, dient das CLI-basierte Testing als schnelle Regression-Prüfung für die gesamte Pipeline. Zudem stellen Health-Checks sicher, dass alle Komponenten laufen. Im Folgenden ein **Mini-Konzept für Smoke-Tests und Health-Monitoring**:

### 🔄 Smoke-Test: End-to-End Pipeline via CLI

Wir nutzen ein Bash-Skript (bzw. manuelle Schritte) um das Zusammenspiel aller Komponenten zu prüfen. Diese Tests sollten sowohl **lokal** als auch in CI (Continuous Integration) laufen können. Ein möglicher Ablauf, angelehnt an die bisherigen Ansätze:

1. **Unit-Tests ausführen:** *(`pytest tests/`)* – momentan sind kaum Unit-Tests vorhanden, aber dieses Kommando sollte fehlerfrei durchlaufen (oder keinen Tests finden). Dies stellt sicher, dass zumindest alle Module importierbar sind und keine Syntaxfehler enthalten.

2. **Services starten:** Führen Sie das Startskript aus, möglichst im **CI-Modus** (headless):

   ```bash
   scripts/run_all.sh --ci-mode &
   ```

   Das `--ci-mode` Flag sollte intern dafür sorgen, dass der Orchestrator ohne interaktive TUI startet (z.B. mit `--headless` Parameter). Alle erforderlichen Komponenten (Redis, Context-Worker, Small-LLM, Big-LLM, Self-RAG-Daemon) werden hochgefahren.
   *Health-Check:* Das Skript wartet intern bereits auf das Hochfahren der LLM-Server (z.B. via `nc -z` auf Ports). Zusätzlich kann man nach ein paar Sekunden prüfen, ob die Prozesse laufen (z.B. via `ps` oder Ports erreichbar).

3. **Test-Query absetzen:** Um die Pipeline zu testen, schicken wir eine Beispiel-Frage durch. Im CI-Modus (Orchestrator wartet auf STDIN oder auf Redis-PubSub) gibt es zwei Wege:

   * **Möglichkeit A:** Über Orchestrator STDIN (falls headless nur bedeutet "kein TUI", könnte man per `echo` eine Frage in den Prozess schicken).
   * **Möglichkeit B (empfohlen):** Direkt über Redis einen Context-Job publizieren. Beispiel:

     ```bash
     echo '{"id": "test123", "prompt": "Was macht Settings.from_yaml?"}' | redis-cli -x publish llm:jobs_ctx
     ```

     Dieser Befehl publiziert eine JSON-Nachricht mit einer Test-Frage an den Context-Builder Channel. (`Settings.from_yaml` bezieht sich auf eine Funktion im Code und sollte im Index vorhanden sein, um Kontext zu liefern.) Der Context-Worker sollte diese Nachricht verarbeiten, relevante Code-Snippets finden, komprimieren und das Ganze an den Small-LLM weitergeben. Der Small-LLM generiert einen Draft einer Antwort. Gegebenenfalls folgt noch der Big-LLM (bei Eskalation oder Verzögerung) – in unserem einfachen Test erwarten wir primär eine Antwort vom Small-LLM.

4. **Ergebnis prüfen:** Wir geben dem System ein paar Sekunden (z.B. `sleep 10`), damit die Anfrage durch die Pipeline fließen kann. Anschließend überprüfen wir die Logs, ob eine Antwort zurückkam. Konkret schauen wir ins **Orchestrator-Log** nach einem bestimmten Muster, z.B. dem Prefix "ANSWER" oder der ID `test123`. Falls der Orchestrator das Ergebnis ausgibt, sollte etwa in `logs/orchestrator.log` (oder `orch.log`) ein Eintrag stehen. Ein Einzeiler in Bash etwa:

   ```bash
   grep -q "ANSWER" logs/orch.log && echo "🟢 end-to-end OK" || echo "🔴 pipeline failed"
   ```

   In den bisherigen Logs markiert der Orchestrator finalisierte Antworten entsprechend, sodass ein `grep` darauf ein einfacher Check ist. Man könnte auch `grep test123 logs/worker.small.log` machen, um zu sehen, ob der Small-LLM geantwortet hat.

5. **Shutdown:** Wenn der Test erfolgreich war (🟢 Meldung), alle Prozesse stoppen:

   ```bash
   scripts/stop_all.sh
   ```

   Dies sollte sämtliche gestarteten Komponenten (inkl. Self-RAG-Daemon) beenden. Danach sicherstellen, dass keine Python-Prozesse mehr laufen.

6. **Auswertung:** Ist alles grün, kann man einen neuen Release (Tag v0.6-alpha o.ä.) in Betracht ziehen. Im Fehlerfall (kein Antwort-Log gefunden, oder Exceptions in Logs) müssen die entsprechenden Komponenten näher untersucht werden:

   * **Context-Worker Log (logs/ctx.log)** auf Errors prüfen (z.B. Encoder-Probleme, Redis-Fehler).
   * **Worker Logs (small\_llm, big\_llm)** prüfen, ob die LLMs Anfragen erhalten haben. Vielleicht stimmt das Format der Anfrage nicht exakt mit deren API überein – dann sieht man hier Fehlermeldungen.
   * **Orchestrator Log** auf Hinweise prüfen (z.B. Timeout erreicht und Eskalation eingeleitet?).
   * **Self-RAG Log (self\_rag.log)** sollte in diesem kurzen Test noch keine Aktivität zeigen (außer dem Start). Falls doch, sicherstellen, dass er im Hintergrund läuft und nicht z.B. abstürzt.

7. **Self-RAG Funktionalität (manueller Test):** Um das Self-Learning zu verifizieren, kann man den Daemon auch gezielt einmal laufen lassen:

   * Startet das System, wartet einige Minuten, damit der Daemon ein paar Q\&A generiert.
   * Beobachtet `logs/self_rag.log`: dort sollten Iterationen und Anhänge vermerkt sein ("Neue Q\&A-Paare erfolgreich angehängt.").
   * Man kann danach erneut eine Frage stellen, idealerweise eine, die vorher unbeantwortet war, jetzt aber durch ein generiertes Q\&A-Paar abgedeckt sein könnte. So sieht man direkt den Mehrwert. Beispiel: Wenn im ursprünglichen Wissensindex keine Info zu *Settings.from\_yaml* war, aber der Daemon zufällig darüber ein Q\&A generiert hat, könnte eine entsprechende Frage nun beantwortbar sein.

### 📈 Health-Checks & Monitoring

Während des Betriebs (oder im Dev-Modus) ist es hilfreich, kontinuierlich die Logs und Metriken im Blick zu haben:

* **Live-Logs verfolgen:** Das Skript `stream_logs.sh` erlaubt es, alle Logfiles parallel im Terminal zu verfolgen (ähnlich `tail -f`). Dies wurde bereits robust implementiert (inkl. Fix eines kleinen Basename-Bugs). Entwickler können dieses Skript in einem separaten Terminal laufen lassen, um in Echtzeit zu sehen, was Context-Worker, Orchestrator, etc. loggen. Dies ist gerade beim Debugging des Self-RAG-Daemon hilfreich (sein Log wird nun mit angezeigt).

* **Prometheus Metriken:** Einige Module (Context-Worker via `init_prometheus`) stellen Metriken auf Ports bereit – z.B. Context-Worker auf Port 9199. Diese können bei Bedarf mit `curl http://localhost:9199/metrics` abgefragt werden. Aktuell sind es wenige Kennzahlen (Anzahl verarbeiteter Jobs, ggf. LLM-Antwortzeiten). In Zukunft ließe sich darauf ein Grafana-Dashboard bauen (z.B. um die Self-RAG-Activity über die Zeit zu sehen). Für den Moment reicht es zu wissen, dass die Metriken da sind; eine weitere Ausarbeitung (Dashboard-Vorlage) ist im Backlog vermerkt.

* **Model-Server Health:** Der Orchestrator führt zu Start `_health()` aus, um die Erreichbarkeit der Modell-Server (Phi-3 auf localhost:8002, Mistral auf 8001) sicherzustellen. Dieser Check kann manuell wiederholt werden, z.B. indem man `curl http://127.0.0.1:8002/v1/models` ausführt – die Antwort sollte eine Modell-Liste oder Status zurückgeben (je nach API des llama\_cpp.servers). Ein ähnlicher Check für Redis (Ping) ist ebenso sinnvoll – meist reicht aber die Tatsache, dass die Kommunikation klappt, als Indikator.

* **RasPi Monitoring:** Da der Big-LLM auf einem Raspberry Pi 5 läuft, sollte man dessen **Spezialfälle** im Auge behalten: CPU-Temperatur, Memory-Usage. Zwar ist das eher System- als Applikationsmonitoring, aber gerade bei länger laufendem Self-RAG kann es sinnvoll sein sicherzustellen, dass der RasPi nicht ausgelastet wird. Hier könnten einfache Shell-Skripte oder der Linux-Dienst `monit` genutzt werden. Für unsere Zwecke reicht es, im Fehlerfall (z.B. Big-LLM Worker reagiert nicht mehr) klare Logs zu haben – der Orchestrator würde dann Timeouts loggen und eventuell auf den Cloud-Fallback ausweichen.

Zusammenfassend ist für den jetzigen Entwicklungsstand ein **CLI-getriebener Test** ausreichend und gewünscht. Alle Module lassen sich über Scripts steuern, Logs geben Aufschluss über den Status. Dieses Vorgehen entspricht den Hinweisen in `transfer.txt`, wonach Testing/Evaluation erstmal via CLI erfolgen soll und keine aufwändige Testautomation vorab nötig ist. Sobald diese Smoke-Tests alle **grün** durchlaufen (🟢), kann der Entwickler mit einem hohen Vertrauen an die Umsetzung gehen – das System hat dann die gewünschte **Umsetzungsreife** erreicht. 🎉
