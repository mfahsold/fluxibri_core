"""A measured override for the task prior - only with enough evidence.

``task_profile.py`` is a guess over the shape of the work. This module turns
logged outcomes into a bucket table and applies promotions under a stated risk: a
bucket may move up a tier only when the upper confidence bound of its
bad-answer rate is at or below ``alpha`` and it has at least ``min_samples``
labelled turns. No table or no evidence: the prior stays.

Pure except for :func:`load`, which reads the operator's table.
"""

from __future__ import annotations

from dataclasses import replace
import json
import math
import os
from pathlib import Path
from typing import Any, Dict, Iterable, Mapping, Optional

SCHEMA = 1
DEFAULT_ALPHA = 0.1
DEFAULT_MIN_SAMPLES = 20
TIERS = ("small", "large")


def wilson_upper(bad: int, n: int, z: float = 1.96) -> float:
    """Upper bound of a failure rate from ``bad`` of ``n`` observations.

    Wilson instead of the textbook normal interval: it stays inside [0, 1]
    and is honest at the small counts a household produces.
    """
    if n <= 0 or bad >= n:
        return 1.0
    p = min(1.0, max(0.0, float(bad) / n))
    denominator = 1 + z * z / n
    centre = p + z * z / (2 * n)
    spread = z * math.sqrt(p * (1 - p) / n + z * z / (4 * n * n))
    return min(1.0, (centre + spread) / denominator)


def bucket_name(features: Iterable[str]) -> str:
    """One stable key per feature set; the empty set is the short turn."""
    return ",".join(sorted(str(item) for item in features)) or "short_conversation"


def decide_bucket(counts: Mapping[str, Mapping[str, int]], *,
                  alpha: float = DEFAULT_ALPHA,
                  min_samples: int = DEFAULT_MIN_SAMPLES) -> Dict[str, Any]:
    """Turn per-tier (n, bad) counts into a row with an optional override.

    ``tier`` stays empty when neither tier has enough evidence: that is the
    prior, not a coin flip.
    """
    row: Dict[str, Any] = {}
    for tier in TIERS:
        values = counts.get(tier) or {}
        n = int(values.get("n", 0))
        bad = int(values.get("bad", 0))
        row["n_" + tier] = n
        row["bad_" + tier] = bad
        row["ucb_" + tier] = wilson_upper(bad, n)
    if row["n_small"] >= min_samples and row["ucb_small"] <= alpha:
        # The cheapest tier whose worst plausible failure rate is acceptable.
        row["tier"] = "small"
    elif row["n_large"] >= min_samples and row["ucb_large"] <= alpha:
        row["tier"] = "large"
    else:
        row["tier"] = ""
    return row


def calibration_path(root: Optional[Path] = None) -> Path:
    if root is not None:
        return Path(root) / "routing-calibration.json"
    state = Path(os.environ.get("FLUXIBRI_STATE_DIR")
                 or Path.home() / ".fluxibri" / "state")
    return state.expanduser() / "routing-calibration.json"


def load(path: Optional[Path] = None) -> Dict[str, Any]:
    """The operator's table, or {} when there is none or it is unusable."""
    try:
        data = json.loads(Path(path or calibration_path()).read_text(
            encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    if not isinstance(data, dict) or data.get("schema") != SCHEMA:
        return {}
    if not isinstance(data.get("buckets"), dict):
        return {}
    return data


def route_tier(floor: str, candidate: str, qualified: bool) -> str:
    """Only a qualified promotion can change the harness minimum."""
    return "large" if floor == "small" and candidate == "large" and qualified else floor


def _validated_counts(row, tier, minimum):
    n, bad = row.get("n_" + tier), row.get("bad_" + tier)
    if type(n) is int and type(bad) is int and minimum <= n <= 2**53 and 0 <= bad <= n:
        return n, bad
    return 0, 0


def choose_tier(requirement, calibration: Optional[Mapping[str, Any]]):
    """Validate the observation counts before applying a proposed promotion."""
    if not calibration or not isinstance(calibration.get("buckets"), Mapping):
        return requirement
    row = calibration["buckets"].get(bucket_name(requirement.features))
    if not isinstance(row, Mapping):
        return requirement
    tier = row.get("tier")
    alpha = calibration.get("alpha", DEFAULT_ALPHA)
    minimum = calibration.get("min_samples", DEFAULT_MIN_SAMPLES)
    if (type(minimum) is not int or minimum < DEFAULT_MIN_SAMPLES
            or type(alpha) not in (float, int) or not 0 < alpha <= DEFAULT_ALPHA):
        return requirement
    small_n, small_bad = _validated_counts(row, "small", minimum)
    large_n, large_bad = _validated_counts(row, "large", minimum)
    small_lower = 1 - wilson_upper(small_n - small_bad, small_n)
    qualified = small_lower > alpha and wilson_upper(large_bad, large_n) <= alpha
    selected = route_tier(requirement.tier, tier, qualified)
    if selected != requirement.tier:
        return replace(requirement, tier=selected, reason="calibrated")
    return requirement
