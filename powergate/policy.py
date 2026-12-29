"""Pure power-budget logic for the inference gate.

No I/O, no clock, no environment: callers pass a Signals snapshot and get a
Decision back. That keeps the policy testable and the server dumb.
"""

import json
import sys
from dataclasses import dataclass, fields, replace
from typing import Dict, List, Optional, Tuple


@dataclass(frozen=True)
class Signals:
    """One snapshot of the balcony plant and optional grid signals.

    pv_w                   current PV production in watts
    load_w                 current house consumption in watts
    battery_soc            state of charge in percent (0 when there is no battery)
    battery_charge_w       power currently going into the battery, watts
    price_eur_kwh          grid price, when a tariff feed exists
    grid_renewable_pct     optional renewable grid share in percent (0-100)
    grid_co2_g_kwh         optional grid carbon intensity in g CO2/kWh (>= 0)
    surplus_price_eur_kwh  optional renewable surplus / spot price in EUR/kWh (negative allowed)
    """

    pv_w: float = 0.0
    load_w: float = 120.0
    battery_soc: float = 0.0
    battery_charge_w: float = 0.0
    price_eur_kwh: Optional[float] = None
    grid_renewable_pct: Optional[float] = None
    grid_co2_g_kwh: Optional[float] = None
    surplus_price_eur_kwh: Optional[float] = None

    def to_dict(self) -> Dict[str, Optional[float]]:
        """Serialize for /power, omitting absent /energy v2 optional fields."""
        data: Dict[str, Optional[float]] = {
            "pv_w": self.pv_w,
            "load_w": self.load_w,
            "battery_soc": self.battery_soc,
            "battery_charge_w": self.battery_charge_w,
            "price_eur_kwh": self.price_eur_kwh,
        }
        if self.grid_renewable_pct is not None:
            data["grid_renewable_pct"] = self.grid_renewable_pct
        if self.grid_co2_g_kwh is not None:
            data["grid_co2_g_kwh"] = self.grid_co2_g_kwh
        if self.surplus_price_eur_kwh is not None:
            data["surplus_price_eur_kwh"] = self.surplus_price_eur_kwh
        return data


@dataclass(frozen=True)
class Policy:
    reserve_w: float = 100.0
    small_threshold_w: float = 100.0
    large_threshold_w: float = 450.0
    batch_threshold_w: float = 900.0
    small_max_tokens: int = 512
    large_max_tokens: int = 2048
    batch_max_tokens: int = 8192
    battery_floor: float = 30.0
    battery_buffer: float = 70.0
    cheap_price_eur_kwh: float = 0.15
    allow_cheap_grid: bool = False
    allow_green_grid: bool = False
    green_grid_min_renewable_pct: float = 75.0
    green_grid_max_co2_g_kwh: float = 150.0
    green_grid_max_price_eur_kwh: float = 0.05
    # A voice session is a continuous draw for minutes, not a completion.
    # Battery and cheap-grid allowances deliberately do not apply there.
    voice_min_surplus_w: float = 300.0
    voice_draw_w: float = 20.0
    voice_max_minutes: int = 10
    # Optional higher total draw and surplus floor for adaptive speech synthesis.
    voice_quality_draw_w: float = 0.0
    voice_quality_min_surplus_w: float = 0.0
    # The watt thresholds answer "can it start?". This answers "has the day
    # paid for it?": cumulative Wh charged to background traffic, reset at
    # the household's midnight. Same arithmetic as codecarbon's budget and
    # the SCI spec's E term: E = sum of P * t. 0 disables the energy gate.
    background_energy_budget_wh: float = 0.0
    vision_min_surplus_w: float = 150.0
    # Multi-model solar burst requires generous surplus above single-turn text.
    burst_min_surplus_w: float = 500.0
    # Background jobs wait for batch-grade surplus and say so for longer:
    # a harness owns the queue, the gate only states when to look again.
    background_retry_after_s: int = 900

    # These settings shape retry guidance after a refusal.
    low_production_w: float = 50.0
    interactive_retry_after_s: int = 120
    scarcity_retry_after_s: int = 300

    # The specialist ceiling applies after a background energy grant.
    model3d_max_tokens: int = 4096

    def solar_floor_w(self, job_class: str) -> float:
        """First PV surplus that pays for this job class."""
        return self.batch_threshold_w if job_class == "background" else self.small_threshold_w

    def voice_allocation(self, remaining_w: Optional[float], adaptive_tts: bool) -> Optional[Tuple[str, float]]:
        """Size an admitted lease from surplus left after other reservations."""
        quality_floor = max(self.voice_quality_draw_w, self.voice_quality_min_surplus_w)
        if adaptive_tts and self.voice_quality_draw_w > 0 and (
                remaining_w is None or remaining_w >= quality_floor):
            return "quality", self.voice_quality_draw_w
        if remaining_w is not None and remaining_w < self.voice_draw_w:
            return None
        return ("economy" if adaptive_tts else "standard"), self.voice_draw_w

    def retry_after(self, job_class: str) -> int:
        return self.background_retry_after_s if job_class == "background" else self.interactive_retry_after_s

    def with_signal_freshness(self, decision: "Decision", *, stale: bool) -> "Decision":
        if not stale:
            return decision
        return replace(decision, allowed=False, tier="idle", max_tokens=0, seconds=0,
                       reason="stale power signal", retry_after_s=self.retry_after(decision.job_class))

    def validate(self) -> List[str]:
        """Every reason this policy would misbehave, in operator terms."""
        problems: List[str] = []
        for field in fields(self):
            value = getattr(self, field.name)
            if type(field.default) is bool:
                if type(value) is not bool:
                    problems.append("%s must be a boolean" % field.name)
            elif type(field.default) is int and field.name != "voice_max_minutes":
                if type(value) is not int:
                    problems.append("%s must be an integer" % field.name)
            elif (type(value) not in (int, float)
                  or not -sys.float_info.max <= value <= sys.float_info.max):
                problems.append("%s must be a finite number" % field.name)
        if problems:
            return problems
        if self.reserve_w < 0:
            problems.append("reserve_w must be >= 0, got %g" % self.reserve_w)
        thresholds = (
            ("small_threshold_w", self.small_threshold_w),
            ("large_threshold_w", self.large_threshold_w),
            ("batch_threshold_w", self.batch_threshold_w),
        )
        for name, value in thresholds:
            if value < 0:
                problems.append("%s must be >= 0, got %g" % (name, value))
        if not self.small_threshold_w <= self.large_threshold_w <= self.batch_threshold_w:
            problems.append(
                "thresholds must ascend: small (%g) <= large (%g) <= batch (%g)"
                % (self.small_threshold_w, self.large_threshold_w, self.batch_threshold_w))
        for name, value in (("battery_floor", self.battery_floor),
                            ("battery_buffer", self.battery_buffer)):
            if not 0 <= value <= 100:
                problems.append("%s must be a percentage 0-100, got %g" % (name, value))
        if self.battery_floor > self.battery_buffer:
            problems.append("battery_floor (%g) must not exceed battery_buffer (%g)"
                            % (self.battery_floor, self.battery_buffer))
        for name in ("small_max_tokens", "large_max_tokens", "batch_max_tokens", "model3d_max_tokens"):
            value = getattr(self, name)
            if not 1 <= value <= 32768:
                problems.append("%s must be between 1 and 32768, got %d" % (name, value))
        if self.cheap_price_eur_kwh < 0:
            problems.append("cheap_price_eur_kwh must be >= 0")
        if not 0 <= self.green_grid_min_renewable_pct <= 100:
            problems.append(
                "green_grid_min_renewable_pct must be a percentage 0-100, got %g"
                % self.green_grid_min_renewable_pct)
        if self.green_grid_max_co2_g_kwh < 0:
            problems.append(
                "green_grid_max_co2_g_kwh must be >= 0, got %g"
                % self.green_grid_max_co2_g_kwh)
        for name in ("voice_min_surplus_w", "voice_draw_w", "voice_quality_draw_w",
                     "voice_quality_min_surplus_w", "vision_min_surplus_w",
                     "burst_min_surplus_w", "low_production_w"):
            if getattr(self, name) < 0:
                problems.append("%s must be >= 0, got %g" % (name, getattr(self, name)))
        if self.voice_quality_draw_w and self.voice_quality_draw_w <= self.voice_draw_w:
            problems.append("voice_quality_draw_w must exceed voice_draw_w or be 0 to disable the tier")
        if self.voice_quality_min_surplus_w and not self.voice_quality_draw_w:
            problems.append("voice_quality_min_surplus_w requires a positive voice_quality_draw_w")
        if not 1 <= self.voice_max_minutes <= 120:
            problems.append(
                "voice_max_minutes must be between 1 and 120, got %d" % self.voice_max_minutes)
        if not 60 <= self.background_retry_after_s <= 7200:
            problems.append("background_retry_after_s must be between 60 and 7200, got %d"
                            % self.background_retry_after_s)
        for name in ("interactive_retry_after_s", "scarcity_retry_after_s"):
            if getattr(self, name) <= 0:
                problems.append("%s must be positive" % name)
        if self.background_energy_budget_wh < 0:
            problems.append("background_energy_budget_wh must be >= 0, got %g"
                            % self.background_energy_budget_wh)
        return problems


def policy_from_json(raw: str) -> Policy:
    """Parse POLICY_JSON, rejecting keys that would be silently ignored."""
    data = json.loads(raw)
    if not isinstance(data, dict):
        raise ValueError("POLICY_JSON must be a JSON object")
    unknown = set(data) - set(Policy.__dataclass_fields__)
    if unknown:
        raise ValueError("unknown policy keys: %s" % ", ".join(sorted(unknown)))
    return Policy(**data)


@dataclass(frozen=True)
class Decision:
    allowed: bool
    tier: str
    model: str
    max_tokens: int
    reason: str
    retry_after_s: int
    surplus_w: float
    seconds: int = 0  # voice grants only: how long the session may run
    job_class: str = "interactive"


def refusal_code(reason: str) -> str:
    """Machine-readable code for a power refusal, stable across wording.

    Clients branch on this instead of pattern-matching the human-readable
    reason. Only the documented refusal classes get their own code; anything
    else stays the generic deferred power verdict.
    """
    text = (reason or "").lower()
    if "stale" in text:
        return "stale_signal"
    if "background" in text and "wait" in text:
        return "background_wait"
    if any(marker in text for marker in
           ("surplus", "production", "battery", "tariff", "grid")):
        return "insufficient_surplus"
    return "power_deferred"


DEFAULT_MODELS = {"small": "qwen3.5-4b", "large": "mlx-community/gemma-4-12B-it-4bit"}

# Energy classes are derived from a channel's capability, never configured:
# a text request is a burst, a vision request a forward pass, voice is watts
# held for minutes.
ENERGY_CLASSES = {"text": "burst", "vision": "forward", "voice": "continuous",
                  "image": "render", "model3d": "burst"}


def surplus_w(signals: Signals, policy: Policy) -> float:
    """Power that is free for inference: production minus house, battery and reserve."""
    return signals.pv_w - signals.load_w - signals.battery_charge_w - policy.reserve_w


def green_grid_admitted(signals: Signals, policy: Policy) -> bool:
    """True when opt-in green-grid admission passes with CO2 veto enforced."""
    if not policy.allow_green_grid:
        return False
    has_renewable = (
        signals.grid_renewable_pct is not None
        and signals.grid_renewable_pct >= policy.green_grid_min_renewable_pct
    )
    has_surplus_price = (
        signals.surplus_price_eur_kwh is not None
        and signals.surplus_price_eur_kwh <= policy.green_grid_max_price_eur_kwh
    )
    if not (has_renewable or has_surplus_price):
        return False
    if (
        signals.grid_co2_g_kwh is not None
        and signals.grid_co2_g_kwh > policy.green_grid_max_co2_g_kwh
    ):
        return False
    return True


def decide(
    signals: Signals,
    policy: Optional[Policy] = None,
    models: Optional[Dict[str, str]] = None,
    job_class: str = "interactive",
) -> Decision:
    """One decision: tier, model, token cap, and when to look again.

    job_class=background changes only the floor and the wait: it is paid
    when the surplus reaches the batch threshold — nothing else, never the
    battery buffer, never the cheap tariff. The queue stays with the
    harness; Retry-After is the whole scheduling signal.
    """
    policy = policy or Policy()
    models = models or DEFAULT_MODELS
    surplus = surplus_w(signals, policy)

    def allow(tier: str, max_tokens: int, reason: str) -> Decision:
        return Decision(True, tier, models[tier], max_tokens, reason, 0, round(surplus, 1),
                        job_class=job_class)

    def deny(reason: str, retry_after_s: Optional[int] = None) -> Decision:
        wait = policy.retry_after(job_class) if retry_after_s is None else retry_after_s
        return Decision(False, "idle", models["small"], 0, reason, wait,
                        round(surplus, 1), job_class=job_class)

    solar_floor = policy.solar_floor_w(job_class)
    if job_class == "background":
        if surplus >= solar_floor:
            return allow("large", policy.batch_max_tokens,
                         "background: surplus pays for a batch run")
        return deny("background job waits for batch surplus")

    if surplus >= policy.batch_threshold_w:
        return allow("large", policy.batch_max_tokens, "surplus covers a batch run")
    if surplus >= policy.large_threshold_w:
        return allow("large", policy.large_max_tokens, "surplus covers the large model")
    if surplus >= solar_floor:
        return allow("small", policy.small_max_tokens, "surplus covers the small model")
    if signals.battery_soc >= policy.battery_buffer:
        return allow("small", policy.small_max_tokens, "battery buffer above threshold")
    if green_grid_admitted(signals, policy):
        return allow("small", policy.small_max_tokens, "green_grid")
    if (
        policy.allow_cheap_grid
        and signals.price_eur_kwh is not None
        and signals.price_eur_kwh <= policy.cheap_price_eur_kwh
    ):
        return allow("small", policy.small_max_tokens, "cheap grid tariff")
    if signals.battery_soc < policy.battery_floor and signals.pv_w < policy.low_production_w:
        return deny("no production, battery below floor", policy.scarcity_retry_after_s)
    return deny("not enough surplus")


def decide_vision(
    signals: Signals,
    policy: Optional[Policy] = None,
    model: str = "vision",
) -> Decision:
    """A vision turn is one expensive forward pass: its own threshold, no tiers."""
    policy = policy or Policy()
    surplus = surplus_w(signals, policy)
    if surplus >= policy.vision_min_surplus_w:
        return Decision(True, "vision", model, 0, "surplus covers a vision turn",
                        0, round(surplus, 1))
    return Decision(False, "idle", model, 0, "not enough surplus for vision",
                    policy.interactive_retry_after_s, round(surplus, 1))


def decide_image(signals: Signals, policy: Policy, model: str, draw_w: float,
                 job_class: str) -> Decision:
    surplus = surplus_w(signals, policy)
    allowed = draw_w > 0 and surplus >= max(draw_w, policy.solar_floor_w(job_class))
    return Decision(allowed, "image" if allowed else "idle", model, 0,
                    "surplus covers image rendering" if allowed else "not enough surplus for image rendering",
                    0 if allowed else policy.retry_after(job_class), round(surplus, 1), job_class=job_class)


def decide_voice(
    signals: Signals,
    policy: Optional[Policy] = None,
    model: str = "voice",
) -> Decision:
    """Whether a voice session may start, and for how long.

    The grant is sized to cover the session's own draw: surplus must pay
    voice_draw_w with voice_min_surplus_w as a floor. Battery buffer and
    cheap grid deliberately cannot fund minutes of continuous watts; when
    the sun dips, the session is refused, not borrowed against.
    """
    policy = policy or Policy()
    surplus = surplus_w(signals, policy)
    need = max(policy.voice_min_surplus_w, policy.voice_draw_w)
    if surplus >= need:
        return Decision(True, "voice", model, 0, "surplus covers a voice session",
                        0, round(surplus, 1), int(policy.voice_max_minutes * 60))
    retry = policy.interactive_retry_after_s if surplus > 0 else policy.scarcity_retry_after_s
    return Decision(False, "idle", model, 0,
                    "surplus %.0f W does not cover a %.0f W voice session" % (surplus, need),
                    retry, round(surplus, 1), 0)
