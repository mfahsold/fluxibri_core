---
title: P2P Token Marketplace
summary: Concept for selling or donating compute tokens when solar and battery resources exceed local demand.
updated: 2025-06-12
---

# P2P Token Marketplace

Fluxibri aims to run on self-hosted hardware powered by renewable energy. If the battery
is full and both the household and system require little power, unused capacity can be
converted into tokens for a peer-to-peer market. Users may either **sell** these tokens or
**donate** a fixed share to research projects and charities.

The concept pairs particularly well with small solar installations, such as balcony or rooftop systems. A typical 600 W kit produces about **600 kWh** per year. After powering the household node roughly half of that energy remains for token generation, effectively increasing the economic value of the setup.
Larger 5–10 kW rooftop arrays can host multiple nodes if local demand is low and batteries are sized accordingly.

## Feasibility and Economics

- **Existing networks** such as Bittensor or IoNet demonstrate that decentralised
  compute markets are technically viable.
- Profitability depends on token prices versus local energy costs. Solar surplus
  keeps marginal costs low, but hardware wear and bandwidth should be factored in.
- A donation mode encourages community engagement. Users choose a percentage that is
  automatically forwarded to verified beneficiaries.
- Recent token prices vary widely. As of June 2025 (CoinGecko):

  - TAO (Bittensor): ~375 EUR
  - IO token: ~0.71 EUR
  - GLM (Golem): ~0.21 EUR

**Sample calculation**

1. Reward: 0.002 TAO per hour → 0.002 × 375 EUR ≈ **0.75 EUR/h**.
2. Power draw: 40 W = 0.04 kW.
3. Energy cost per hour: 0.04 kW × 0.30 EUR/kWh = **0.012 EUR/h**.
4. Profit per hour before wear: 0.75 EUR - 0.012 EUR ≈ **0.74 EUR/h**.

With three surplus hours each day the math is easy:

* **Daily net**: 0.74 EUR × 3 h = **2.22 EUR**.
* **Monthly net**: 2.22 EUR × 30 days ≈ **67 EUR**.
* **Monthly electricity cost**: 0.04 kW × 3 h × 30 days × 0.30 EUR/kWh = **1.08 EUR**.

Even a conservative reward of 0.09 EUR/h still covers the electricity cost, yielding about 8 EUR per month. These token prices were queried via the CoinGecko API on 9 June 2025.

## Implementation Ideas

1. **Energy manager hook**
   - Monitor battery state and household consumption.
   - Trigger marketplace actions only when a predefined surplus threshold is met.
2. **Configurable donation share**
   - Store the percentage in the settings file.
   - Split earned tokens between the user wallet and a donation wallet.
3. **Marketplace integration**
   - Use a lightweight API to submit jobs or offer compute time.
   - Focus on open protocols to remain vendor independent.

This concept is experimental and requires further research regarding legal and tax
implications. Nevertheless it fits the project's goal of sustainable, community-powered
AI.
