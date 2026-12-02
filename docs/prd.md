# Product Requirements — Fluxibri und Günther

Stand: 2026-12-02. Dieses Dokument beschreibt das Produkt, nicht die
Implementation. Die technische Form steht in
[architecture.md](architecture.md), die Gründe in
[decisions.md](decisions.md).

## 1. Produktversprechen

Fluxibri stellt einem Haushalt private Text-, Bild- und Sprachinferenz auf
eigener Hardware bereit. Es verbraucht dafür bevorzugt selbst erzeugten
Strom und verweigert Arbeit, wenn die gemessene Lage das nicht hergibt.

Der Haushalt muss dafür weder einen Cluster betreiben noch einem
Cloud-Anbieter vertrauen. Die alltägliche Bedienung ist ein Sonnensymbol und
ein Befehl.

## 2. Begriffe

| Name | Bedeutung |
|---|---|
| **Fluxibri** | Das Gesamtsystem: Gate, Worker, Dienste, Installation und Bedienung |
| **Powergate** | Die einzige Instanz, die Energiezustand und Erlaubnis beurteilt |
| **Günther** | Die deutschsprachige, sprachliche Assistenz des Haushalts |
| **Haru-4B** | Das ursprüngliche End-to-End-Sprachmodell, dessen Implementierungen in `guenther/` liegen; ein Modell, nicht das Produkt |
| **Worker** | Austauschbarer Modellserver für Text, Bild, ASR oder TTS |
| **Harness** | Der agentische Aufrufer, standardmäßig Pi, verbunden über offene Verträge |
| **Kanal** | Ein in der Policy benanntes Modellziel mit Host, Port, Leistung und Aliasen |

## 3. Zielgruppe und Nutzen

### Primär: der Haushalt

- Fragen ohne Konto, Abo und Datenweitergabe stellen.
- Den Zustand der Anlage auf einen Blick verstehen.
- Eine Aufgabe für ein sonniges Zeitfenster abgeben.
- Mit Günther sprechen, ohne Techniksyntax zu hören.

### Sekundär: die betreibende Person

- Dienste reproduzierbar installieren und aktualisieren.
- Modelle anhand von Messungen auf dem eigenen Host vergleichen.
- Eine Störung in einem Durchlauf diagnostizieren.
- Neue Worker aufnehmen, ohne die Bedienung zu ändern.

## 4. Anforderungen

### 4.1 Energie und Vertrauen

1. Jeder nicht-interaktive Auftrag und jede Modellantwort unterliegt dem
   Powergate. Die Entscheidung liegt nicht im Ermessen des Modells.
2. Fehlende, veraltete, widersprüchliche oder unlesbare Messwerte führen zu
   **keiner Freigabe**.
3. Ein Nein enthält einen maschinenlesbaren Grund und, wo sinnvoll,
   `Retry-After`. Der Aufrufer reiht ein; das Gate baut keine versteckte
   Warteschlange.
4. Es gibt keinen automatischen Wechsel zu einem Cloud- oder API-Anbieter.
5. Schwellen und Kanalzuordnungen stehen in der Policy-Konfiguration, nicht
   verstreut im Code.
6. Sprachsitzungen erhalten eine befristete, erneuerbare Reservierung. Das
   Audio selbst läuft nicht durch das Gate.

### 4.2 Bedienung

1. Die Mac-Installation stellt `fluxibri` in den `PATH` und eine native
   Menübar-App bereit. Eine Browseroberfläche ist nicht erforderlich.
2. `fluxibri` funktioniert aus jedem Verzeichnis und findet seinen Checkout
   selbst.
3. `fluxibri doctor` endet mit einer verständlichen Aussage: was läuft, was
   fehlt und welcher Befehl als Nächstes hilft.
4. Die Installation ist wiederholbar. Sie fragt vor Modell-Downloads um
   Zustimmung und überschreibt keine vorhandene
   `~/.fluxibri/powergate.env`.
5. Eine Deinstallation des Gates entfernt nur die von ihm verwalteten
   Dienste, nicht Modelle, Aufgaben, Erinnerungen oder Aufnahmen.

### 4.3 Text und Bild

1. Der Gate-Endpunkt folgt der OpenAI-Form für Chat Completions und Models.
2. Text und Bild werden als unterschiedliche Lastklassen behandelt.
3. Ein ausdrücklich gewählter Kanalname bleibt erhalten, sofern er in der
   Policy bekannt ist. Das Gate entscheidet über die Erlaubnis, nicht über
   eine heimliche Umbenennung.
4. Antworten nennen das tatsächliche Kanalmodell und tragen die
   Energie-Entscheidung in Headern.

### 4.4 Günther und Sprache

1. Die Ansprache ist Deutsch; der sichtbare Name ist Günther.
2. Konkrete Rechercheaufträge werden deterministisch erkannt und durch ein
   echtes Werkzeug ausgeführt. Ohne Werkzeugaufruf wird keine Recherche
   behauptet.
3. Reine Fähigkeitsfragen bleiben ohne Werkzeug. „Kannst du suchen?“ ist
   keine Suchanfrage.
4. Werkzeugrunden sprechen keine Modell-Ankündigung und keine Syntax. Nach
   einem echten Web-Aufruf darf genau eine kurze, feste Ansage erfolgen.
5. Diese Ansage ist kein Antwortbestandteil: Sie erscheint nicht in Verlauf,
   Protokoll oder späterer Zusammenfassung.
6. Die endgültige Antwort wird gestreamt und satzweise gesprochen. Die
   Tool-Entscheidungsrunde bleibt stumm.
7. Eine Sprachsitzung endet bei Entzug der Erlaubnis mit einer hörbaren,
   ehrlichen Verabschiedung.
8. Die Sprachkette ist entkoppelt: Ohr (ASR), Gehirn und Mund (TTS) dürfen
   auf verschiedenen Geräten laufen.

### 4.5 Aufgaben und Gedächtnis

1. `fluxibri task` legt eine nummerierte JSON-Datei ab, ohne vorhandene
   Ergebnisse oder erledigte Aufgaben zu überschreiben.
2. Der Scheduler fragt `/power` im Hintergrund und respektiert
   `Retry-After`.
3. Ein nicht erreichbares Gate bedeutet Nein.
4. Unbekannte Mindestklassen werden nicht versehentlich als kleine Aufgaben
   ausgeführt.
5. Erinnerungen, Aufgaben und private Aufnahmen bleiben lokale Daten und
   werden von Updates nicht ersetzt.

### 4.6 Betrieb und Messung

1. Jeder produktive Host besitzt ein eigenes Deployment-Profil.
2. `make doctor` prüft die ganze Kette, nicht nur einen Port.
3. Leistungszahlen nennen Host, Modell, Quantisierung und Messaufbau.
4. Ein kleiner Geschwindigkeitsgewinn wird nicht als allgemeiner
   Intelligenzgewinn dargestellt.
5. Modelle, Tokens und private Stimmen liegen nicht in Git.

## 5. Nicht-Ziele

- Kein Kubernetes, keine eigene Cluster- oder Control-Plane-Schicht.
- Keine Web-UI und kein öffentlicher Mehrmandantendienst.
- Keine eigene Authentisierung im Gate; Bindung an Loopback oder ein
  vertrauenswürdiges privates Netz.
- Kein automatischer Modell-Download ohne ausdrückliche Zustimmung.
- Keine Hausautomation ohne einen echten, dafür freigegebenen Werkzeugpfad.
- Kein Ersatz für eine elektrische Auslegung oder eine
  Sicherheitsbetrachtung der Anlage.
- Keine Migration bestehender Haushaltskonfiguration ohne gesonderten,
  ausdrücklichen Auftrag.

## 6. Abnahmekriterien

| Bereich | Nachweis |
|---|---|
| Gate | `make verify-local`: Policy-, Konfigurations-, HTTP- und Tagesszenarien grün |
| Haru/Günther | `make verify-guenther`: alle Tests grün, Assets auflösbar |
| Sprachrouting | Tests für konkrete Suche, Fähigkeitsfrage, stille Tool-Runde und einfache Ansage |
| Bedienung | Menübar-App baut reproduzierbar; `fluxibri` läuft aus fremdem Verzeichnis |
| Installation | Wiederholung ändert keine Haushalts-Env; Deinstallation erhält Nutzerdaten |
| Doku | Links und Anker geprüft; alle geänderten Pfade und Befehle stimmen |
| Betrieb | `make doctor` zeigt die reale Kette; Produktions-Gate wieder `on` |

## 7. Offene Folgearbeiten

- Installation auf einer wirklich frischen Mac-Maschine einschließlich
  Menübar, PATH, Wiederholung und `--uninstall-gate` nachweisen.
- Günther-Persona und Qwen-Modellwahl anhand fester deutscher Aufgaben
  bewerten, nicht anhand eines einzelnen Eindrucks.
- Hausautomations-Aktionen nur mit explizitem Werkzeug, Rückmeldung und
  eigener Policy ergänzen.
- Signierung/Notarisierung und ein globaler Kurzbefehl für die Menübar-App
  prüfen.
- Den stabilen Betrieb eines SenseNova-Loops erst nach Verfügbarkeit der
  benötigten llama.cpp-Unterstützung erneut bewerten.

Diese Punkte sind bewusst nicht Teil der Aufräum-Abnahme.