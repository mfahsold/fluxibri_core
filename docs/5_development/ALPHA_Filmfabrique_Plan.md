---
title: "Alpha Deployment Plan - FilmFabrique"
summary: Plan für die erste Insel-PV-gestützte Fluxibri-Testinstallation in der FilmFabrique (Hamburg), inkl. Hardware, PV, Recht, Erfolgskriterien.
updated: 2025-12-01
---

# Alpha Deployment Plan – FilmFabrique

## Ziel
- Inbetriebnahme eines kleinen Fluxibri-Stacks (3 parallele Sessions: 2× Text, 1× Diffusion) auf **reiner Inselanlage** (keine Netzkopplung, keine Einspeisung), PV + Batterie lokal.
- Showcase für datensouveräne, energiearme KI in kreativem Umfeld (Postproduktion/VFX).

## Standort & Rahmen
- Ort: FilmFabrique, Hamburg (Mehrparteien-Gewerbehof).  
- Gebäude: Balkone/Innenhof verfügbar; Zustimmung Vermieter/WEG erforderlich.  
- Strom: Standard-230 V Steckdosen, Ferraris/Zweirichtungszähler prüfen.

## Technisches Setup (empfohlen)
- Compute: MSI EdgeXpert GB10 (240 W, 128 GB UM) **oder** Gebraucht-Duo RTX 3090 + 3060 (~670 W Peak).  
- PV (Insel): 2 kW DC, Inselwechselrichter 48 V, AC-Ausgang 230 V **ohne** Netzkopplung; **kein** Anschluss ans Hausnetz.  
- Speicher: 3–5 kWh LiFePO₄ 48 V, BMS integriert, für Abendbetrieb.  
- Netzwerk: K3s/Compose Hybrid; Services: API-Server, Orchestrator, Open WebUI, ComfyUI (Profil diffusion).  
- Energy Gating: Diffusion nur bei PV-Leistung >250 W **und** SoC >70 %; Text jederzeit.

### Insel-Hardware-BOM (Vorschlag)
- Wechselrichter: 1× 48 V Insel-WR, 2 kVA reine Sinus, integrierter MPPT 60 A, RCD/LS extern. Beispiele: Victron Multiplus II 48/3000/35‑32 oder Growatt SPF 3000TL‑LVM.  
- PV: 2× 1 kW Module (Süd/West verteilt) mit DC-Strings auf 48 V MPPT.  
- Batterie: 1× 3–5 kWh LiFePO₄ (48 V Rack/Wall), integriertes BMS, Sicherung/Trennschalter.  
- Schutz/Erdung: RCD Typ A 30 mA + LS 16 A, PE-Band zur Balkonhalterung (falls metallisch), Überspannung SPD Typ 2 AC/Typ 1+2 DC falls gefordert.  
- Kennzeichnung: Insel-Steckdosen rot beschriften („Inselnetz – kein Hausnetz“).

## Recht & Anmeldung (Inselbetrieb)
- **Reine Insel**: Keine Netzkopplung, kein MaStR-Eintrag, keine NB-Meldung.  
- Keine Steckverbindung ins Hausnetz; separate Insel-Steckdosen klar kennzeichnen (“Inselnetz – keine Netzeinspeisung”).  
- VDE 0100-551/712 beachten (Insel-Wechselrichter, Schutzorgane, RCD, Erdung).  
- Miet/WEG: Zustimmung vor Montage weiterhin nötig (Befestigung/Bau).  
- Versicherung: Gebäudeversicherung informieren (PV/Batterie, Inselbetrieb).

## Lieferumfang (Alpha)
- Hardware-BOM, WR-Export-Limit-Setting, MaStR-Registration Walkthrough.  
- Deployment nach [Deployment Playbook](../2_how-to/guides/Deployment_Playbook.md) Schrittfolge.  
- Docs-Paket: Schaltplan, Fotos, Zertifikate (VDE V 0126‑95), Export-Limit-Screenshot, MaStR-Bestätigung.

## Erfolgskriterien (30 Tage)
- Täglicher Betrieb ≥8h, >70 % der Token mit PV-Strom (Messung: Influx/Grafana + PV‑Meter).  
- P95 Text-Latenz <3 s, SDXL Bild <40 s bei Sonne, <60 s bei Netzbetrieb.  
- Keine NB-Rückfragen/Beanstandungen; MaStR-Eintrag verifiziert.  
- Nutzerzufriedenheit (>=4/5) in Kurzsurvey der FilmFabrique-Teams.

## Timeline (Kalenderwoche-basiert)
- KW49: Vermieter-/WEG-Zustimmung, Standortcheck, Insel-Standort (Balkon/Hof) festlegen.  
- KW50: PV- & Batterie-Montage, Inselwechselrichter in Betrieb, Schutzorgane/RCD prüfen.  
- KW51: Stack-Deployment (Compute + Services), Energy-Gating testen.  
- KW52: Lasttests, Monitoring/Grafana, Übergabe-Workshop.  
- KW01 (Buffer): Bugfix/Optimierung, Abschluss-Survey.

## Risiken & Mitigation
- Genehmigung verzögert → schriftliche Zustimmung vor Beschaffung.  
- Schlechtwetter/geringe PV → Batteriegröße 3–5 kWh, Diffusion tagsüber priorisieren.  
- Inselnetz-Überlast → Lasten staffeln, Power-Cap im Orchestrator setzen.  
- Lärmbelastung (GPU-Duo) → bevorzugt EdgeXpert oder Aufstellung im Nebenraum.

## Verantwortlichkeiten
- Fluxibri: Planung, Hardware, Software-Deployment, MaStR-Support, Export-Limit-Nachweis, Training.  
- FilmFabrique: Flächenfreigabe, Stromkreis-Zugang, Netzbetreiber-Kommunikation, Nutzer-Survey.

## Nächste Schritte (operativ, sofort umsetzbar)
1) Inselwechselrichter & Schutz  
   - Insel-WR auswählen (48 V, 2 kW DC, 230 V AC), RCD/LS prüfen; Beschaltung/PE/Erdung dokumentieren.  
   - Steckdosen/Inselkreise kennzeichnen (“Inselnetz – kein Hausnetz”).  
2) Batterie  
   - 3–5 kWh LiFePO₄ beschaffen, BMS/Fuse/Montage planen; SoC-Monitoring anbinden.  
3) Deployment-Check  
   - Compose/K3s Profile (api_server, orchestrator, openwebui, diffusion) trocken testen; `./fluxibri up` Smoke-Test.  
   - API-Check: `curl http://localhost:8100/v1/models`; Diffusion-Check: `curl http://localhost:7860/sdapi/v1/sd-models`.  
4) Monitoring-MVP  
   - PV-Leistung + Batterie-SoC + Token/sec in Influx/Grafana visualisieren; Zielmetrik: PV% der Tokens.  
5) Handover-Paket  
   - Schaltplan, Fotos, Insel-WR/Batterie-Zertifikate, Kennzeichnung Inselkreise, Kurzanleitung (Start/Stop, Laststaffelung), Kontaktliste Fluxibri/FilmFabrique.

## Ablagepfade (Repo-intern, vorzubereiten)
- `docs/ops/site/filmfabrique/`  
  - `wiring-diagram.pdf` (Insel-WR/Batterie/PE/RCD/LS)  
  - `export-limit-or-offgrid-note.txt` (Kurzvermerk „reine Insel, keine Netzkopplung“)  
  - `labels/inselnnetz-sticker.png` (Beschriftung)  
  - `photos/` (Montage, Steckdosen-Markierung, Batterie, WR)  
  - `handover.md` (Start/Stop, Laststaffelung, Notfallkontakte)
