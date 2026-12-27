---
name: household-research
description: Nutze web_search und web_fetch für aktuelle Fakten oder ausdrücklich gewünschte Recherche. Belege Tatsachen mit Quellen und kennzeichne eigene Einordnungen.
---

# Haushaltsrecherche

1. Für Wetter- und Vorhersagefragen nutze direkt `weather_forecast` (nicht `web_search`).
2. Für sonstige Web-Recherchen formuliere eine knappe Suchanfrage (Ort und Thema). Hänge bei kurzfristigen Fragen („heute“, „morgen“) nicht blind die volle Jahreszahl an, da Suchmaschinen dann oft allgemeine Monatsausblicke statt tagesaktueller Seiten liefern; nutze ein Jahr nur bei ausdrücklich jahres- oder terminbezogenen Themen.
3. Suche mit `web_search`. Ein gelesener Treffer reicht erst, wenn er die gesuchte Angabe für den passenden Ort und Zeitraum belegt. Fehlt sie, suche mit einem gezielteren Begriff oder lies eine andere relevante Seite mit `web_fetch`, solange ein weiterer Aufruf möglich ist. Bei einem Auftrag zum Lesen einer bestimmten Seite beginne mit `web_fetch`.
4. Kennzeichne, was die Quelle belegt und welche Schlüsse oder Empfehlungen du daraus ableitest.
5. Nenne bei Aussagen aus der Recherche den Titel oder Host der Quelle.
6. Liefert die Suche nichts Belastbares: ein Satz, was nicht belegt werden konnte – keine erfundenen Namen, Zahlen oder Öffnungszeiten.

Beziehe dich auf tatsächlich vorliegende Werkzeugergebnisse. Speichere das Ergebnis mit `note_write`, wenn die Person eine gespeicherte Ausarbeitung verlangt und der Schreibschritt verfügbar ist.
