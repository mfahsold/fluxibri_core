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
from .calibration import choose_tier
from .work_checkpoint import ARTIFACT_TYPES, RESEARCH_AND_WRITE, WRITE_NOTE, WORK_SEQUENCES

# The gate's text tiers, ordered. "idle" is a refusal, not a tier.
TIER_RANK = {"idle": 0, "small": 1, "large": 2}
SMALL_ROUTE = "fluxibri-small"

_ARTIFACT_TOPIC = re.compile(
    rf"\b{ARTIFACT_TYPES}\b.*?\b(?:zu(?:m|r)?|ueber|fuer)\s+\w")
_CREATE = r"(?:erstell(?:e|en)?|verfass(?:e|en)?|schreib(?:e|en)?|entwirf|entwerfen|mach(?:e|en)?)"
_RESEARCH = r"(?:recherchier\w*|(?:im (?:web|internet|netz)|online) such\w*)"
_REQUEST_PREFIX = r"^(?:(?:also|okay|ok|bitte|hallo|hey|guenther)[, ]+)*"
_CREATE_REQUEST = re.compile(
    _REQUEST_PREFIX + rf"(?:{_CREATE}\b|{_RESEARCH}\b(?=.*\b{_CREATE}\b)|"
    rf"(?:kannst du|koenntest du|wuerdest du|koennen sie|koennten sie|wuerden sie)"
    rf"\b(?=.*\b{_CREATE}\b)|"
    rf"{ARTIFACT_TYPES}\b(?=.*\b(?:erstellen|verfassen|schreiben|machen)\b))")
_ARTIFACT_HEADLINE = re.compile(_REQUEST_PREFIX + r"(?:dossier|bericht)\b")
_EXISTING_ARTIFACT = re.compile(
    r"\b(?:den|das|die|dem|der|mein\w*|unser\w*|bestehend\w*|vorhanden\w*)\s*$")
_NO_ARTIFACT = re.compile(r"\bkein(?:e[nmrs]?)?(?:\s+\w+){0,3}\s*$")
_NO_SAVE = re.compile(
    r"\b(?:nicht (?:als notiz )?speichern|speicher(?:e)? (?:ihn |sie |das )?nicht)\b")
_CURRENT_OR_RESEARCH = re.compile(
    rf"\b(?:aktuell\w*|neuest\w*|derzeitig\w*|stand\s+heute|{_RESEARCH})\b")
_WITHOUT_RESEARCH = re.compile(
    r"\b(?:ohne (?:websuche|online[- ]recherche|recherche|internet)|"
    r"(?:recherchier\w*|such\w*) (?:bitte )?nicht|nicht (?:online|im (?:web|internet|netz))|"
    r"nur (?:anhand|aus|mit|auf basis) (?:der|den|dem|dieser|diesen|meiner|meinen))\b")


def _artifact_steps(text: str) -> Tuple[str, ...]:
    folded = " ".join(fold_text(text).split())
    topic = _ARTIFACT_TOPIC.search(folded)
    if (not topic or _EXISTING_ARTIFACT.search(folded[:topic.start()])
            or _excludes_artifact(folded, topic)):
        return ()
    creates_artifact = _CREATE_REQUEST.match(folded)
    if ((creates_artifact or _ARTIFACT_HEADLINE.match(folded))
            and _CURRENT_OR_RESEARCH.search(folded) and not _WITHOUT_RESEARCH.search(folded)):
        return RESEARCH_AND_WRITE
    return WRITE_NOTE if creates_artifact else ()


def _excludes_artifact(folded: str, topic) -> bool:
    return bool(_NO_ARTIFACT.search(folded[:topic.start()]) or _NO_SAVE.search(folded))


def needs_artifact_research(text: str) -> bool:
    """Whether a named long-form task explicitly needs current sources."""
    return _artifact_steps(text) == RESEARCH_AND_WRITE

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


# A preparation step may read evidence before a large synthesis is admitted.
# Mutating tools always run under the turn's own floor.
PREPARATION_TOOLS = frozenset({
    "web_search", "web_fetch", "memory_search", "note_list", "note_read",
    "current_time", "power_status",
})


@dataclass(frozen=True)
class TurnPlan:
    requirement: Requirement
    floor: str
    model: str
    tools: Tuple[str, ...] = ()
    prepare: bool = False
    tools_disabled: bool = False
    tool_budget: int = 0
    work_steps: Tuple[str, ...] = ()

    def pi_options(self) -> dict:
        options = {"required_tier": self.floor}
        if self.tools:
            options["required_tool"] = self.tools[0]
        if len(self.tools) > 1:
            options["followup_tool"] = self.tools[1]
        if self.prepare:
            options["prepare_tool"] = self.tools[0]
        if self.model == SMALL_ROUTE:
            options["prefer_small"] = True
        if self.tools_disabled:
            options["disable_tools"] = True
        if self.tool_budget:
            options["tool_budget"] = self.tool_budget
        return options


def plan_turn(text: str, *, calibration=None, explicit_tier: str = "",
              operator_model: str = "", job_class: str = "interactive",
              tools=(), required_tool: str = "", capability_only: bool = False,
              infer_work: bool = True, tool_budget: int = 0,
              work_steps=None) -> TurnPlan:
    """Plan a turn from intent and the tools the caller actually exposes."""
    available = frozenset(tools)
    folded = fold_text(text)
    topic = _ARTIFACT_TOPIC.search(folded)
    no_write = (work_steps is None and topic is not None and _excludes_artifact(folded, topic)
                and required_tool in ("", "note_write"))
    if no_write:
        required_tool = ""
    inferred = ()
    if work_steps is None and infer_work and required_tool in (
            "", "web_search", "note_write", "power_status", "current_time"):
        inferred = _artifact_steps(text)
        if not available.issuperset(inferred):
            inferred = ()
    if work_steps is not None:
        work_steps = tuple(work_steps)
        if work_steps and work_steps not in WORK_SEQUENCES:
            raise ValueError("unsupported remaining work steps")
        if not available.issuperset(work_steps):
            raise ValueError("remaining work requires unavailable tools")
    planned_work = inferred if work_steps is None else work_steps
    completed_work = work_steps == ()
    if planned_work or completed_work:
        sequence = planned_work
        requirement = required_tier(text, explicit="large")
    elif capability_only and not required_tool:
        sequence = ()
        requirement = Requirement("small", "capability_question")
    else:
        sequence = (required_tool,) if required_tool in available else ()
        requirement = required_tier(text, explicit=explicit_tier)
        if not explicit_tier:
            requirement = choose_tier(requirement, calibration)
    floor = "" if operator_model and not (planned_work or completed_work) else requirement.tier
    model = operator_model or (
        SMALL_ROUTE if job_class == "interactive" and floor == "small" else "")
    return TurnPlan(requirement, floor, model, sequence,
                    prepare=(not operator_model and job_class == "interactive"
                             and floor == "large" and bool(sequence)
                             and sequence[0] in PREPARATION_TOOLS),
                    tools_disabled=completed_work or no_write or (capability_only and not sequence),
                    tool_budget=0 if completed_work else max(
                        tool_budget, 2 if floor == "large" and available else 0,
                        len(sequence) if len(sequence) > 1 else 0),
                    work_steps=planned_work)
