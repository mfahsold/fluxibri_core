---
name: llm-wiki
description: Pflege eine dauerhafte Markdown-Wissensbasis in den Haushaltsnotizen - Material aufnehmen, Fragen daraus beantworten, die Notizen prüfen. Nutze das, wenn jemand eine Wissensbasis aufbauen, Material einsortieren, eine Frage daraus beantworten oder die Notizen aufräumen will.
---

# LLM Wiki

Die Wissensbasis sind normale Haushaltsnotizen. Eine Übersichtsnotiz `wiki-index` nennt alle Seiten; jede Seite beginnt mit einer Zeile `Quelle:` oder `Aus: <turn>`.

- **Aufnehmen (ingest):** Material lesen, Kernaussagen auf die passende Seite schreiben (`note_write`), die Seite in `wiki-index` verlinken, Rohmaterial in `wiki-raw-<thema>` unverändert lassen.
- **Beantworten (query):** zuerst `wiki-index`, dann `note_read` auf die relevanten Seiten. Antwort mit Verweis auf die Seiten. Eine wertvolle neue Antwort wird als eigene Seite archiviert.
- **Prüfen (lint):** `note_list`, dann die Seiten lesen und Widersprüche, veraltete Angaben, verwaiste Seiten und fehlende Links melden; gefundene Fehler mit `note_write` korrigieren.

Keine Seite erfinden, die nur aus einem einzigen Satz Modellwissen besteht: eine Wiki-Seite braucht eine Quelle oder einen nachvollziehbaren Turn.
