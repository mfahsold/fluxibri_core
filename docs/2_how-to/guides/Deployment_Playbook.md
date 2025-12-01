---
title: "Deployment Playbook - Fluxibri Stack"
summary: Step-by-step setup for K3s/Compose, models, energy-aware settings, and plug-in-PV compliance.
updated: 2025-11-30
---

# Deployment Playbook (Quick Path)

Ziel: In <1 Tag eine kleine Fluxibri-Installation (3 parallele Sessions) mit vereinfachter Plug-in-PV (800 VA / 600 W CH) aufsetzen.

## 1) Basissetup wählen
- **Option A (leise, effizient)**: MSI EdgeXpert GB10 (240 W), 128 GB UM.  
- **Option B (budget)**: Gebraucht-Duo RTX 3090 + 3060 (~670 W Peak).  
- **Option C (CPU-only)**: Threadripper PRO Small Stack (≤3 Sessions).

## 2) Infrastruktur
- K3s oder Docker Compose (je nach Profil).  
- Pull Models: `llmd-micro/small/big`, `llmd-diffusion` (nur mit GPU).  
- Energy-aware Parameter setzen: Diffusion nur freigeben bei PV >250 W.  
- Config: `.env`/`.env.local` gemäß Viper-Hierarchie; keine zusätzlichen `.env`-Dateien anlegen.

## 3) Plug-in-PV & Recht (verbindet mit Playbook)
- AC-Grenze einhalten (DE/AT/FR/BE/LU 800 VA, CH 600 W, NL ~600 Wp/Steckdose).  
- Export-Limit aktivieren (0 W/70 % je nach DSO).  
- Registrierung:
  - DE: MaStR binnen 4 Wo, Speicher separat.  
  - AT: DSO-Anzeige ≥14 Tage vorher.  
  - CH: EVU-Meldung 600 W.  
  - FR: CACSI vor Inbetriebnahme, Linky prüfen.  
  - BE: DSO-Notification + Synergrid C10/11/C10/26.  
  - NL: Lieferantenmeldung, eigene Gruppe empfohlen.  
  - LU: Anmeldung empfohlen (DSO akzeptiert 800 W).
- Detailtabelle siehe `PV_Permit_Free_Playbook.md`.

## 4) Export-Limit / Null-Injection (Kurz)
- WR-WebUI oder App: Limit auf 0 W (FR, BE häufig), sonst 70 % / 800 W je Land.  
- Log Screenshot + Seriennummer für DSO/Versicherung ablegen.  
- Bei Umschalter (Insel+Netz) immer als Nulleinspeiser anmelden.

## 5) Tests
- Stack hoch: `./fluxibri up` (oder Compose Profile).  
- API: `curl http://localhost:8100/v1/models`.  
- Diffusion (wenn GPU): `curl http://localhost:7860/sdapi/v1/sd-models`.  
- Energy gating: Trigger Diffusion bei PV <250 W -> sollte blocken.

## 6) Docs & Übergabe
- Registrierungsbelege (MaStR/CACSI/DSO), Zählerstatus, Export-Limit-Screenshot.  
- Hinterlege in `/docs/ops/site/<kunde>/` (falls vorhanden).  
- Verweise in Angebot/SoW: „PV_Permit_Free_Playbook“ + „Deployment Playbook“.

## 7) Quick-Checkliste Alpha FilmFabrique (Inselbetrieb)
- Insel-WR 48 V / 230 V wählen, RCD/LS prüfen; Insel-Steckdosen markieren („Inselnetz – kein Hausnetz“).  
- Batterie 3–5 kWh LiFePO₄ mit BMS/Fuse; SoC-Monitoring anbinden.  
- Keine MaStR/NB-Anmeldung (reine Insel), aber Vermieter/WEG-Zustimmung dokumentieren.  
- Smoke-Tests: API (`/v1/models`), Diffusion (`/sdapi/v1/sd-models`), Energy-Gating (nur erlauben bei PV >250 W und SoC >70 %).  
- Handover: Schaltplan, Fotos, WR/Batterie-Zertifikate, Kennzeichnung Inselkreise, Start/Stop-Kurzanleitung, Kontaktliste.
