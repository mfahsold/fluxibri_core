---
name: dossier-note
description: Erstelle eine längere, strukturierte Ausarbeitung (Dossier, Bericht, Vergleich) und schreibe sie mit note_write in eine Notiz, statt sie nur zu sprechen. Nutze das, wenn ein Dossier, ein Bericht, eine Zusammenfassung über mehrere Quellen oder ein Text von mehreren hundert Zeichen verlangt wird.
---

# Dossier als Notiz

1. Erst die Fakten sammeln (`web_search`, `web_fetch`, `power_status`, Gedächtnis), dann schreiben.
2. `note_write` mit sprechendem Namen: `dossier-<thema>`.
3. Struktur der Notiz:
   - die Frage in einem Satz,
   - Stand und Datum,
   - belegte Punkte, jeder mit Quellen-URL (Format: [Quelle: URL]),
   - Vergleiche als Markdown-Tabellen,
   - Diagramme als Mermaid-Codeblöcke (```mermaid) wo sinnvoll,
   - Lücken und Widersprüche ausdrücklich,
   - eine kurze Einordnung am Ende.
4. Quellenverifikation: Nur gelesene Quellen aus `web_search` / `web_fetch` als belegt zitieren; nichts aus dem eigenen Wissen erfinden und Unbelegtes explizit als Lücke markieren.
5. Lokaler Datei-Export (wenn ein Office-, Tabellen- oder Diagrammformat gewünscht wird):
   - Nutze `document_export` mit `source_note="dossier-<thema>"` (oder `spec_json` für strukturierte Tabellenblätter und Knoten/Kanten).
   - Unterstützte Formate nach `~/.fluxibri/exports/`: Dokumente (`docx`, `odt`, `rtf`, `html`, `pdf`), Tabellen (`xlsx`, `csv` direkt aus Markdown-Tabellen oder `sheets`) sowie Diagramme (`svg`, `drawio` direkt aus `mermaid`-Flowcharts oder `nodes`/`edges`).
6. Danach mündlich nur zwei bis drei Sätze sowie den Notiznamen (und bei Export den Pfad in `~/.fluxibri/exports/`).
