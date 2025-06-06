---
title: LLM-freundliche Dokumentation
summary: Leitfaden für eine strukturierte, maschinenlesbare Dokumentation.
updated: 2025-06-06
---

> **Note**: English is the main project language. This guide is still in German and awaits translation. Contributions are welcome.
# LLM-freundliche Dokumentation

Dieser Leitfaden sammelt Ideen, wie wir die Projektunterlagen so aufbereiten können, dass sie sich besonders leicht von Sprachmodellen durchsuchen und verstehen lassen.

## 1. Klare Metadaten
- Jede Markdown-Datei erhält am Anfang einen YAML-Header (`---`) mit den Schlüsseln `title`, `summary` und `updated`.
- Tools können diese Informationen auslesen und beim Indexieren berücksichtigen.

## 2. Einheitliche Struktur
- Abschnitte folgen einer festen Reihenfolge: Ziel, Kontext, Umsetzung, weiterführende Links.
- Tabellen verwenden stets die gleiche Kopfzeile, damit Automatismen sauber parsen können.

## 3. Kurzzusammenfassungen
- Am Anfang jeder Datei steht eine prägnante Zusammenfassung (2–3 Sätze).
- Dies erleichtert Retrieval-Systemen, nur relevante Dokumente zu laden.

## 4. Automatischer Index
- Ein Skript (`scripts/gen_doc_index.py`) erzeugt aus allen Markdown-Dateien
  eine JSON-Liste mit Pfad sowie `title` und `summary` aus dem YAML-Header.
- Diese Datei kann der Context Builder direkt einlesen.

## 5. Beispiel für YAML-Header
```markdown
---
title: Dokumentation
summary: Übersicht über alle Konzepte und Guides.
updated: 2025-06-06
---
```

So lässt sich schnell ermitteln, wozu eine Datei gehört und wann sie zuletzt überarbeitet wurde.
