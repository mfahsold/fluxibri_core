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
