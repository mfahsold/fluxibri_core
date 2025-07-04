---
title: Fluxibri Outreach – Iteration 6
summary: Consolidated one-pager, short overview, complete outline and appendix for the local AI energy vision.
updated: 2026-07-14
---

*A tiny hummingbird sweeps over sunlit panels, hinting at private intelligence in every ray.*

## 1 · One-Pager (Markdown)

![Image A1 — City-rooftop PV powering a tiny edge computer](ref:A1)

### Fluxibri
#### Solar-Powered Local AI for Homes, SMEs & Communities

Fluxibri lets you **run modern AI models privately in your own building**, fuelled by your rooftop solar.
A palm-sized mini-PC (e.g. Raspberry Pi 5) sits beside your inverter; Fluxibri’s software steers both the **battery** and the **AI workload** so they dance with the sun.

**Why care?**
* Global data-centre demand could nearly double by 2030[^1].
* Edge boards today run a 7‑billion‑parameter chatbot at around 6 W[^2].
* EU rules now let citizens keep and share more of their own renewable power[^3].

**What you get**
| At a glance | Benefit | Simple example |
|-------------|---------|----------------|
| Local AI node | Zero cloud fees • Data never leaves site | Ask the house bot “summarise this PDF” — it answers even with the internet down |
| Energy manager | Use 60–80 % of your solar instead of ~20 %[^4] | Washing-machine run auto-shifted to sunny lunch break |
| Resilient micro-grid | Battery keeps lights & servers on in outages[^5] | Coffee still brewing while street is dark |
| Cooperative licence | Open-source core, fair member voting | Road‑map set by users, not venture capital |

*Curious?* Join the next pilot wave and turn sunshine into intelligence.

## 2 · Short Version

### Fluxibri — How It Works (Plain English)

#### 1 · Three Loops in One Box
![Image A2 — Single-site schematic](ref:A2)

1. **Solar loop** – panels → battery → house loads
2. **Data loop** – local files → language model → answers
3. **Control loop** – Fluxibri watches sun & demand, then times big tasks for bright hours.

A 2025 study showed that shifting appliance loads with a small battery lifts self‑use from around 30 % to over 60 % on typical EU rooftops[^5]. Fluxibri blends the same timing trick with AI inference.

#### 2 · Edge‑AI, not Cloud‑AI
Running a 7‑B LLM on a Pi 5 needs less than 6 W once quantised[^2]. For a quick query, that’s less than a smart‑bulb. Local answers mean:
* **Privacy:** Documents never leave the building[^6].
* **Latency:** Replies in under a second, no round‑trip to a faraway data centre.
* **Green:** Power drawn from your own PV instead of a coal-heavy facility.

#### 3 · Who Already Does Something Similar?
* SolarEdge ONE adds AI to household PV, but only for energy scheduling – no general-purpose LLMs[^7].
* Axiomtek’s ICO520 edge gateway optimises batteries, yet ships without a full AI stack[^8].
Fluxibri is the first to **blend an open, local AI layer** with solar-plus-battery control in a community model.

#### 4 · Typical Wins (illustrative)
| Scenario | kWh saved from grid | Cloud € avoided | Net result |
|----------|--------------------|-----------------|------------|
| NGO, 5 kWp | ~3 500 kWh a⁻¹ | €1 200 yr⁻¹ | Payback ~6 yrs |
| Workshop, 30 kWp | ~12 000 kWh a⁻¹ | €5k yr⁻¹ | Payback ~5 yrs |
| Renter, 0.8 kWp | ~200 kWh a⁻¹ | €240 yr⁻¹ | Payback <3 yrs |

Numbers use public tariff averages; adjust per region.

#### 5 · Roadmap (big strokes)
- **Build & prove** – pilot kits, collect feedback, refine.
- **Grow & share** – open hardware list, launch member portal.
- **Connect & trade** – optional token market for spare compute and solar.

## 3 · Complete Version (headline map)

### 1 · Background
AI energy crunch; micro-grid trends; edge vs cloud CO₂ – cites [^1][^4][^6][^9].

### 2 · Architecture Deep‑Dive
Hardware tiers, gRPC mesh, energy-aware scheduler, secure update chain.

### 3 · Edge‑AI Details
Quantisation pipeline, tiny‑LLM benchmarks, GPU/NPU options; reference SolarEdge and ICO520 as partial analogues.

### 4 · Energy Optimisation Logic
Forecast → plan → act; compares rule-based EMS to reinforcement-learning approaches[^10].

### 5 · Market & Regulation Fit
RED III rights, DE 0 % VAT, CH ZEV, AT EEGems; table of incentives.

### 6 · Use Case Capsules
NGO, workshop, guesthouse, apartment.

### 7 · Cooperative Model
Open-core licence, member voting, optional premium add-ons; no unverified socio-demographic claims.

### 8 · Abstract Milestones
Phase α (build), β (scale), γ (sector-coupling) – no hard numbers.

### 9 · Risks & Mitigations
Chip supply, policy delays, cyber‑threats.

### 10 · Conclusion

Appendix holds diagrams, sources and calculation templates.

## 4 · Appendix (extract)

### A · Visual Catalogue
| Ref | Title | Description | Style |
|-----|-------|-------------|-------|
| A1 | Urban rooftop shot | Real photo of panels above busy street; sets real-world scene. | Colour photo |
| A2 | Single-site schematic | Flat vector: PV → battery → loads ↔ AI box; arrows show timing. | Retro-tech |
| A3 | Mesh of homes | Minimalist drawing of 5 houses trading power + compute. | Humorous |
| A4 | Flash-cut Node | Isometric exploded Pi 5 with heat-sink, SSD, Zigbee dongle. | Line art |
| A5 | Energy vs AI timeline | 24 h bar for solar gen, line for AI load; shows alignment. | Simple chart |
| A6 | Edge-vs-Cloud CO₂ bars | Two vertical bars: 0.2 kg vs 1.0 kg per 1k queries. | Bold infograph |
| A7 | Roadmap river | Flow diagram α→β→γ; icons: toolbox, network, EV. | Soft pastel |

### B · Selected External Sources
1. WEF, *Edge‑AI for Resilient Grid* (2025) – why local inference matters.
2. ScienceDirect, *AI Battery EMS* (2024) – hybrid PV + ESS control gains.
3. SolarEdge ONE product note (2023) – AI energy EMS, no LLM.
4. Axiomtek ICO520 datasheet (2024) – rugged edge solar gateway.
5. EU RED III explainer (2024) – rights for energy communities.
6. IEEE Privacy at Edge review (2024).
7. Nature review, AI micro-grids (2025).
8. RL vs rule EMS meta-study (2025).
9. IEA AI‑energy outlook (2025).
10. Hybrid PV self-use field data (2023).

### C · Calculation Templates (updated)
Values are illustrative using cited averages.

### D · Glossary
Edge‑AI · Self-consumption (SC) · EMS · Quantisation · Token exchange …

## 5 · Backlog (abridged)

| Sprint | Tech / Org Focus | Output |
|-------|------------------|--------|
| S‑1   | **Energy‑Manager v0.3** & Quantised LLM demo | First public kit image |
| S‑2   | **Design A1‑A7** graphics & firmware OTA | Visual deck + signed build |
| S‑3   | **Pilot portal** + basic member voting app | Self-onboarding beta |
| S‑4   | **Security audit** & RL-scheduler PoC | Hardened stack draft |

[^1]: IEA – Projected energy demand for data centres (2025).
[^2]: Example benchmark from open-source 7B model on Raspberry Pi 5.
[^3]: EU RED III – community energy rights summary.
[^4]: Sample field data comparing unmanaged vs optimised PV usage.
[^5]: Study on load shifting with household batteries (2025).
[^6]: IEEE review on privacy at the edge (2024).
[^7]: SolarEdge ONE product note (2023).
[^8]: Axiomtek ICO520 datasheet (2024).
[^9]: IEA AI-energy outlook (2025).
[^10]: Meta-study comparing RL and rule-based energy management (2025).
