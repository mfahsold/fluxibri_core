---
title: "Local PV and Battery Wiring"
updated: 2026-01-09
---

*A humble hummingbird ushers us in.*

# Local PV and Battery Wiring

*A hummingbird traces bright lines between panels and batteries, guiding
us through the flow of energy.*

Fluxibri thrives when powered by a reliable solar setup. This guide
lists practical tips on how to wire a small photovoltaic system with a
battery. It is not a substitute for certified electrical expertise, but
it outlines the usual components and safety checks.

# # Components

-   **PV modules** -- typically 400--500 W each. Wire them in series for
    higher voltage or in parallel for more current. Match the
    configuration to your inverter's input specs.
-   **Hybrid inverter** -- converts DC from the panels and battery to AC
    for your devices. Choose one with battery support and monitoring
    interfaces (Modbus/TCP or MQTT).
-   **Battery** -- lithium iron phosphate (LiFePO₄) packs are common for
    5--20 kWh installations. Ensure the battery management system
    exposes state of charge data.
-   **DC disconnects and fuses** -- mandatory between panels, inverter
    and battery to isolate faults.
-   **Cable sizing** -- for runs under 10 m the usual cross section is
    4 mm² for strings up to 25 A. Use UV-resistant solar cable and keep
    the distance short to minimise voltage drop.

# # Wiring steps

1.  Mount the PV modules securely and connect them using MC4 connectors.
    Keep polarity consistent and avoid loose plugs.
2.  Route the combined string(s) through a DC fuse and a
    switch-disconnector before entering the inverter.
3.  Connect the battery via its own fuse and disconnect. Follow the
    manufacturer's torque settings to avoid loose terminals.
4.  Ground the inverter and metal frames. In many regions the modules
    also require equipotential bonding.
5.  Use conduit or trunking to protect cables indoors. Label each cable
    at both ends for easier maintenance.
6.  After wiring, measure the open-circuit voltage and verify polarity
    before closing the disconnects.

# # Integration with Fluxibri

The energy manager reads the inverter's metrics to decide when to run
heavy jobs. Provide the API endpoint and credentials via `.env`:

``` bash
ENERGY_ENDPOINT=http://inverter.local/api
ENERGY_SOLAR_KEY=pv_w
ENERGY_BATTERY_PERCENT_KEY=battery_soc
ENERGY_PRICE_KEY=price_eur_kwh
```

Add your battery state of charge and PV power fields to the energy
manager's JSON mapping. See [Energy
Manager](../concepts/EnergyManager.md) for the relevant environment
variables.

Tip: if your inverter uses different JSON field names, adjust
`ENERGY_SOLAR_KEY`, `ENERGY_BATTERY_PERCENT_KEY`, or `ENERGY_PRICE_KEY`
so Fluxibri can map the values without custom code.

# # Safety reminder

Always follow local regulations and hire a licensed electrician for
grid-tied work. Incorrect wiring can lead to fire hazards or void
insurance.

**Takeaway:** short runs, proper fusing and clear labels keep the
hummingbird's power path safe and efficient.
