"""What a request needs from a model: a deterministic, explainable tier.

This is the *prior*, not a learned router. With no labelled outcomes yet, a
classifier that claims to predict answer quality would be a guess with extra
steps. What can be stated honestly is a lower bound from the shape of the
work: a dossier, a comparison, a code change or a long multi-question prompt
is not answered well by the smallest model, while a greeting, a status
question or a note command is.

The rule set is deliberately small and every feature has a name, so the log
can show *why* a turn was sent to the large model. Once real outcomes exist
(``task.requirement`` plus the served model in the voice log), a calibrated or
conformal router can replace the prior without changing the call sites.

Pure: no I/O, no clock, no environment.
"""

from __future__ import annotations

from dataclasses import dataclass
import re
from typing import Tuple

from .search_core import fold_text

# The gate's text tiers, ordered. "idle" is a refusal, not a tier.
TIER_RANK = {"idle": 0, "small": 1, "large": 2}

_LONG_PROMPT_CHARS = 500
_MANY_QUESTIONS = 2
_LONG_OUTPUT_TOKENS = 512

# Work that needs more than one short hop: a source to weigh, not a fact to
# look up. Written on folded text (umlauts already expanded to ae/oe/ue).
_ANALYSIS = re.compile(
    r"\b(dossier\w*|analys\w*|auswert\w*|vergleich\w*|vergleiche\w*|"
    r"bewert\w*|begruend\w*|evalui\w*|untersuch\w*|recherch\w*|bericht\w*|"
    r"zusammenfass\w*|dokumentation|leitfaden|expose\w*|ausfuehrlich\w*|"
    r"mehrere quellen|literatur\w*|studie\w*)\b")
_MULTI_STEP = re.compile(
    r"\b(und dann|danach|anschliessend|zunaechst|erstens|zweitens|"
    r"schritt fuer schritt|zum einen|zum anderen)\b")
_CODE = re.compile(
    r"```|\b(traceback|refactor\w*|debug\w*|implementier\w*|"
    r"unit test|klasse|funktion)\b")


@dataclass(frozen=True)
class Requirement:
    """A minimum tier and the named features that produced it."""

    tier: str
    reason: str
    features: Tuple[str, ...] = ()

    def log_fields(self) -> dict:
        return {"required_tier": self.tier, "reason": self.reason,
                "features": ",".join(self.features) or None}


def required_tier(text: str, *, explicit: str = "",
                  max_tokens: int = 0) -> Requirement:
    """The lowest tier that should answer this request.

    ``explicit`` is an operator or caller decision ("small", "large") and
    always wins; an unknown value is an error, never a silent "small".
    """
    if explicit:
        tier = str(explicit).strip().lower()
        if tier not in TIER_RANK:
            raise ValueError("unknown tier %r; expected small or large" % explicit)
        return Requirement(tier, "explicit", ("explicit",))
    raw = str(text or "")
    folded = fold_text(raw)
    features = []
    if len(folded.strip()) >= _LONG_PROMPT_CHARS:
        features.append("long_prompt")
    if raw.count("?") >= _MANY_QUESTIONS:
        features.append("many_questions")
    if _ANALYSIS.search(folded):
        features.append("analysis")
    if _MULTI_STEP.search(folded):
        features.append("multi_step")
    if _CODE.search(folded):
        features.append("code")
    try:
        wanted_tokens = int(max_tokens or 0)
    except (TypeError, ValueError):
        wanted_tokens = 0
    if wanted_tokens > _LONG_OUTPUT_TOKENS:
        features.append("long_output")
    return Requirement("large" if features else "small",
                       "features" if features else "short_conversation",
                       tuple(features))


def exceeds(required: str, granted: str) -> bool:
    """True when the granted tier cannot pay for the required one."""
    need = TIER_RANK.get(str(required or "").lower())
    have = TIER_RANK.get(str(granted or "").lower())
    if need is None:
        raise ValueError("unknown required tier %r" % required)
    return need > (have or 0)
