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

Planning a turn reads only its inputs and the packaged tool declarations.
"""

from __future__ import annotations

from dataclasses import dataclass
import re
from typing import Tuple

from .search_core import PAGE_URL, dated_opening_request, fold_text, single_page_url
from .calibration import choose_tier
from .tool_catalog import PREPARATION_TOOLS, REPEAT_SAFE_TOOLS as MUTATING_TOOLS, WEB_READ_TOOLS
from .work_checkpoint import (ARTIFACT_TYPES, FETCH_AND_WRITE, RESEARCH_AND_WRITE,
                              WRITE_NOTE, WORK_SEQUENCES)


# The gate's text tiers, ordered. "idle" is a refusal, not a tier.
TIER_RANK = {"idle": 0, "small": 1, "large": 2}
SMALL_ROUTE = "fluxibri-small"

_ARTIFACT_TOPIC = re.compile(
    rf"\b{ARTIFACT_TYPES}\b.*?\b(?:zu(?:m|r)?|ueber|fuer)\s+\w")
_CREATE = r"(?:erstell(?:e|en)?|verfass(?:e|en)?|schreib(?:e|en)?|entwirf|entwerfen|mach(?:e|en)?)"
_RESEARCH = r"(?:recherchier\w*|(?:im (?:web|internet|netz)|online) such\w*)"
_REQUEST_PREFIX = r"^(?:(?:also|okay|ok|bitte|hallo|hey|guenther|aeh|aehm)[, ]+)*"
_MODAL = r"(?:kannst du|koenntest du|wuerdest du|koennen sie|koennten sie|wuerden sie)"
_COURTESY = r"(?:(?:mir|uns|bitte|mal)\s+)*"
_ARTICLE = r"(?:ein(?:e[ns]?)?\s+(?:(?!(?:fuer|zu(?:m|r)?|ueber|in|als)\b)[\w-]+\s+){0,3})?"
_CREATE_COMMAND = (
    rf"(?:{_CREATE}\s+{_COURTESY}{_ARTICLE}{ARTIFACT_TYPES}\b|"
    rf"{_RESEARCH}\b(?=.*\b{_CREATE}\s+{_COURTESY}{_ARTICLE}{ARTIFACT_TYPES}\b)|"
    rf"{_MODAL}\s+{_COURTESY}{_ARTICLE}{ARTIFACT_TYPES}\b(?=.*\b{_CREATE}\b)|"
    rf"{ARTIFACT_TYPES}\b(?=.*\b(?:erstellen|verfassen|schreiben|machen)\b))")
_CREATE_REQUEST = re.compile(_REQUEST_PREFIX + _CREATE_COMMAND)
_ARTIFACT_HEADLINE = re.compile(_REQUEST_PREFIX + r"(?:dossier|bericht)\b")
_ARTIFACT_NEEDED = re.compile(
    _REQUEST_PREFIX + rf"(?:(?:sag mal|hoer mal)[, ]+)?ich (?:muss|soll|moechte|will)\s+{_ARTICLE}{ARTIFACT_TYPES}\b"
    rf"[^.!?;]*\b{_CREATE}$")
_EXISTING_ARTIFACT = re.compile(
    r"\b(?:den|das|die|dem|der|mein\w*|unser\w*|bestehend\w*|vorhanden\w*)\s*$")
_NO_ARTIFACT = re.compile(r"\bkein(?:e[nmrs]?)?(?:\s+\w+){0,3}\s*$")
_SAVE = r"(?:speicher(?:e|n)?|notier(?:e|en)?|festhalten|(?:auf)?schreib(?:e|en)?)"
_NO_SAVE = re.compile(
    rf"\b(?:nicht\s+(?:(?:als (?:eine )?notiz|dauerhaft|bitte)\s+)*{_SAVE}|"
    rf"{_SAVE}\s+(?:(?:ihn|sie|es|das|bitte|dir|jetzt)\s+)*(?:nichts|nicht)|"
    rf"ohne\s+(?:[\w-]+\s+){{0,5}}{_SAVE}|nichts\s+{_SAVE}|"
    r"keine\s+notiz\s+(?:anlegen|erstellen|speichern)|"
    r"(?:leg(?:e)?|erstell(?:e)?)\s+(?:bitte\s+)?keine\s+notiz|"
    r"(?:merk(?:e)? dir das nicht|nicht (?:dauerhaft )?merken|nur (?:hier )?im chat))\b")
_SAVE_VERB = rf"(?:{_SAVE}|merk(?:e|en)?|anleg(?:e|en)?)"
_SAVE_NEGATION = re.compile(
    rf"\b{_SAVE_VERB}\b[^.!?;]*?\b(?:auf keinen fall|keinesfalls|"
    r"keine notiz|nichts|nicht (?:dauerhaft|als (?:eine )?notiz|"
    r"(?:in|auf) (?:meine[rn]?|die|der|das)\s+\w+))\b|"
    rf"\b(?:auf keinen fall|keinesfalls)\s+(?:\w+\s+){{0,4}}{_SAVE_VERB}\b")
_CURRENT_OR_RESEARCH = re.compile(
    rf"\b(?:aktuell\w*|neuest\w*|derzeitig\w*|stand\s+heute|{_RESEARCH})\b")
_REFERENT = r"(?:dazu|darueber|hierzu)"
_REFERENCED_ARTIFACT = (rf"(?:{_REFERENT}\s+{_COURTESY}{_ARTICLE}{ARTIFACT_TYPES}|"
                        rf"{_ARTICLE}{ARTIFACT_TYPES}\s+{_REFERENT})")
_REFERENCED_CREATE = re.compile(
    _REQUEST_PREFIX + rf"(?:{_CREATE}\s+{_COURTESY}{_REFERENCED_ARTIFACT}|"
    rf"{_MODAL}\s+{_COURTESY}{_REFERENCED_ARTIFACT}\s+{_COURTESY}{_CREATE})"
    r"\b(?:\s+bitte\b)?")
_CONTEXT_TOPIC = re.compile(
    r"\b(?:mit|ueber|zu(?:m|r)?|bei|um|von|fuer|in|einer?)\s+"
    r"(?:(?:den|der|das|die|dem)\s+)?"
    r"(?!(?:den|der|das|die|dem|dir|mir|uns|was|wem|dies\w*)\b)\w{3,}")
_COMPILE_REQUEST = re.compile(
    _REQUEST_PREFIX + rf"(?:(?:sag mal|hoer mal)[, ]+)?"
    rf"{_MODAL}\s+{_COURTESY}(?:was|etwas|material|informationen)\s+"
    r"(?:zu(?:m|r)?|ueber)\s+\S.*\bzusammenstellen\s*(?:bitte)?$")
_LOCAL_COMPILATION_SOURCE = re.compile(
    r"\baus\s+(?:(?:den|meinen|unseren|deinen)\s+)?(?:notizen|dateien|unterlagen)\b")
_STATUS_QUESTION = re.compile(
    r"\b(?:wie sieht es(?: denn)?(?: da| damit)? aus|"
    r"wie sieht es(?: denn)? (?:mit|bei|um) .*\baus|wie steht es(?: denn)? um)\b")
_CANCEL_ARTIFACT = re.compile(
    rf"^(?:(?:aber|nein|doch|bitte|{_REFERENT})[, ]+)*kein(?:e[nrms]?)?"
    rf"\s+(?:{ARTIFACT_TYPES}|dosier)\b")
_WITHOUT_RESEARCH = re.compile(
    r"\b(?:ohne (?:eine |weitere )?(?:websuche|online[- ]recherche|recherche|internet|"
    r"im (?:web|internet|netz) zu suchen)|"
    r"(?:recherchier\w*|such\w*|googl\w*) (?:(?:bitte|mal|jetzt) )*nicht|"
    r"nicht (?:suchen|recherchieren|googeln|online|im (?:web|internet|netz))|"
    r"keine (?:websuche|internetrecherche|recherche|suchmaschine|webseiten|websites)|"
    r"nicht (?:auf (?:webseiten|websites)|im internet)\b|"
    r"nur (?:anhand|aus|mit|auf basis) (?:der|den|dem|dieser|diesen|meiner|meinen))\b")
_LOCAL_LOOKUP = re.compile(
    r"(?:^|[.!?;]\s*)(?=[^.!?;]*\b(?:such\w*|find\w*|schau\w*|lies|nachschlag\w*)\b)[^.!?;]*?"
    r"\bin\s+(?:(?:mein\w*|unser\w*|dein\w*|den|dem|der)\s+)?"
    r"(?P<scope>notizen|gedaechtnis)\b")
_FORECAST_TIME = r"(?:heute|morgen|uebermorgen|am wochenende)(?:\s+(?:frueh|abend))?"
_WEATHER_WITHOUT_LOCATION = re.compile(
    _REQUEST_PREFIX + r"(?:(?:sag mal|hoer mal)[, ]+)?(?:"
    rf"wie (?:ist|wird) (?:denn )?(?:(?:{_FORECAST_TIME}\s+)?(?:das )?wetter"
    rf"|(?:das )?wetter(?: denn)?\s+{_FORECAST_TIME})"
    rf"|wetter(?:vorhersage)?(?:\s+(?:fuer\s+)?{_FORECAST_TIME})?"
    r"|(?:regnet|schneit) es (?:heute|morgen|uebermorgen)"
    r"|gibt es (?:eine )?wettervorhersage fuer (?:heute|morgen|uebermorgen))"
    r"[?.!]*$")

# Quoted examples and titles are arguments, not additional commands. Keep
# a placeholder so “Notiere «Milch»” still names something to write.
_QUOTED = re.compile(
    r'```[\s\S]*?```|\`[^`\n]*\`|„[^“”\n]*[“”]|“[^”\n]*”|«[^»\n]*»|"[^"\n]*"'
    r"|‚[^‘’\n]*[‘’]|‘[^’\n]*’|(?<!\w)'[^'\n]+'(?!\w)")
_ACTION_PREFIX = (
    r"(?:^|[.!?;]\s*|\b(?:aber|und dann|und|danach|anschliessend)\s+)"
    + _REQUEST_PREFIX[1:])
_COMPOUND_CREATE = re.compile(_ACTION_PREFIX + _CREATE_COMMAND)
_FETCH_COMMAND = re.compile(_ACTION_PREFIX + r"(?:lies|oeffne|web_fetch)\b")
_BROWSER_VIEW = re.compile(
    _REQUEST_PREFIX
    + r"(?=[^.!?;]*\b(?:im|in (?:dem|einem|deinem|unserem)) (?:fluxibri[- ]?)?browser\b)"
    + r"(?=[^.!?;]*\b(?:link|seite|webseite|website|quelle|url)\b)"
    + rf"(?:oeffne|zeig(?:e)?|ruf(?:e)?|{_MODAL}\s+[^.!?;]*"
      r"\b(?:oeffnen|zeigen|aufrufen))\b")
_BROWSER_META = re.compile(r"\b(?:erklaer\w*|beschreib\w*|wie (?:man|ich|du)|was (?:auf|in|im))\b")
_BROWSER_NEGATION = re.compile(r"\b(?:nicht|kein\w*|ohne|auf keinen fall)\b")
_NOTE_APPEND = re.compile(
    _ACTION_PREFIX + r"(?:ergaenz(?:e)?\s+(?:bitte\s+)?"
    r"(?:(?:in\s+)?(?:die|der|meine[r]?|unsere[r]?)\s+)?"
    r"(?:[\w-]*notiz|einkaufsliste)\b|"
    r"ergaenz(?:e)?\s+[^.!?;]*\b(?:in|auf)\s+(?:die|der|meine[r]?|unsere[r]?)"
    r"\s+(?:[\w-]*notiz|einkaufsliste)\b|"
    r"(?:setz(?:e)?|schreib(?:e)?)\s+[^.!?;]*"
    r"\b(?:auf|in)\s+(?:die|meine|unsere) einkaufsliste\b|"
    rf"{_MODAL}\s+[^.!?;]*\b(?:auf|in)\s+(?:die|meine|unsere) einkaufsliste"
    r"\s+(?:setzen|schreiben|hinzufuegen)\b)")
_WRITE_INTENTS = (
    ("note_write", _NOTE_APPEND),
    ("note_write", re.compile(
        _ACTION_PREFIX + r"(?:"
        r"notier(?:e)?\s+\S|"
        r"(?:erstell(?:e)?|leg(?:e)?|schreib(?:e)?|speicher(?:e)?)\s+"
        r"(?:bitte\s+)?(?:eine|die|meine)\s+(?:[\w-]+\s+)?notiz\b|"
        r"(?:schreib(?:e)?|speicher(?:e)?|ergaenz(?:e)?|ersetz(?:e)?)\b[^.!?;]*?"
        r"\b(?:als\s+(?:eine\s+)?notiz|"
        r"in\s+(?:(?:die|eine|einer|meine|deine|der|unserer)\s+)?(?:[\w-]*notiz|einkaufsliste))\b|"
        rf"{_MODAL}\s+{_COURTESY}(?:das|es|sie|dies|den|die|eine|meine|in)\b[^.!?;]*?"
        r"\b(?:als\s+(?:eine\s+)?notiz\s+speichern|"
        r"(?:eine|die|meine)\s+notiz\s+(?:erstellen|anlegen)|"
        r"in\s+(?:eine|die|meine)\s+[\w-]*notiz\s+schreiben)\b)")),
    ("memory_save", re.compile(
        _ACTION_PREFIX + r"(?:merk(?:e)?\s+dir\s*[:,]?\s+\S|vergiss\s+nicht\s+\S|"
        r"nicht\s+vergessen\s*[:,]?\s+\S|"
        rf"{_MODAL}\s+(?:bitte\s+)?dir\s+merken\s*[:,]?\s+\S)")),
)
_WIKI_EDIT = re.compile(
    _ACTION_PREFIX + rf"(?:(?:{_MODAL})\s+{_COURTESY}[^.!?;]*?\b)?"
    r"(?:pfleg(?:e|en)?|aktualisier(?:e|en)?|ergaenz(?:e|en)?|korrigier(?:e|en)?|erstell(?:e|en)?|leg(?:e)?)"
    r"\b[^.!?;]*\b(?:wiki|wissensbasis|wissensdatenbank|wissensspeicher)\b")


def intent_text(text: str) -> str:
    """Normalize command words while keeping opaque quoted arguments."""
    return " ".join(_QUOTED.sub(" «inhalt» ", fold_text(text)).split())


def _browser_action(text: str) -> str:
    folded = intent_text(PAGE_URL.sub(" link ", text))
    return folded if _BROWSER_VIEW.search(folded) and not _BROWSER_META.search(folded) else ""


def browser_requested(text: str) -> bool:
    """Whether the current user asks to show a page in the browser."""
    action = _browser_action(text)
    if not action or _BROWSER_NEGATION.search(action):
        return False
    return not prohibits_web(action)


def browser_target(text: str) -> str:
    """The one supplied HTTP(S) URL for an affirmative browser action."""
    return single_page_url(text) if browser_requested(text) else ""


def explicit_fetch_requested(folded: str) -> bool:
    return bool(_FETCH_COMMAND.search(folded) and PAGE_URL.search(folded))


def write_intents(folded: str) -> Tuple[Tuple[int, str], ...]:
    matches = ((pattern.search(folded), tool) for tool, pattern in _WRITE_INTENTS)
    return tuple(sorted((match.start(), tool) for match, tool in matches if match))


def note_append_requested(folded: str) -> bool:
    return bool(_NOTE_APPEND.search(folded))


def local_lookup_scope(folded: str) -> str:
    match = _LOCAL_LOOKUP.search(folded)
    if not match:
        return ""
    return "notes" if match["scope"] == "notizen" else "memory"


def weather_needs_location(text: str) -> bool:
    folded = intent_text(text)
    return bool(_WEATHER_WITHOUT_LOCATION.fullmatch(folded))


def with_weather_location(question: str, location: str) -> str:
    """Resolve the location clarification using the existing weather intent."""
    location = location.strip()
    if not weather_needs_location(question) or not location:
        raise ValueError("the question does not have a pending location clarification")
    return f"{question.strip()}\nOrt: {location}"


def prohibits_web(folded: str) -> bool:
    return bool(_WITHOUT_RESEARCH.search(folded) or local_lookup_scope(folded))


def prohibits_writes(folded: str) -> bool:
    topic = _ARTIFACT_TOPIC.search(folded)
    return bool(_NO_SAVE.search(folded) or _SAVE_NEGATION.search(folded)
                or (topic and _NO_ARTIFACT.search(folded[:topic.start()])))


def _artifact_steps(text: str) -> Tuple[str, ...]:
    folded = intent_text(PAGE_URL.sub(
        lambda match: " link " + match[0].removeprefix(match[0].rstrip(".,!;")), text))
    clauses = [clause.strip() for clause in re.split(r"[!?;]+|\.(?=\s|$)", folded)]
    if prohibits_writes(folded) or any(_CANCEL_ARTIFACT.match(clause) for clause in clauses):
        return ()
    allows_web = not prohibits_web(folded)
    writes_note = any(tool == "note_write" for _, tool in write_intents(folded))
    compound_creation = _COMPOUND_CREATE.search(folded)
    if (allows_web and (writes_note or compound_creation) and single_page_url(text)
            and _FETCH_COMMAND.search(folded)):
        return FETCH_AND_WRITE
    if (allows_web and (
            re.match(_REQUEST_PREFIX + rf"{_RESEARCH}\b", folded)
            or (re.match(_REQUEST_PREFIX + r"such(?:e)?\b", folded)
                and re.search(r"\b(?:im web|im netz|im internet|online|offizielle quellen?)\b", folded)))
            and (writes_note or compound_creation)):
        return RESEARCH_AND_WRITE
    topic = _ARTIFACT_TOPIC.search(folded)
    if topic and not _EXISTING_ARTIFACT.search(folded[:topic.start()]):
        creates_artifact = _CREATE_REQUEST.match(folded) or (
            _ARTIFACT_NEEDED.fullmatch(clauses[0])
            and any(_DELEGATED_DRAFT.fullmatch(clause) for clause in clauses[1:]))
        if ((creates_artifact or _ARTIFACT_HEADLINE.match(folded))
                and _CURRENT_OR_RESEARCH.search(folded) and allows_web):
            return RESEARCH_AND_WRITE
        if creates_artifact:
            return WRITE_NOTE
    for preceding, request in zip(clauses, clauses[1:]):
        if _COMPILE_REQUEST.fullmatch(preceding) and not _LOCAL_COMPILATION_SOURCE.search(preceding):
            size_clause = _WITHOUT_RESEARCH.sub("", request).strip(" ,")
            if _SIZED_DOSSIER.fullmatch(size_clause):
                return RESEARCH_AND_WRITE if allows_web else WRITE_NOTE
        action = _REFERENCED_CREATE.match(request)
        if not action or not _CONTEXT_TOPIC.search(preceding):
            continue
        tail = request[action.end():].strip(" ,")
        if tail and not _WITHOUT_RESEARCH.fullmatch(tail):
            continue
        if allows_web and (_CURRENT_OR_RESEARCH.search(preceding) or _STATUS_QUESTION.search(preceding)):
            return RESEARCH_AND_WRITE
        return WRITE_NOTE
    return ()


def needs_artifact_research(text: str) -> bool:
    """Whether a named long-form task explicitly needs current sources."""
    return _artifact_steps(text) in (RESEARCH_AND_WRITE, FETCH_AND_WRITE)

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
    r"unit test|klasse|funktion)\b|"
    r"\b(?:ein(?:e[ns]?)?|das|den|die)\s+[^.!?\n]+\bprogrammieren\b")
_SOFTWARE_ARTIFACT = (
    r"\b(?:(?:3d|cad)[ -]modell\w*|(?:[23]d[ -])?spiel|"
    r"openscad[ -](?:modell\w*|code|skript\w*)|app|programm|skript|code)\b")
_DEVELOP = rf"(?:{_CREATE}|programmier(?:e|en)?)"
_SOFTWARE_REQUEST = re.compile(
    _REQUEST_PREFIX + rf"(?:{_DEVELOP}\b[^.!?]*{_SOFTWARE_ARTIFACT}|"
    rf"{_MODAL}\s+[^.!?]*{_SOFTWARE_ARTIFACT}[^.!?]*\b{_DEVELOP}\b)")
_UNIT_AMOUNT = re.compile(r"\b\d+(?:[.,]\d+)?\s*(?:kw|kwh|w|wh|watt|stunden?|minuten?)\b")
_CALCULATION = re.compile(r"\b(?:berechn\w*|rechne\w*|wie\s*viel|verbrauch\w*|kost\w*|mal|durch|fuer)\b")
_SIZE_NUMBER = r"(?:[1-9]\d{0,2}(?:[.,]\d{3}){1,2}|[1-9]\d{0,5})"
_OUTPUT_SIZE = re.compile(
    rf"\b({_SIZE_NUMBER})(?:\s*(?:bis|und|[-–—])\s*({_SIZE_NUMBER}))?"
    r"\s+(woerter(?:n)?|zeichen)\b")
# Speech recognition can drop the double s in a nominal size specification.
_APPROXIMATE_SIZE = r"(?:ungefaehr|etwa|rund|circa|ca)"
_SIZED_DOSSIER = re.compile(
    rf"(?:ein|einen) (?:dossier|dosier) (?:(?:mit|von|aus|ueber)\s+)?"
    rf"(?:{_APPROXIMATE_SIZE}\s+)?{_OUTPUT_SIZE.pattern}"
    rf"(?:\s+{_APPROXIMATE_SIZE})?(?:\s+bitte)?$")
_DELEGATED_DRAFT = re.compile(
    _REQUEST_PREFIX + rf"{_MODAL}\s+{_COURTESY}"
    rf"(?:(?:es|das|dazu)|(?:(?:so|ungefaehr|etwa|rund|circa)\s+)*{_OUTPUT_SIZE.pattern})"
    rf"\s+{_CREATE}(?:,? bitte)?")


def long_output_requested(text: str) -> bool:
    return long_output_size(text) is not None


def long_output_size(text: str):
    """Return the requested lower bound, optional upper bound, and unit."""
    for match in _OUTPUT_SIZE.finditer(intent_text(text)):
        first, last = (int(value.replace(".", "").replace(",", "")) if value else None
                       for value in (match[1], match[2]))
        unit = "words" if match[3].startswith("woerter") else "characters"
        if first >= (500 if unit == "words" else 2500):
            return first, last, unit
    return None


def is_unit_calculation(folded: str) -> bool:
    return bool(_CALCULATION.search(folded) and len(_UNIT_AMOUNT.findall(folded)) >= 2)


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
        if tier not in {"small", "large"}:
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
    if dated_opening_request(raw):
        features.append("dated_source")
    if _MULTI_STEP.search(folded):
        features.append("multi_step")
    if _CODE.search(folded) or _SOFTWARE_REQUEST.search(folded):
        features.append("code")
    if is_unit_calculation(folded):
        features.append("calculation")
    try:
        wanted_tokens = int(max_tokens or 0)
    except (TypeError, ValueError, OverflowError):
        wanted_tokens = 0
    if wanted_tokens > _LONG_OUTPUT_TOKENS or long_output_requested(raw):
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


_SOLAR_SUPPLY = r"(?:(?:solar)?ueberschuss|sonnenstrom|sonnenenergie|pv(?:-anlage)?|solarstrom|balkonkraftwerk)"
_METER_TOPIC = (
    rf"(?:{_SOLAR_SUPPLY}|watt|kwh|akku|hausakku|akkustand|batterie|heimbatterie|"
    r"batteriestand|energiestatus|stromstatus|strom|netzstrom|energie|wechselrichter|freigabe\w*)")
_POWER_WORD = re.compile(rf"\b{_METER_TOPIC}\b")
_LOCAL_METER = re.compile(
    r"\b(?:bei uns|hier im haus|hier vor ort|haben wir|ziehen wir|produzieren wir)\b|"
    rf"\b(?:unser|mein)(?:e[mnrs]?)?\s+{_METER_TOPIC}\b")
_METER_STATE = (
    r"(?:akku(?:stand)?|batteriestand|hausakku|heimbatterie|(?:solar)?ueberschuss|"
    r"energiestatus|stromstatus|pv-leistung|freigabe\w*)")
_NAMED_METER_STATE = re.compile(
    rf"\b(?:der|die|das|den|dem) {_METER_STATE}"
    r"(?:\s+(?:gerade|aktuell|jetzt|momentan|denn|bitte))*\s*$")
_LIVE_NOW = re.compile(r"\b(?:gerade|aktuell|jetzt|momentan)\b")
_METER_QUESTION = re.compile(
    r"\b(?:wie\s*viel|wie voll|wie hoch|wie steht|wie ist|status|zeig(?:e)?|"
    r"was zeigt|was liefert|wie lange)\b")
_SOLAR_DEVICE_QUESTION = re.compile(
    rf"\b(?:(?:reicht|ist genug|haben wir(?: gerade| jetzt| aktuell)? genug)\b"
    rf"[^.!?]*\b{_SOLAR_SUPPLY}\b|"
    rf"(?:kann ich|koennen wir)\b(?=[^.!?]*\b{_SOLAR_SUPPLY}\b)"
    r"[^.!?]*\b(?:betreiben|anschalten|einschalten|starten|laufen lassen|nutzen|waschen)\b)")
_BARE_METER = re.compile(
    r"^(?:energiestatus|stromstatus|akkustand|batteriestand|ueberschuss|"
    r"solar(?:ueberschuss|leistung)|sonne|pv(?:-leistung)?|akku)[?.! ]*$")


def local_power_requested(folded: str) -> bool:
    """Recognize a request for this installation's live readings."""
    for clause in re.split(r"[?!;]|\.(?:\s|$)|\bund (?:dann |danach )?", folded):
        if _BARE_METER.fullmatch(clause.strip()):
            return True
        if not _POWER_WORD.search(clause) or is_unit_calculation(clause):
            continue
        local = _LOCAL_METER.search(clause)
        if _METER_QUESTION.search(clause) and (local or _NAMED_METER_STATE.search(clause)):
            return True
        if _SOLAR_DEVICE_QUESTION.search(clause) and (local or _LIVE_NOW.search(clause)):
            return True
    return False


def tool_prohibitions(text: str) -> frozenset[str]:
    """Explicit limits on the current request, including a continuation."""
    folded = intent_text(text)
    denied = WEB_READ_TOOLS if prohibits_web(folded) or _browser_action(text) else frozenset()
    if not browser_target(text):
        denied = denied | {"browser_open"}
    return denied | MUTATING_TOOLS if prohibits_writes(folded) else denied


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
    denied_tools: Tuple[str, ...] = ()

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
        elif self.denied_tools:
            options["denied_tools"] = self.denied_tools
        if self.tool_budget:
            options["tool_budget"] = self.tool_budget
        return options


def plan_turn(text: str, *, calibration=None, explicit_tier: str = "",
              operator_model: str = "", job_class: str = "interactive",
              tools=(), required_tool: str = "", capability_only: bool = False,
              infer_work: bool = True, tool_budget: int = 0,
              work_steps=None, permission_text: str | None = None) -> TurnPlan:
    """Plan a turn from intent and the tools the caller actually exposes."""
    available = frozenset(tools)
    permission_text = text if permission_text is None else permission_text
    folded = intent_text(permission_text)
    denied = set(tool_prohibitions(permission_text))
    if "power_status" in available and not local_power_requested(folded):
        denied.add("power_status")
    if required_tool in denied:
        required_tool = ""
    inferred = ()
    if work_steps is None and infer_work and required_tool in (
            "", "web_search", "web_fetch", "note_write", "power_status", "current_time"):
        inferred = _artifact_steps(text)
        if not available.issuperset(inferred) or denied.intersection(inferred):
            inferred = ()
    if work_steps is not None:
        work_steps = tuple(work_steps)
        if work_steps and work_steps not in WORK_SEQUENCES:
            raise ValueError("unsupported remaining work steps")
        if not available.issuperset(work_steps):
            raise ValueError("remaining work requires unavailable tools")
        if denied.intersection(work_steps):
            raise ValueError("remaining work conflicts with tool permissions")
    planned_work = inferred if work_steps is None else work_steps
    completed_work = work_steps == ()
    # An automatic tool round may still read/search. Writes need a command
    # addressed to the assistant, an explicit wiki edit, or recorded work.
    permitted_writes = set(planned_work)
    permitted_writes.update(tool for _, tool in write_intents(folded))
    if _WIKI_EDIT.search(folded):
        permitted_writes.add("note_write")
    denied.update(MUTATING_TOOLS - permitted_writes)
    if required_tool in denied:
        required_tool = ""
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
    model = operator_model or (SMALL_ROUTE if floor == "small" else "")
    return TurnPlan(requirement, floor, model, sequence,
                    prepare=(not operator_model and job_class == "interactive"
                             and floor == "large" and bool(sequence)
                             and sequence[0] in PREPARATION_TOOLS),
                    tools_disabled=completed_work or (capability_only and not sequence),
                    tool_budget=0 if completed_work else max(
                        tool_budget, 2 if floor == "large" and available else 0,
                        len(sequence) if len(sequence) > 1 else 0),
                    work_steps=planned_work, denied_tools=tuple(sorted(available & denied)))
