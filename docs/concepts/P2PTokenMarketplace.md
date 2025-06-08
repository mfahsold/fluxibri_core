---
title: P2P Token Marketplace
summary: Concept for selling or donating compute tokens when solar and battery resources exceed local demand.
updated: 2025-06-11
---

# P2P Token Marketplace

Fluxibri aims to run on self-hosted hardware powered by renewable energy. If the battery
is full and both the household and system require little power, unused capacity can be
converted into tokens for a peer-to-peer market. Users may either **sell** these tokens or
**donate** a fixed share to research projects and charities.

## Feasibility and Economics

- **Existing networks** such as Bittensor or IoNet demonstrate that decentralised
  compute markets are technically viable.
- Profitability depends on token prices versus local energy costs. Solar surplus
  keeps marginal costs low, but hardware wear and bandwidth should be factored in.
- A donation mode encourages community engagement. Users choose a percentage that is
  automatically forwarded to verified beneficiaries.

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
