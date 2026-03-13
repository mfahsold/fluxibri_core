---
title: "UI Feature Guide - Fluxibri AI für Enduser"
summary: "Schritt-für-Schritt Anleitung: Wie du alle Features in der Benutzeroberfläche findest und nutzt"
updated: 2026-03-12
---

# 🎨 Fluxibri AI - Feature Guide für Enduser

> **Produktgrenze für heute:** Das runde Enduser-Erlebnis ist
> **Dokument hochladen -> Docling extrahiert -> Cognee speichert Wissen -> Fragen stellen -> Antworten mit Quellen -> späteres Wiedererinnern**.
> Alles darüber hinaus, vor allem ein eigener Graph-Arbeitsplatz, ist aktuell Zusatznutzen und nicht der primäre Bedienpfad.

**Direkter Zugang:** http://localhost:3000

---

## 🚀 Was du in der UI sofort siehst

### 0️⃣ **Live-Status-Karte (unten links)**

Seit **v1.6.1** zeigt Fluxibri dauerhaft eine kompakte Status-Karte an.

**Dort siehst du sofort:**
- **LiteLLM models** → Modellkatalog erreichbar
- **MCP tools** → Tools/Memory-Pfad antwortet
- **Ingest loop** → Ob gerade Dokumente verarbeitet werden
- **Tier aliases** → Ob `eco`, `perf`, `heavy` im Modellpfad sichtbar sind

**Warum das wichtig ist:**
- Du erkennst schneller, ob ein Problem gerade **UI**, **Backend** oder **Dokument-Pipeline** betrifft.
- Wenn `perf` oder `heavy` kalt starten, erinnert dich die Karte daran, dass der **erste Token** etwas länger dauern kann.

💡 **Tipp:** Die Karte greift **nicht** in den Chat ein. Sie ist bewusst global gehalten, damit Open WebUI updatesicher bleibt.

### 1️⃣ **Willkommens-Banner (Info-Box oben)**

Beim ersten Besuch siehst du einen blauen Info-Banner:

```
📄 Dokumente hochladen • 🔍 Web-Suche • 🧠 Wissens-Speicher • 💬 Multi-Dokument Q&A
```

**Was bedeutet das?**
- Du kannst **mehrere PDFs gleichzeitig** hochladen
- Die **Web-Suche** findet aktuelle Informationen (privatsphäre-geschützt)
- Der **Wissens-Speicher** merkt sich wichtige Infos über Chats hinweg
- Du kannst **Fragen über mehrere Dokumente** stellen

💡 **Tipp:** Der Banner ist wegklickbar (siehe "X" rechts), aber die Features bleiben aktiv!

---

### 2️⃣ **System-Nachricht (Grauer Kasten im Chat)**

Wenn du einen neuen Chat startest, siehst du diese Nachricht:

```
Ich bin dein Fluxibri AI Assistant mit folgenden Fähigkeiten:

📄 Dokumente analysieren: Lade PDFs, Word-Dokumente oder Text-Dateien hoch...
🔍 Web-Suche: Ich kann aktuelle Informationen aus dem Internet suchen...
🧠 Wissens-Speicher: Wichtige Informationen werden automatisch gespeichert...
💬 Natürliche Konversation: Stelle mir Fragen in natürlicher Sprache...
```

**Das ist dein Feature-Überblick!** Speichere diese Info als Lesezeichen.

---

### 3️⃣ **Model-Auswahl (Dropdown oben)**

Aktuell verfügbar:
- **Eco (0.5B)** - Schnell, energieeffizient, für einfache Fragen

**Wo finde ich den Dropdown?**
- Oben im Chat-Fenster
- Neben dem "Neuer Chat" Button
- Zeigt aktuelles Model (z.B. "Eco (0.5B)")

---

## 📋 Features und wie du sie nutzt

### 📄 **Feature 1: Dokumente hochladen & analysieren**

**Wo?** Unten im Chat-Fenster

**Wie erkenne ich das?**
- 📎 **Büroklammer-Symbol** (unten links im Eingabefeld)
- Oder **"+" Button** (je nach UI-Version)

**Schritt-für-Schritt:**

1. **Klicke auf die Büroklammer** 📎
2. **Wähle Dateien:** PDFs, .docx oder .txt.
3. **Beobachte den Fortschritt** - unten rechts erscheint ein Toast mit dem Status:
    - 🔍 **Text extrahieren (OCR)**: Docling analysiert das Layout und den Text.
    - 📥 **In Wissens-Speicher laden**: Die Daten werden für die Suche vorbereitet.
    - 🧠 **Wissen strukturieren**: Cognee verknuepft Inhalte so, dass spaetere Fragen und Memory besser funktionieren.
4. **Stelle deine Frage:** Sobald der grüne Haken erscheint, ist das Wissen "eingebrannt".

**Interaktive Tour:**
Falls du neu bist, führt dich die **Fluxibri Tour** (4 Schritte) direkt zu den wichtigsten Knöpfen, inklusive des Wissens-Uploads.

**Visuelle Bestätigung:**
- Während der Verarbeitung: Animierter Fortschrittsbalken im Toast.
- Nach Abschluss: **"✅ Dokument fertig verarbeitet"**.
- In der Antwort: **"X Quellen abgerufen"**.
- Zusätzlich unten links: **Ingest loop = 1 active** (oder mehr), solange die Pipeline arbeitet.

**Expert-Modus (v1.3+):**
- **Original-Dateinamen:** Upload-UUIDs werden ausgeblendet; im Toast erscheint der echte Dateiname.
- **Content-Peeks:** Während der Verarbeitung werden kurze Inhaltsausschnitte angezeigt.
- **Abbrechen:** Über den Link **"Abbrechen"** im laufenden Toast kann eine Verarbeitung sofort gestoppt werden (auch während Parsing/OCR).

---

### 🔍 **Feature 2: Web-Suche (SearXNG)**

**Status:** ✅ **AKTIV** (privatsphäre-geschützt)

**Wie nutze ich das?**

Stelle einfach eine Frage zu aktuellen Themen:

```
"Was sind die neuesten Entwicklungen bei [Thema]?"
"Suche nach aktuellen Nachrichten über [Event]"
"Finde Informationen zu [Begriff]"
```

**Wie erkenne ich, dass Web-Suche genutzt wird?**
- Der AI Assistant wird sagen: *"Ich suche das für dich..."*
- Oder in der Antwort wird eine Quelle genannt

**Wichtig:**
- Die Suche ist **lokal** (via SearXNG Server)
- **Keine Tracker** (Google Analytics, etc.)
- **Keine IP-Weitergabe** an Suchmaschinen

---

### 🧠 **Feature 3: Wissens-Speicher (Cognee Memory)**

**Status:** ✅ **AKTIV** (automatisch)

**Wie funktioniert das?**

Wichtige Informationen werden **automatisch gespeichert** und über **mehrere Chats hinweg** erinnert.

**Test-Szenario:**

**Chat 1:**
```
Du: "Ich bin Alice und arbeite als Software-Ingenieurin bei TechCorp"
AI: "Verstanden! Ich merke mir das."
```

**Chat 2 (neuer Chat, 2-3 Minuten später):**
```
Du: "Was ist mein Beruf?"
AI: "Du bist Software-Ingenieurin bei TechCorp"
```

**Wie erkenne ich, dass Memory aktiv ist?**
- Die AI erinnert sich an **Namen, Präferenzen, Kontext**
- Auch in **komplett neuen Chats**
- **Über Tage/Wochen hinweg**

---

### 💬 **Feature 4: Multi-Dokument Q&A**

**Das Killer-Feature!**

**Was ist das?**
Du kannst **mehrere PDFs gleichzeitig** hochladen und **vergleichende Fragen** stellen.

**Beispiel:**

1. **Lade 3 PDFs hoch:**
   - `Jahresbericht_2023.pdf`
   - `Jahresbericht_2024.pdf`
   - `Marktanalyse.pdf`

2. **Stelle Fragen wie:**
   ```
   "Vergleiche die Umsatzzahlen aus 2023 und 2024"
   "Was sind die gemeinsamen Trends in allen drei Dokumenten?"
   "Fasse die wichtigsten Unterschiede zusammen"
   ```

**Visuelle Bestätigung:**
- **"3 Quellen abgerufen"** (zeigt die Anzahl genutzter Dokumente)
- Die Antwort zitiert **aus mehreren Dokumenten**

---

### 🧩 **Feature 5: Native AI Tools (optional, z.B. Wissens-Graph)**

Das System verfügt über unsichtbare Werkzeuge ("Tools"), auf die die KI bei Bedarf zugreifen kann. **Du musst dafür keine Schalter umlegen oder Menüs bedienen!**

**Wie funktioniert das?**
1. Du stellst eine Frage im Chat, z.B.: *"Zeige mir meinen aktuellen Wissens-Graphen"* oder *"Analysiere die Zusammenhänge zu Thema X"*.
2. Die KI (das LLM) erkennt selbstständig anhand deiner Formulierung, dass sie ein Werkzeug benötigt.
3. Die KI führt im Hintergrund das Tool (z.B. das `cognee_visualization_tool`) aus.
4. **Das Ergebnis:** Du erhaeltst direkt oben im Chat-Verlauf keinen simplen Text, sondern bei Bedarf dynamische Elemente, z.B. strukturierte Hinweise, Datentabellen oder einen Link auf eine weiterfuehrende Ansicht.

**Warum ist das so gut?**
Es gibt keine Buttons, die du erst umständlich in der Oberfläche suchen musst. Das Chat-Fenster selbst wandelt sich dank der nativen Tools in ein dynamisches Dashboard, genau in dem Moment, wo du danach fragst.

---

## 🔧 Wo finde ich weitere Einstellungen?

### Admin-Panel

**Zugang:** Klicke auf dein **Profil-Icon** (oben rechts) → **Admin Panel**

**Was sehe ich dort?**
- **Verbindungen:** Backend-Services (LiteLLM, Cognee, SearXNG)
- **Modelle:** Verfügbare AI-Modelle
- **Einstellungen:** System-Konfiguration

---

## ❓ FAQ - Häufige Fragen

### "Warum sehe ich unter 'Modelle' 0 Modelle?"

**Das ist NORMAL!**

Die Seite "Modelle" zeigt nur **Workspace-Modelle** (custom Modelfiles, die du selbst erstellst).

**Backend-Modelle von LiteLLM** (wie "Eco 0.5B") findest du:
1. **Im Chat-Dropdown** (oben)
2. **Admin Panel → Verbindungen**

---

### "Wie sehe ich, ob mein Dokument verarbeitet wurde?"

**3 Visuelle Indikatoren:**

1. **Während Upload:**
   - Fortschrittsbalken
   - "1 Dokument wird verarbeitet..."

2. **Nach Upload:**
   - Grüner Text: "✅ 1 Dokument hochgeladen"
   - Dokument erscheint in der **Dokument-Liste** (Arbeitsbereich → Dokumente)

3. **Bei Fragen:**
   - Antwort zeigt: "📄 1 Quelle abgerufen"
   - Evtl. Zitat aus dem Dokument mit Seitenzahl

### "Ich klicke auf Abbrechen, aber es passiert nichts"

- Stelle sicher, dass der Upload noch im Status **processing** ist.
- Lade die Seite einmal neu (Cache-Busting ist aktiv, aber Browser können Assets cachen).
- Prüfe den Endpunkt `http://localhost:8090/api/ingest/status` auf den Statuswechsel zu `cancelling` oder `failed`.

---

### "Wie greife ich auf gespeichertes Wissen zu?"

**Option 1: Einfach fragen**
```
"Was weißt du über mich?"
"Erinnere dich an unser letztes Gespräch über [Thema]"
```

**Option 2: Dokument-Bibliothek**
1. **Sidebar** → **Arbeitsbereich**
2. **Dokumente** Tab
3. Hier siehst du alle hochgeladenen PDFs

**Option 3: Knowledge Graph (optional)**
- Ein visuelles Graph-Interface kann spaeter fuer Power-User sinnvoll sein.
- Fuer die normale Nutzung ist es **nicht noetig**: Fragen, Quellen und Memory laufen direkt im Chat.
- Wenn das Interface nicht verfuegbar ist, fehlt dir kein Kernfeature.

---

## 🧭 Womit wir bewusst stoppen

Fuer die aktuelle Produktstufe gilt:

- **Ja:** Dokumente verstehen, mehrere Dokumente vergleichen, Kontext behalten, Quellen sichtbar machen.
- **Nein:** separater Graph-Editor, graph-first Navigation, manuelle Wissensmodellierung, zusaetzliche Spezialoberflaechen fuer jede Ingest-Stufe.

Der Chat ist die Hauptoberflaeche. Docling und Cognee arbeiten im Hintergrund, damit die Nutzung fuer Enduser einfach bleibt.

---

## 🎯 Zusammenfassung: Was funktioniert JETZT

| Feature | Status | Wo zu finden | Visueller Indikator |
|---------|--------|--------------|---------------------|
| **Dokumente hochladen** | ✅ AKTIV | Büroklammer 📎 unten | "X Quellen abgerufen" |
| **Web-Suche** | ✅ AKTIV | Automatisch bei aktuellen Fragen | Quellenangaben |
| **Wissens-Speicher** | ✅ AKTIV | Automatisch | AI erinnert sich über Chats |
| **Multi-Dokument Q&A** | ✅ AKTIV | Mehrere PDFs hochladen | "X Quellen abgerufen" |
| **Knowledge Graph UI** | ⏳ OPTIONAL | Kein Kernbestandteil der Basisnutzung | - |
| **Bild-Generierung** | ⏳ GEPLANT | Noch nicht verfügbar | - |

---

## 🚀 Nächste Schritte

**Jetzt ausprobieren:**

1. **Öffne http://localhost:3000**
2. **Logge dich ein** (oder registriere dich)
3. **Starte einen neuen Chat**
4. **Teste die Features:**
   - Lade ein PDF hoch
   - Stelle Fragen zum Inhalt
   - Frage nach aktuellen Informationen (Web-Suche)
   - Speichere eine persönliche Info und teste Memory in einem neuen Chat

**Wenn diese vier Dinge sauber funktionieren, ist das Produkt fuer die aktuelle Phase vollstaendig genug.**

---

**Bei Problemen:**
- Prüfe, ob alle Services laufen: `docker compose ps`
- Logs ansehen: `docker compose logs open-webui`
- Hilfe: Siehe `docs/2_how-to/testing/MCP_Integration_Test_Guide.md`

---

### 🛡️ Resource Guardrails (Internal)
Das System ist für die stabilie Verarbeitung von Dokumenten bis zu 1000+ Seiten optimiert:
- **Speicher:** 12GB RAM Reservierung für OCR-Prozesse.
- **Timeout:** 1200 Sekunden (20 Min) Verarbeitungsfenster pro Datei.
- **Stabilität:** Automatischer Hintergrund-Retry bei Netzwerkfluktuationen.
