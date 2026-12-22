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
4. Quellenverifikation: URLs mit source_verify.check_url() prüfen vor dem Schreiben.
5. Mermaid-Diagramme: flowchart, comparison_table, timeline, mindmap aus fluxibri.mermaid.
4. Danach mündlich nur zwei bis drei Sätze und der Notizname.
5. Nichts als belegt darstellen, was nur aus dem eigenen Wissen stammt; Unbelegtes als Lücke markieren.
