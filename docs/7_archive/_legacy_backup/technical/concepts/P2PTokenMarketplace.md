# P2P Token Marketplace

Fluxibri aims to run on self-hosted hardware powered by renewable
energy. If the battery is full and both the household and system require
little power, unused capacity can be converted into tokens for a
peer-to-peer market. Users may either **sell** these tokens or
**donate** a fixed share to research projects and charities.

The concept pairs particularly well with small solar installations, such
as balcony or rooftop systems. A typical 600 W kit produces about **600
kWh** per year. After powering the household node roughly half of that
energy remains for token generation, effectively increasing the economic
value of the setup. Larger 5--10 kW rooftop arrays can host multiple
nodes if local demand is low and batteries are sized accordingly.

# # Feasibility and Economics

-   **Existing networks** such as Bittensor or IoNet demonstrate that
    decentralised compute markets are technically viable.
-   Profitability depends on token prices versus local energy costs.
    Solar surplus keeps marginal costs low, but hardware wear and
    bandwidth should be factored in.
-   A donation mode encourages community engagement. Users choose a
    percentage that is automatically forwarded to verified
    beneficiaries.
-   Recent token prices vary widely. As of June 2025 (CoinGecko):
    - TAO (Bittensor): \~375 EUR
    - IO token: \~0.71 EUR
    - GLM (Golem): \~0.21 EUR
-   Assuming 0.002 TAO per hour (\~0.75 EUR at 375 EUR/TAO) and a 40 W
    worker, energy cost at 0.30 EUR/kWh is about 0.012 EUR/h. This
    leaves roughly **0.74 EUR/h** before hardware wear. These values
    were retrieved via the CoinGecko API on 9 June 2025.
-   Even with only 0.09 EUR/h revenue, three surplus hours per day yield
    around 8 EUR per month, enough to offset energy costs. At
    0.74 EUR/h, three surplus hours per day generate roughly 67 EUR per
    month before expenses.

# # Implementation Ideas

1.  **Energy manager hook**
    - Monitor battery state and household consumption.
    - Trigger marketplace actions only when a predefined surplus
        threshold is met.
2.  **Configurable donation share**
    - Store the percentage in the settings file.
    - Split earned tokens between the user wallet and a donation
        wallet.
3.  **Marketplace integration**
    - Use a lightweight API to submit jobs or offer compute time.
    - Focus on open protocols to remain vendor independent.

# # Node participation workflow

1.  **Join the network** -- register the worker with a wallet address
    and configure the marketplace URL. This ties into the [Energy
    Manager](EnergyManager.md), which decides when surplus power can be
    traded.
2.  **Select CPU or GPU** -- the energy status exposes a `gpu_allowed`
    flag as described in [CPU/GPU Interplay](CPU_GPU_Interplay.md).
    Workers advertise their current capability so jobs match the
    available hardware.
3.  **Offer surplus compute** -- when PV output is high and household
    usage is low, the worker posts a time slot on the marketplace. Peers
    submit tasks and tokens are transferred upon completion.
4.  **Share earnings** -- if a donation percentage is set, the worker
    automatically forwards that share to the chosen beneficiary wallet.

This concept is experimental and requires further research regarding
legal and tax implications. Nevertheless it fits the project's goal of
sustainable, community-powered AI.

# # Inspiration from existing P2P networks

-   **Bittensor** -- a decentralised machine learning network with a
    market cap around \$3.4 billion in July 2025 (CoinGecko). Nodes earn
    TAO by providing useful models.
-   **Golem** -- one of the earliest P2P compute markets. Its GLM token
    maintains a market cap above \$230 million despite a long bear
    market. Reputation and escrow mechanisms help address trust issues.
-   **Filecoin** -- a storage marketplace securing over \$1.6 billion in
    value. Clients pay miners to host encrypted data with cryptographic
    proofs of storage.
-   **Power Ledger** -- energy trading software enabling communities to
    sell surplus solar power directly. Case studies in Australia and
    India highlight the regulatory and infrastructure hurdles.

These examples show that values such as openness and community
participation can still lead to commercial traction when token
incentives align with real-world resources.

# # Common challenges and mitigation

-   **Regulation** -- token markets must comply with securities and
    energy trading laws. Projects often publish detailed whitepapers and
    seek legal counsel before handling fiat conversions.
-   **Trust and security** -- buyers need assurance that compute or
    energy is delivered as promised. Reputation systems, on-chain proofs
    and transparent audits are common solutions.
-   **Network bootstrapping** -- a marketplace only works with enough
    supply and demand. Many projects incentivise early adopters with
    bonus tokens or grants.
-   **Hardware and bandwidth costs** -- operators must factor in
    equipment wear and data transfer fees. Clear guidance on minimum
    specs and energy usage helps set expectations.
