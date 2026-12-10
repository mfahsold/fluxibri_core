---
name: household-research
description: Recherchiere eine aktuelle Haushaltsfrage mit web_search und web_fetch und antworte nur aus den gelesenen Quellen. Nutze das bei Nachrichten, Wetter, Öffnungszeiten, Veranstaltungen oder allem, was sich seit dem Training geändert haben kann.
---

# Haushaltsrecherche

1. Eine knappe Suchanfrage: Ort, Thema und Jahr nur dann, wenn das Thema zeitgebunden ist.
2. `web_search` zuerst; bei unklaren Treffern `web_fetch` auf die beste URL.
3. Trenne Belegtes von eigener Einordnung: erst die Quelle, danach höchstens ein Satz „Aus meinem eigenen Wissen: …“.
4. Nenne die Quelle kurz (Titel oder Host).
5. Liefert die Suche nichts Belastbares: ein Satz, was nicht belegt werden konnte – keine erfundenen Namen, Zahlen oder Öffnungszeiten.

Keine Recherche behaupten, die nicht als Werkzeugergebnis vorliegt. Bei einer gewünschten längeren Ausarbeitung das Ergebnis mit `note_write` sichern und den Notiznamen nennen.
