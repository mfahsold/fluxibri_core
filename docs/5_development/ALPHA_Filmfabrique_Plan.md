---
title: "Alpha Deployment Plan - FilmFabrique"
summary: Plan für die erste Plug-in-PV-gestützte Fluxibri-Testinstallation in der FilmFabrique (Hamburg), inkl. Hardware, PV, Recht, Erfolgskriterien.
updated: 2025-12-01
---

# Alpha Deployment Plan – FilmFabrique

## Ziel
- Inbetriebnahme eines kleinen Fluxibri-Stacks (3 parallele Sessions: 2× Text, 1× Diffusion) mit vereinfachter Plug-in-PV (800 VA) und optional AC-Speicher.
- Showcase für datensouveräne, energiearme KI in kreativem Umfeld (Postproduktion/VFX).

## Standort & Rahmen
- Ort: FilmFabrique, Hamburg (Mehrparteien-Gewerbehof).  
- Gebäude: Balkone/Innenhof verfügbar; Zustimmung Vermieter/WEG erforderlich.  
- Strom: Standard-230 V Steckdosen, Ferraris/Zweirichtungszähler prüfen.

## Technisches Setup (empfohlen)
- Compute: MSI EdgeXpert GB10 (240 W, 128 GB UM) **oder** Gebraucht-Duo RTX 3090 + 3060 (~670 W Peak).  
- PV: 800 VA Mikrowechselrichter, 2 kW DC (2× 1 kW Module, Süd/West); Export-Limit 0 W oder 70 %.  
- Speicher (optional): AC-gekoppelt, steckbar, mit separater Meldung (MaStR + NB).  
- Netzwerk: K3s/Compose Hybrid; Services: API-Server, Orchestrator, Open WebUI, ComfyUI (Profil diffusion).  
- Energy Gating: Diffusion nur bei PV-Leistung >250 W; Text jederzeit.

## Recht & Anmeldung (DE 800 VA Plug-in)
- MaStR-Registrierung binnen 4 Wo nach Inbetriebnahme; Speicher als Einheit mit eintragen.  
- NB-Meldung entfällt ≤800 VA, trotzdem Export-Limit-Screenshot dokumentieren.  
- Zähler: Ferraris ok, mittelfristig 2RZ/Smart-Meter anfragen (für dynamische Tarife).  
- Miet/WEG: Zustimmung vor Montage einholen (Solarpaket 1 privilegiert, aber Nachweis nötig).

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
- KW49: Vermieter-/WEG-Zustimmung, Zählerfoto, Standortcheck.  
- KW50: PV-Montage, Export-Limit setzen, MaStR-Anmeldung starten.  
- KW51: Stack-Deployment (Compute + Services), Energy-Gating testen.  
- KW52: Lasttests, Monitoring/Grafana, Übergabe-Workshop.  
- KW01 (Buffer): Bugfix/Optimierung, Abschluss-Survey.

## Risiken & Mitigation
- Genehmigung verzögert → frühzeitige schriftliche Zustimmung; Alternativ-Aufbau als Demo (ohne Einspeisung) mit provisorischer Einspeisevermeidung.  
- Zählerwechsel nötig → Termin parallel zu Deployment anstoßen.  
- Schlechtwetter/geringe PV → Netzbetrieb zulassen, Diffusion zeitlich staffeln.  
- Lärmbelastung (GPU-Duo) → bevorzugt EdgeXpert oder Aufstellung im Nebenraum.

## Verantwortlichkeiten
- Fluxibri: Planung, Hardware, Software-Deployment, MaStR-Support, Export-Limit-Nachweis, Training.  
- FilmFabrique: Flächenfreigabe, Stromkreis-Zugang, Netzbetreiber-Kommunikation, Nutzer-Survey.
