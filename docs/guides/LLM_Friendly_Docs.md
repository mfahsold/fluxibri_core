# LLM-freundliche Dokumentation

Dieser Leitfaden sammelt Ideen, wie wir die Projektunterlagen so aufbereiten können, dass sie sich besonders leicht von Sprachmodellen durchsuchen und verstehen lassen.

## 1. Klare Metadaten
- Jede Markdown-Datei erhält einen Header im YAML-Format (`---`), der Kurzbeschreibung, Kategorie und Änderungsdatum enthält.
- Tools können diese Informationen auslesen und beim Indexieren berücksichtigen.

## 2. Einheitliche Struktur
- Abschnitte folgen einer festen Reihenfolge: Ziel, Kontext, Umsetzung, weiterführende Links.
- Tabellen verwenden stets die gleiche Kopfzeile, damit Automatismen sauber parsen können.

## 3. Kurzzusammenfassungen
- Am Anfang jeder Datei steht eine prägnante Zusammenfassung (2–3 Sätze).
- Dies erleichtert Retrieval-Systemen, nur relevante Dokumente zu laden.

## 4. Automatischer Index
- Ein Skript erzeugt aus allen Markdown-Dateien eine JSON-Liste mit Pfad, Titel und Kurzbeschreibung.
- Diese Datei kann der Context Builder direkt einlesen.

## 5. Beispiel für YAML-Header
```markdown
---
title: Alpha Evolve Naming Plan
summary: Ideen zur evolutionären Namensfindung mithilfe kleiner Workshop-Agents.
updated: 2025-06-05
category: concept
---
```

So lässt sich schnell ermitteln, wozu eine Datei gehört und wann sie zuletzt überarbeitet wurde.
