"""Pure power-budget logic for the inference gate.

No I/O, no clock, no environment: callers pass a Signals snapshot and get a
Decision back. That keeps the policy testable and the server dumb.
"""

from dataclasses import dataclass
from typing import Dict, Optional


@dataclass(frozen=True)
class Signals:
    """One snapshot of the balcony plant.

    pv_w            current PV production in watts
    load_w          current house consumption in watts
    battery_soc     state of charge in percent (0 when there is no battery)
    battery_charge_w  power currently going into the battery, watts
    price_eur_kwh   grid price, when a tariff feed exists
    """

    pv_w: float = 0.0
    load_w: float = 120.0
    battery_soc: float = 0.0
    battery_charge_w: float = 0.0
    price_eur_kwh: Optional[float] = None


@dataclass(frozen=True)
class Policy:
    reserve_w: float = 100.0
    small_threshold_w: float = 100.0
    large_threshold_w: float = 450.0
    batch_threshold_w: float = 900.0
    small_max_tokens: int = 256
    large_max_tokens: int = 512
    batch_max_tokens: int = 1024
    battery_floor: float = 30.0
    battery_buffer: float = 70.0
    cheap_price_eur_kwh: float = 0.15
    allow_cheap_grid: bool = False


@dataclass(frozen=True)
class Decision:
    allowed: bool
    tier: str
    model: str
    max_tokens: int
    reason: str
    retry_after_s: int
    surplus_w: float


DEFAULT_MODELS = {"small": "bonsai-9b", "large": "bonsai-27b"}


def surplus_w(signals: Signals, policy: Policy) -> float:
    """Power that is free for inference: production minus house, battery and reserve."""
    return signals.pv_w - signals.load_w - signals.battery_charge_w - policy.reserve_w


def decide(
    signals: Signals,
    policy: Optional[Policy] = None,
    models: Optional[Dict[str, str]] = None,
) -> Decision:
    policy = policy or Policy()
    models = models or DEFAULT_MODELS
    surplus = surplus_w(signals, policy)

    def allow(tier: str, max_tokens: int, reason: str) -> Decision:
        return Decision(True, tier, models[tier], max_tokens, reason, 0, round(surplus, 1))

    def deny(reason: str, retry_after_s: int = 120) -> Decision:
        return Decision(False, "idle", models["small"], 0, reason, retry_after_s, round(surplus, 1))

    if surplus >= policy.batch_threshold_w:
        return allow("large", policy.batch_max_tokens, "surplus covers a batch run")
    if surplus >= policy.large_threshold_w:
        return allow("large", policy.large_max_tokens, "surplus covers the large model")
    if surplus >= policy.small_threshold_w:
        return allow("small", policy.small_max_tokens, "surplus covers the small model")
    if signals.battery_soc >= policy.battery_buffer:
        return allow("small", policy.small_max_tokens, "battery buffer above threshold")
    if (
        policy.allow_cheap_grid
        and signals.price_eur_kwh is not None
        and signals.price_eur_kwh <= policy.cheap_price_eur_kwh
    ):
        return allow("small", policy.small_max_tokens, "cheap grid tariff")
    if signals.battery_soc < policy.battery_floor and signals.pv_w < 50:
        return deny("no production, battery below floor", 300)
    return deny("not enough surplus", 120)
