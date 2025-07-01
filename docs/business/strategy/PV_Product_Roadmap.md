---
title: PV Product Roadmap
summary: Engineering tasks to deliver the solar + AI platform
updated: 2025-12-12
---

A hummingbird peers into each circuit, mapping sunshine to software.

For background see [Fluxibri Intelligent Solar Integration](Fluxibri_Intelligent_Solar.md) and the detailed German concept [Fluxibri: Intelligente Stromerzeugung](../community_pv/Fluxibri_PV_Concept_Paper.md).
This roadmap expands on the strategic PV cases. It outlines concrete engineering work needed for a
production-grade Fluxibri package that unites solar hardware with edge AI.

## Hardware integration

- Package reference kits for each scenario (non-profit, SME, home, retrofit).
- Design a CE-compliant edge box with modular I/O (Modbus, LoRaWAN, Wi‑Fi).
- Define bill of materials for PV installers and estimate BOM cost.

## Core software features

- Modular driver framework: inverter, battery and sensor plugins
  - Start with Modbus/TCP and plan for RS485 and Sunspec.
- Forecast-aware scheduler for compute jobs and battery charging.
- Local dataset collector with export to the community portal.

## Energy sharing groundwork

- Prototype a lightweight ledger for kWh accounting between neighbours.
- Explore regulatory constraints for peer energy trade in DE/AT/CH.

## Compliance and security

- Document CE/EMC requirements for the edge box.
- Research data privacy obligations when logging household consumption.

Takeaway: shipping a polished PV+AI product requires reliable hardware kits, versatile drivers and
clear compliance guidance. Each bullet can evolve into backlog tasks as we refine the design.

