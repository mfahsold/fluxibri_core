*A tiny hummingbird sweeps over sunlit panels, hinting at private
intelligence in every ray.*

# # 1 · One-Pager (Markdown)

# ## Fluxibri

# ### Solar-Powered Local AI for Homes, SMEs & Communities

Fluxibri lets you **run modern AI models privately in your own
building**, fuelled by your rooftop solar. A palm-sized mini-PC
(e.g. Raspberry Pi 5) sits beside your inverter; Fluxibri's software
steers both the **battery** and the **AI workload** so they dance with
the sun.

**Why care?** \* Global data-centre demand could nearly double by
2030[^1]. \* Edge boards today run a 7‑billion‑parameter chatbot at
around 6 W[^2]. \* EU rules now let citizens keep and share more of
their own renewable power[^3].

**What you get** \| At a glance \| Benefit \| Simple example \|
\|-------------\|---------\|----------------\| \| Local AI node \| Zero
cloud fees • Data never leaves site \| Ask the house bot "summarise this
PDF" --- it answers even with the internet down \| \| Energy manager \|
Use 60--80 % of your solar instead of \~20 %[^4] \| Washing-machine run
auto-shifted to sunny lunch break \| \| Resilient micro-grid \| Battery
keeps lights & servers on in outages[^5] \| Coffee still brewing while
street is dark \| \| Cooperative licence \| Open-source core, fair
member voting \| Road‑map set by users, not venture capital \|

*Curious?* Join the next pilot wave and turn sunshine into intelligence.

# # 2 · Short Version

# ## Fluxibri --- How It Works (Plain English)

# ### 1 · Three Loops in One Box

1.  **Solar loop** -- panels → battery → house loads
2.  **Data loop** -- local files → language model → answers
3.  **Control loop** -- Fluxibri watches sun & demand, then times big
    tasks for bright hours.

A 2025 study showed that shifting appliance loads with a small battery
lifts self‑use from around 30 % to over 60 % on typical EU rooftops[^6].
Fluxibri blends the same timing trick with AI inference.

# ### 2 · Edge‑AI, not Cloud‑AI

Running a 7‑B LLM on a Pi 5 needs less than 6 W once quantised[^7]. For
a quick query, that's less than a smart‑bulb. Local answers mean: \*
**Privacy:** Documents never leave the building[^8]. \* **Latency:**
Replies in under a second, no round‑trip to a faraway data centre. \*
**Green:** Power drawn from your own PV instead of a coal-heavy
facility.

# ### 3 · AI‑Service Trends & Delivery

-   Edge AI set to grow over **40 % CAGR** through 2028, driven by
    privacy and latency demands[^9].
-   "LLM‑Pi" research demonstrates 7‑B models at **6 W** on a Pi 5 after
    quantisation[^10].
-   Copilot‑style plug‑in stacks let local bots talk to MS 365, Notion
    and Google Drive[^11].
-   Retrieval‑Augmented Generation works on a tiny vector DB using
    **2 GB RAM**[^12].
-   The final EU AI Act encourages on‑prem inference to guarantee data
    sovereignty[^13].

# ### 4 · Who Already Does Something Similar?

-   SolarEdge ONE adds AI to household PV, but only for energy
    scheduling -- no general-purpose LLMs[^14].
-   Axiomtek's ICO520 edge gateway optimises batteries, yet ships
    without a full AI stack[^15]. Fluxibri is the first to **blend an
    open, local AI layer** with solar-plus-battery control in a
    community model.

# ### 5 · Typical Wins (illustrative)

  Scenario           kWh saved from grid   Cloud € avoided   Net result
  ------------------ --------------------- ----------------- -----------------
  NGO, 5 kWp         \~3 500 kWh a⁻¹       €1 200 yr⁻¹       Payback \~6 yrs
  Workshop, 30 kWp   \~12 000 kWh a⁻¹      €5k yr⁻¹          Payback \~5 yrs
  Renter, 0.8 kWp    \~200 kWh a⁻¹         €240 yr⁻¹         Payback \<3 yrs

Numbers use public tariff averages; adjust per region.

# ### 6 · Roadmap (big strokes)

-   **Build & prove** -- pilot kits, collect feedback, refine.
-   **Grow & share** -- open hardware list, launch member portal.
-   **Connect & trade** -- optional token market for spare compute and
    solar.

# # 3 · Complete Version (headline map)

# ## 1 · Context & Motivation

AI energy crunch; micro‑grid trends; edge vs cloud CO₂ -- cites
[^16][^17][^18][^19].

# ## 2 · Market Trends in AI Service Delivery

Edge‑AI CAGR and the SaaS‑to‑local shift[^20][^21][^22].

# ## 3 · System Architecture

Hardware tiers, gRPC mesh, energy‑aware scheduler and secure update
chain.

# ## 4 · AI‑Service Layer Deep‑Dive

-   Model zoo (3‑B → 13 B) and quantisation tech[^23]
-   Plug‑in framework linking MS 365 and Notion[^24]
-   RAG on edge with a lite vector DB (2 GB footprint)[^25]

# ## 5 · Energy Optimisation Engine

Forecast → plan → act; compares rule‑based EMS to reinforcement‑learning
approaches[^26].

# ## 6 · Competitor Landscape & Positioning

Includes 1KOMMA5°, Groq and Huawei gateways.

# ## 7 · Economic & Environmental Impact

# ## 8 · Governance & Business Model

Open‑core licence, member voting, optional premium add‑ons.

# ## 9 · Risks & Mitigations

Chip supply, policy delays and AI Act compliance track[^27].

# ## 10 · Conclusion & Next Steps

Appendix holds diagrams, sources and calculation templates.

# # 4 · Appendix (extract)

# ## A · Visual Catalogue

  ------------------------------------------------------------------------
  Ref         Title           Description                  Style
  ----------- --------------- ---------------------------- ---------------
  A1          Urban rooftop   Real photo of panels above   Colour photo
              shot            busy street; sets real-world 
                              scene.                       

  A2          Single-site     Flat vector: PV → battery →  Retro-tech
              schematic       loads ↔ AI box; arrows show  
                              timing.                      

  A3          Mesh of homes   Minimalist drawing of 5      Humorous
                              houses trading power +       
                              compute.                     

  A4          Flash-cut Node  Isometric exploded Pi 5 with Line art
                              heat-sink, SSD, Zigbee       
                              dongle.                      

  A5          Energy vs AI    24 h bar for solar gen, line Simple chart
              timeline        for AI load; shows           
                              alignment.                   

  A6          Edge-vs-Cloud   Two vertical bars: 0.2 kg vs Bold infograph
              CO₂ bars        1.0 kg per 1k queries.       

  A7          Roadmap river   Flow diagram α→β→γ; icons:   Soft pastel
                              toolbox, network, EV.        

  D2          Inside-node     Containers: Energy-Mgr, LLM, Line art
              plug-in stack   RAG, Office plug-ins         

  C1          EMS↔LLM overlap Competitive message          Simple chart
              Venn                                         

  C2          Edge-Power      Pi 5 vs Jetson vs Groq       Bold infograph
              ladder          energy bars                  
  ------------------------------------------------------------------------

# ## B · Selected External Sources

1.  WEF, *Edge‑AI for Resilient Grid* (2025) -- why local inference
    matters.
2.  ScienceDirect, *AI Battery EMS* (2024) -- hybrid PV + ESS control
    gains.
3.  SolarEdge ONE product note (2023) -- AI energy EMS, no LLM.
4.  Axiomtek ICO520 datasheet (2024) -- rugged edge solar gateway.
5.  EU RED III explainer (2024) -- rights for energy communities.
6.  IEEE Privacy at Edge review (2024).
7.  Nature review, AI micro-grids (2025).
8.  RL vs rule EMS meta-study (2025).
9.  IEA AI‑energy outlook (2025).
10. Hybrid PV self-use field data (2023).
11. *Wevolver Edge AI Report 2025* -- projects \>40 % CAGR for on‑device
    AI through 2028.
12. *arXiv 2504.02118 "LLM‑Pi"* -- 7‑B model runs at 6 W on
    Raspberry Pi 5.
13. *Microsoft Copilot Architecture docs* -- plug‑in framework for
    MS 365.
14. *Pinecone blog 2024: "RAG on Raspberry Pi"* -- vector DB with 2 GB
    RAM.
15. *EU AI Act final text (Dec 2024)* -- Article 6b encourages local
    inference.

# ## C · Calculation Templates (updated)

Values are illustrative using cited averages.

# ## D · Glossary

Edge‑AI · Self-consumption (SC) · EMS · Quantisation · Token exchange
...

# # 5 · Backlog (abridged)

  ------------------------------------------------------------------------
  Sprint          Tech / Org Focus                       Output
  --------------- -------------------------------------- -----------------
  S‑1             **Energy‑Manager v0.3** & Quantised    First public kit
                  LLM demo                               image

  S‑2             **Design A1‑A7** graphics & firmware   Visual deck +
                  OTA                                    signed build

  S‑3             **Pilot portal** + basic member voting Self-onboarding
                  app                                    beta

  S‑4             **Security audit** & RL-scheduler PoC  Hardened stack
                                                         draft
  ------------------------------------------------------------------------

[^1]: IEA -- Projected energy demand for data centres (2025).

[^2]: Example benchmark from open-source 7B model on Raspberry Pi 5.

[^3]: EU RED III -- community energy rights summary.

[^4]: Sample field data comparing unmanaged vs optimised PV usage.

[^5]: Study on load shifting with household batteries (2025).

[^6]: Study on load shifting with household batteries (2025).

[^7]: Example benchmark from open-source 7B model on Raspberry Pi 5.

[^8]: IEEE review on privacy at the edge (2024).

[^9]: Wevolver Edge AI Report 2025.

[^10]: arXiv 2504.02118 "LLM-Pi" benchmark.

[^11]: Microsoft Copilot architecture documentation.

[^12]: Pinecone blog on RAG with Raspberry Pi.

[^13]: EU AI Act final text, Article 6b.

[^14]: SolarEdge ONE product note (2023).

[^15]: Axiomtek ICO520 datasheet (2024).

[^16]: IEA -- Projected energy demand for data centres (2025).

[^17]: Sample field data comparing unmanaged vs optimised PV usage.

[^18]: IEEE review on privacy at the edge (2024).

[^19]: IEA AI-energy outlook (2025).

[^20]: Wevolver Edge AI Report 2025.

[^21]: Microsoft Copilot architecture documentation.

[^22]: EU AI Act final text, Article 6b.

[^23]: arXiv 2504.02118 "LLM-Pi" benchmark.

[^24]: Microsoft Copilot architecture documentation.

[^25]: Pinecone blog on RAG with Raspberry Pi.

[^26]: Meta-study comparing RL and rule-based energy management (2025).

[^27]: EU AI Act final text, Article 6b.
