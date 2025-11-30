---
title: "Permit-Free PV Playbook (EU Focus)"
summary: How to size and register the largest plug-in PV + optional battery with minimal approval effort in DE/AT/CH/FR/BE/NL/LU.
updated: 2025-11-30
---

# Permit-Free PV Playbook (EU Focus)

Goal: Für Kunden ein möglichst großes, aber genehmigungsfreies bzw. vereinfachtes Balkonsolar-/Plug‑in‑Setup planen, das unsere KI-Knoten tagsüber speist und wenig Bürokratie erzeugt.

## 1) Quick Rules per Country (Stand 30.11.2025)

| Land | AC-Grenze (WR) | DC-Überbelegung | Registrierung/Meldung | Besonderheiten |
|---|---|---|---|---|
| DE | 800 VA | bis 2 kW (DIN VDE V 0126‑95) / 960 Wp bei Schuko | MaStR binnen 4 Wo; NB-Meldung entfällt ≤800 VA | Neue Produktnorm 12/2025; Speicher separat im MaStR |
| AT | 800 W Engpass | ~2 kW üblich | DSO-Anzeige ≥14 Tage vor Inbetriebnahme | Freischaltstelle (TOR Typ A) |
| CH | 600 W | 800–1000 W toleriert | EVU-Meldung Pflicht | Bewilligungsfrei, Anhebung wird diskutiert |
| FR | 800 W | bis 2 kW | CACSI bei Enedis vor Anschluss | Linky oft Pflicht; Null‑Injection empfohlen |
| BE | 800 VA (17.04.2025) | ~2 kW | DSO-Notification + Synergrid C10/11/C10/26 | Plug‑&‑Play mit Zertifizierung; 800 W Meterlimit in Diskussion |
| NL | ~600 Wp/Steckdose | 1–2 Module | Meldung beim Lieferanten; salderen aktiv | Eigene Gruppe nach NEN 1010 empfohlen |
| LU | 800 W akzeptiert | 1.6–2 kW | Anmeldung empfohlen | Keine bundeseinheitliche Regel, DSO dulden Plug‑in |

## 2) Design für „größtmöglich vereinfachte“ Anlage

1. **AC-Grenze einhalten:** Wähle einen 800 W (DE/AT/FR/BE/LU) bzw. 600 W (CH) Mikrowechselrichter mit 2 MPPT.  
2. **DC-Überbelegung nutzen:** Bestücke bis zum erlaubten DC-Limit (z. B. 2 kW in DE/FR, 1.6–2 kW in BE/LU, 1–1.2 kW in CH). Dadurch volle 800/600 W auch bei suboptimaler Einstrahlung.  
3. **Null-/Minimaleinspeisung:** Aktiviere Export-Limit (0 W oder 70 %) falls DSO/Linky/Smart-Meter das verlangt (FR, Teile BE/NL).  
4. **Steckdose & Schutz:** Dedizierter Stromkreis mit RCD (30 mA) empfohlen; Schuko in DE erlaubt, in NL laut NEN 1010 eigener Kreis sinnvoll; in BE/FR bevorzugt Wieland/ feste Einspeisesteckdose.  
5. **Zähler prüfen:** DE Ferraris darf vorübergehend bleiben, aber Zweirichtungszähler mittelfristig sinnvoll; FR oft Linky Pflicht; BE/NL/AT/CH je nach DSO-Vorgabe.  
6. **Speicher vorsichtig einplanen:** In DE immer im MaStR + beim Netzbetreiber melden; andernorts nach DSO-Richtlinie. Hybridwechselrichter können die „plug-in“-Vereinfachung aufheben → getrennten AC-gekoppelten Speicher (notfalls steckbar, aber mit DSO-Meldung) bevorzugen.  
7. **Statik & Brandschutz:** Balkontraglast, Geländerbefestigung, Kabelwege dokumentieren; Feuerwehrfreihalteflächen respektieren.  
8. **Miet-/WEG-Zustimmung:** In DE privilegiert, aber Zustimmung einholen; in FR/BE/NL/LU/AT/CH bleibt Zustimmungspflicht.  
9. **Versicherung:** Wohngebäude-/Haftpflicht informieren; Nachweis der Normkonformität (VDE-AR-N 4105, Synergrid C10/11 etc.) ablegen.  
10. **Dokumentation beilegen:** Schaltplan, Wechselrichter-Zertifikat, Registrierungsbestätigung (MaStR/CACSI/DSO), Fotos der Montage.

## 3) Schrittfolgen nach Land (Kurz-Checkliste)

**Deutschland (≤800 W / 2 kW DC)**  
1) Wechselrichter 800 W, 2 kW Module, RCD-Stromkreis.  
2) MaStR-Eintrag binnen 4 Wochen.  
3) Optional DSO-Info bei Speicher oder Export-Limit.  
4) Zweirichtungszähler anfragen, falls noch Ferraris.  

**Österreich (≤800 W)**  
1) DSO-Anzeige ≥14 Tage vorher (Formblatt).  
2) Nachweis TOR Typ A/Konformität beilegen.  
3) Inbetriebnahme nach Frist, Fotos/Seriennummern archivieren.  

**Schweiz (≤600 W)**  
1) EVU-Meldung online; Seriennummer WR/Module.  
2) 600 W Inverter, 800–1000 W DC ok; Export-Limit falls gefordert.  

**Frankreich (≤800 W / 2 kW DC)**  
1) CACSI bei Enedis (Online) vor Inbetriebnahme.  
2) Linky prüfen/beantragen; Null-Einspeisung aktivieren falls verlangt.  
3) Versicherung informieren.  

**Belgien (≤800 VA)**  
1) DSO-Notification; Synergrid C10/11 Zertifikat hochladen.  
2) Anti-injection ggf. setzen (Wallonie Prosumer-Tarif vermeiden).  

**Niederlande (~600 Wp pro Steckdose)**  
1) Lieferant/DSO melden, salderen bleibt.  
2) Eigener Stromkreis (NEN 1010) empfohlen; max. 1–2 Module pro Kreis.  

**Luxemburg (≤800 W akzeptiert)**  
1) DSO informieren (empfohlen), Zertifikate beilegen.  
2) Export-Limit falls vom DSO gefordert.  

## 4) Was nicht „vereinfachtes Verfahren“ ist

- Hybridwechselrichter mit fixer Netzeinspeisung >800/600 W.  
- Mehrere 800 W‑Geräte an einem Zählpunkt ohne DSO-Zustimmung.  
- Parallele Phasenverteilung >800/600 W je Phase ohne Genehmigung.  
- Fixverdrahtete Anlagen ohne Steckverbindung (zählt als normale PV-Anlage).  
- Speicher-Nachrüstung ohne Meldung (DE: MaStR + DSO).  
- Insel + Netzbezug (Umschalter): Wenn eine feste Umschalt-/Transfer-Lösung besteht, die den Verbraucher wahlweise ans Hausnetz oder ans Inselnetz hängt, gilt dies **nicht** als „echte Insel“. Bei möglicher Netzwiederzuschaltung greifen die normalen Meldepflichten (DE: MaStR; FR: CACSI; BE: DSO-Notification), auch bei 0 W Nulleinspeisung.

## 5) Nutzen für Fluxibri-Angebote

- **Standardangebot**: 800 W (DE/AT/FR/BE/LU) bzw. 600 W (CH) Mikrowechselrichter, DC bis 2 kW (Land abhängig), Export-Limit, MaStR/DSO Registrierung inklusive.  
- **Option Batterie**: AC-gekoppelter Speicher mit eigener DSO-Meldung; bleibt steckbar, vermeidet Hybridwechselrichter-Pflicht.  
- **Dokupaket**: Registrierungsbelege, Zertifikate, Fotos, Stromkreis-Doku → reduziert Rückfragen bei Versicherung/DSO.  
- **Energy-Aware Scheduling**: Diffusion/Big-LLM nur freigeben, wenn PV-Leistung >250 W (Parameter im Orchestrator hinterlegen).

## 6) Rechtsgrundlagen & Definitionen (kompakt)

- **Balkoneinspeisung (DE)**: bis 800 VA, bis 2 kW DC (VDE V 0126‑95:2025‑12); MaStR binnen 4 Wo, NB-Meldung entfällt.  
- **Null-Einspeisung (FR)**: CACSI-Pflicht auch bei 0 W Export; Linky meist erforderlich.  
- **Plug‑and‑Play Belgien**: 800 VA seit 17.04.2025; Synergrid C10/11/C10/26 Zertifizierung + DSO-Notification.  
- **Schweiz**: 600 W Limit; EVU-Meldung obligatorisch; politische Diskussion zur Anhebung.  
- **Echte Inselanlage**: nur ohne feste Netzverbindung; Umschalter/Transfer = meldepflichtige Nulleinspeiser (DE MaStR, FR CACSI, BE DSO).  
- **Batterien**: DE MaStR + ggf. DSO-Meldung; andere Länder nach DSO-Vorgabe.  
- **Dynamische Strompreise**: Smart‑Meter nötig; für Plug‑in freiwillig, lohnt zur Eigenverbrauchsoptimierung.

## 7) Quellen (Stand 30.11.2025)

- DE: Solarpaket 1, BMWK/BNetzA FAQs; VDE V 0126‑95:2025‑12; VDE‑AR‑N 4105; MaStR.  
- AT: E‑Control Leitfaden „Steckerfertige PV“; TOR Typ A.  
- CH: Pronovo/EVU Merkblätter (600 W, Meldepflicht).  
- FR: Enedis CACSI Leitfaden (autoconsommation sans injection, 800 W/2 kW).  
- BE: Synergrid C10/11/C10/26; DSO‑Notification (Ores/Fluvius/RESA).  
- NL: NEN 1010, Lieferantenmeldung, salderen‑Regel.  
- LU: DSO‑Hinweise (800 W akzeptiert, Anmeldung empfohlen).
