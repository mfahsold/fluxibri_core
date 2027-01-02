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

from .documents import document_path
from .search_core import (
    PAGE_URL, calendar_mentions, dated_opening_request, fold_text, single_page_url,
)
from .calibration import choose_tier
from .tool_access import ToolAccess
from .tool_catalog import (FLUXIBRI_TOOL_NAMES, PREPARATION_TOOLS, PUBLIC_TOOLS,
                            REPEAT_SAFE_TOOLS as MUTATING_TOOLS, WEB_READ_TOOLS)
from .work_checkpoint import (ARTIFACT_TYPES, FETCH_AND_WRITE, RESEARCH_AND_WRITE,
                              WRITE_NOTE, WORK_SEQUENCES)


# The gate's text tiers, ordered. "idle" is a refusal, not a tier.
TIER_RANK = {"idle": 0, "small": 1, "large": 2}
SMALL_ROUTE = "fluxibri-small"

_ARTIFACT_TOPIC = re.compile(
    rf"\b{ARTIFACT_TYPES}\b.*?\b(?:zu(?:m|r)?|ueber|fuer)\s+\w")
_CREATE = r"(?:erstell(?:e|en)?|verfass(?:e|en)?|schreib(?:e|en)?|entwirf|entwerfen|mach(?:e|en)?)"
_RESEARCH = r"(?:recherchier\w*|(?:im (?:web|internet|netz)|online) such\w*)"
_REQUEST_PREFIX = r"^(?:(?:also|okay|ok|bitte|hallo|hey|fluxibri|aeh|aehm)[, ]+)*"
_ACTION_PREFIX = (
    r"(?:^|[.!?;]\s*|\b(?:aber|und dann|und|danach|anschliessend)\s+)"
    + _REQUEST_PREFIX[1:])
_MODAL = r"(?:kannst du|koenntest du|wuerdest du|koennen sie|koennten sie|wuerden sie)"
_COURTESY = r"(?:(?:mir|uns|bitte|mal)\s+)*"
_ARTICLE = r"(?:ein(?:e[ns]?)?\s+(?:(?!(?:fuer|zu(?:m|r)?|ueber|in|als)\b)[\w.-]+\s+){0,6})?"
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
_NO_ARTIFACT = re.compile(r"\bkein(?:e[nmrs]?)?(?:\s+[\w.-]+){0,6}\s*$")
_SAVE = r"(?:speicher(?:e|n)?|notier(?:e|en)?|festhalten|(?:auf)?schreib(?:e|en)?)"
_NO_SAVE = re.compile(
    rf"\b(?:nicht\s+(?:(?:als (?:eine )?notiz|dauerhaft|bitte)\s+)*{_SAVE}|"
    rf"{_SAVE}\s+(?:(?:ihn|sie|es|das|bitte|dir|jetzt)\s+)*(?:nichts|nicht)|"
    rf"ohne\s+(?:[\w-]+\s+){{0,5}}{_SAVE}|nichts\s+{_SAVE}|"
    r"keine\s+notiz\s+(?:anlegen|erstellen|speichern)|"
    r"(?:leg(?:e)?|erstell(?:e)?)\s+(?:bitte\s+)?keine\s+notiz|"
    r"(?:merk(?:e)? dir das nicht|nicht (?:dauerhaft )?merken|nur (?:hier )?im chat))\b")
_NO_MEMORY = re.compile(
    r"\b(?:ohne (?:mein(?:e)? |unser(?:e)? |das |die )?(?:gedaechtnis|erinnerungen|memory)"
    r"|(?:gedaechtnis|erinnerungen|memory) nicht (?:verwenden|benutzen|nutzen)"
    r"|(?:do not use|without) (?:my |the )?memory)\b")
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
    r"\b(?:ohne (?:eine |weitere )?(?:websuche|web|(?:online|web)[- ]recherche|recherche|internet|"
    r"im (?:web|internet|netz) zu suchen)|"
    r"(?:recherchier\w*|such\w*|googl\w*) (?:(?:bitte|mal|jetzt) )*nicht|"
    r"nicht (?:suchen|recherchieren|googeln|online|im (?:web|internet|netz))|"
    r"keine (?:websuche|internetrecherche|recherche|suchmaschine|webseiten|websites)|"
    r"nicht (?:auf (?:webseiten|websites)|im internet)\b|"
    r"nur (?:anhand|aus|mit|auf basis) "
    r"(?:der|den|dem|dieser|diesen|dieses|meiner|meinen|meines|unserer|unseren|unseres)|"
    r"(?:antwort\w*|bleib\w*) (?:bitte )?offline|(?:rein|nur) (?:offline|lokal)|"
    r"(?:stay|answer) (?:fully )?offline|offline only|"
    r"without (?:a )?(?:web search|internet(?: access)?|browsing)|no (?:internet|web search|browsing)|"
    r"(?:do not|don't) (?:search|browse)(?: the (?:web|internet))?)\b")
_LOCAL_LOOKUP = re.compile(
    r"(?:^|[.!?;]\s*)(?=[^.!?;]*\b(?:such\w*|find\w*|schau\w*|lies|nachschlag\w*|steh(?:t|en))\b)[^.!?;]*?"
    r"\bin\s+(?:(?:mein\w*|unser\w*|dein\w*|den|dem|der)\s+)?"
    r"(?P<scope>notizen|gedaechtnis|erinnerungen)\b")
_PRIVATE_EVIDENCE = re.compile(
    r"\b(?:mein\w*|unser\w*|dein\w*|my|our)\s+(?:privat\w*\s+)?"
    r"(?:notiz\w*|erinnerung\w*|gedaechtnis|unterlagen|datei\w*|kalender\w*|"
    r"buchung\w*|reservierung\w*|einladung\w*|reiseplan\w*|adresse\w*|wohnung\w*|"
    r"hotel\w*|unterkunft\w*|"
    r"(?:chat)?verlauf|foto\w*|bilder\w*|video\w*|notes|memories|files|photos|booking\w*)\b")
_VISIT_CHOICE = re.compile(
    _ACTION_PREFIX + r"(?:"
    r"(?:welche[rsn]?|was fuer|which)\b[^.!?;]{0,80}\b"
    r"(?:empf(?:iehl|ehl)\w*|besuch\w*|schoenst\w*|best(?:e[nrms]?)?|recommend\w*|visit)\b|"
    r"what are the (?:best|top)\b|"
    r"(?:wo (?:gibt es|finde ich)|where (?:are|can i find))\b|"
    r"(?:empfiehl|empfehl(?:e)?|recommend)\b|"
    r"(?:hast du|gibt es)\s+(?:tipps?|ideen?)\s+fuer\b)")
_PLACE_DETAIL = re.compile(
    r"\b(?:in|am|beim|auf dem|rund um|near|around)\s+"
    r"(?:(?:der|dem|den|die|the)\s+)?"
    r"(?!(?:der|dem|den|die|the|naehe|mir|meiner|meinen|uns|unserer|unseren|my|our|"
    r"einer|einem|film|buch|roman|text|gespraech|internet|netz|web)\b)[\w-]{3,}")
# General outing questions need a named area. A bare "what can I do?"
# supplies neither a place nor permission to infer the household location.
_VISIT_AREA = re.compile(
    r"\b(?:in|rund um|near|around)\s+"
    r"(?!(?:der|dem|den|die|the|naeh\w*|mein\w*|dein\w*|unser\w*|dies\w*|ein\w*|"
    r"film|buch|roman|text|gespraech|internet|netz|web|my|our)\b)[\w-]{3,}\b")
_OUTING_REQUEST = re.compile(
    _ACTION_PREFIX
    + r"(?:was (?:kann|koennte|soll) (?:ich|man|wir)"
      r"\b[^.!?;]{0,80}\b(?:machen|unternehmen|besichtigen|ansehen)\s*(?=[.!?;]|$)|"
      r"what (?:can|should) (?:i|we) (?:do|visit)\b[^.!?;]{0,80}|"
      r"(?:wo (?:kann|koennte|soll) (?:ich|man|wir)|where (?:can|should) (?:i|we))\b[^.!?;]{1,80})")
_VISIT_CONTEXT = re.compile(
    r"\b(?:ich bin|wir sind|i am|we are)\s+(?:\w+\s+){0,4}(?:in|near)\s+")
_LOCATION_QUESTION = (r"(?:wo (?:ist|liegt|befindet sich)|wann (?:oeffnet|schliesst)|"
                      r"wie (?:komme ich|kommen wir)|where (?:is|are)|how (?:can i|do i) get to)")
_POSSESSIVE_TARGET = r"(?:mein\w*|unser\w*|dein\w*|my|our)\b"
_LOCATION_REQUEST = re.compile(
    _ACTION_PREFIX + rf"(?:"
    rf"wann (?:oeffnet|schliesst)\s+(?!{_POSSESSIVE_TARGET})"
    rf"(?:(?:(?:das|der|die|the)\s+)?(?!das\b|der\b|die\b|den\b|dem\b|the\b|ein\w*\b)[a-z][\w-]{{2,}}\s+[a-z][\w-]{{2,}}|"
    rf"[^.!?;]{{0,60}}{_PLACE_DETAIL.pattern})|"
    rf"wie (?:komme ich|kommen wir)\s+(?!{_POSSESSIVE_TARGET})[^.!?;]{{0,80}}\b(?:zum|zur|nach)\s+[\w-]{{3,}}|"
    rf"how (?:can i|do i) get to\s+(?!{_POSSESSIVE_TARGET})[\w-]{{3,}}|"
    rf"(?:wo (?:ist|liegt|befindet sich)|where (?:is|are))\s+(?!{_POSSESSIVE_TARGET})"
    rf"[^.!?;]{{0,80}}{_PLACE_DETAIL.pattern})")
_PRIVATE_LOCATION = re.compile(_ACTION_PREFIX + rf"{_LOCATION_QUESTION}\s+{_POSSESSIVE_TARGET}")
_WORDING_REQUEST = re.compile(
    _REQUEST_PREFIX + r"(?:uebersetz\w*|formulier\w*|paraphrasier\w*|translate|rephrase)\b")
_EVIDENCE_ACTION = r"(?:zeig\w*|nenn\w*|verlink\w*|find\w*|such\w*|show|find|give|link)"
_EVIDENCE_MEDIA = r"(?:foto\w*|webseitenbild\w*|bilder?|video\w*|links?|quellen?|photos?|images?|sources?)"
_EVIDENCE_SUBJECT = (
    r"\b(?:von|vom|zu(?:m|r)?|ueber|fuer|in|of|about|for)\s+"
    r"(?:(?:den|dem|der|die|das|the)\s+)?"
    r"(?!(?:mir|dir|uns|meiner|unserer|deiner|mein|our|my|dies\w*|dem|den|der|das|die|the|"
    r"demselben|oben|dazu|damit|hier|heute|morgen|you|this|that)\b)[\w-]{3,}")
_EXPLICIT_EVIDENCE = re.compile(
    _REQUEST_PREFIX
    + rf"(?:{_EVIDENCE_ACTION}\s+|{_MODAL}\s+(?=[^.!?;]*\b{_EVIDENCE_ACTION}\b)|"
      rf"(?:can|could) you\s+{_EVIDENCE_ACTION}\s+|mit\s+)"
      rf"(?:(?:mir|uns|mal|bitte|auch|noch|nur|passend\w*|offiziell\w*|zuverlaessig\w*|"
      rf"ein\w*|die|den|das|einige|me|some|official|reliable|a|an|the)\s+){{0,6}}"
      rf"{_EVIDENCE_MEDIA}\b[^.!?;]*?{_EVIDENCE_SUBJECT}")
_PERSONAL_MEDIA = re.compile(
    rf"\b{_EVIDENCE_MEDIA}\s+(?:von|aus|zu|ueber|of|from|about)\s+"
    r"(?:mein\w*|dein\w*|unser\w*|mir|dir|uns|my|our)\b"
    r"(?!\s+(?:recherche\w*|suche\w*|web[- ]?suche\w*|quelle\w*|quellenangab\w*|"
    r"antwort\w*|ergaenzung\w*|research|search|sources?)\b)")
_FICTIONAL_VISIT = re.compile(r"\b(?:fiktiv\w*|erfundene?\w*|ausgedacht\w*|fictional|imaginary)\b")
_TEXT_OR_LINKS_ONLY = re.compile(r"\b(?:nur (?:links?|quellen?|text)|(?:text|links?|sources?) only)\b")
_MAP_MEDIA = r"(?:(?:3d[- ]?)?karten?|kartenausschnit\w*|maps?)"
# Context follow-ups like "jetzt einmal zusammengefasst mit quellen und bildern
# und kartenausschnitten anreichern" omit the subject because it is already in
# the conversation history.
_RICH_ENRICH_VERBS = r"(?:anreichern|bereichern|ergaenz\w*|zusammenfass\w*|aufbereit\w*|beleg\w*|zeigen|zeig\w*|verlink\w*|nachweis\w*)"
_RICH_FOLLOWUP = re.compile(
    rf"(?=[^.!?]*\b(?:mit|inkl\.?|inklusive|samt|plus|und|sowie|with|including)\b[^.!?]*\b(?:{_EVIDENCE_MEDIA}|{_MAP_MEDIA})\b)"
    rf"(?=[^.!?]*\b(?:{_RICH_ENRICH_VERBS}|quellen?|webseitenbild\w*|{_MAP_MEDIA})\b)"
    rf"[^.!?]*\b(?:{_EVIDENCE_MEDIA}|{_MAP_MEDIA})\b"
)
_OTHER_MEDIA = r"(?:medien|webseitenbild\w*|bilder?|foto\w*|video\w*|media|images?|photos?)"
_NO_ANSWER_MEDIA = re.compile(
    r"\b(?:ohne|kein\w*|without|no)\s+(?:(?:zusaetzlich\w*|extern\w*|eingebettet\w*|embedded)\s+)?"
    rf"(?:{_MAP_MEDIA}\s+(?:und|oder|and|or)\s+)?{_OTHER_MEDIA}\b")
_NO_ANSWER_MAP = re.compile(
    r"\b(?:ohne|kein\w*|without|no)\s+"
    r"(?:(?:ein\w*|a|eingebettet\w*|zusaetzlich\w*|embedded)\s+)?"
    rf"(?:{_OTHER_MEDIA}\s+(?:und|oder|and|or)\s+)?{_MAP_MEDIA}\b")

# Quoted examples and titles are arguments, not additional commands. Keep
# a placeholder so “Notiere «Milch»” still names something to write.
_QUOTED = re.compile(
    r'```[\s\S]*?```|\`[^`\n]*\`|„[^“”\n]*[“”]|“[^”\n]*”|«[^»\n]*»|"[^"\n]*"'
    r"|‚[^‘’\n]*[‘’]|‘[^’\n]*’|(?<!\w)'[^'\n]+'(?!\w)")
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
        r"in\s+(?:eine|die|meine)\s+[\w-]*notiz\s+schreiben)\b|"
        rf"{_MODAL}\b[^.!?;]*?\b(?:eine|die|meine)\s+(?:[\w-]+\s+)?notiz\s+"
        r"(?:erstellen|anlegen|speichern|schreiben)\b)")),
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


def prohibits_web(folded: str) -> bool:
    return bool(_WITHOUT_RESEARCH.search(folded) or local_lookup_scope(folded)
                or _PERSONAL_MEDIA.search(folded) or _PRIVATE_LOCATION.search(folded)
                or (_PRIVATE_EVIDENCE.search(folded) and _public_evidence_candidate(folded)))


def _public_evidence_candidate(folded: str, *, has_context: bool = False) -> bool:
    if _FICTIONAL_VISIT.search(folded) or _WORDING_REQUEST.match(folded):
        return False
    if _EXPLICIT_EVIDENCE.match(folded) or _LOCATION_REQUEST.search(folded):
        return True
    if _RICH_FOLLOWUP.search(folded) and (has_context or re.search(
            r"\b(?:recherche\w*|web[- ]?suche\w*|quellen?\b|kartenausschnit\w*)", folded)):
        return True
    if _VISIT_CHOICE.search(folded) and _PLACE_DETAIL.search(folded):
        return True
    outing = _OUTING_REQUEST.search(folded)
    if not outing or _CODE.search(folded):
        return False
    if _VISIT_AREA.search(outing.group()):
        return True
    # "I am in Hamburg. What can I do there?" has a location in the
    # immediately preceding sentence when the question explicitly refers back.
    before = folded[:outing.start()].rstrip(" .!?;")
    context = re.split(r"[.!?;]", before)[-1]
    return bool(re.search(r"\b(?:dort|there)\b", outing.group())
                and _VISIT_CONTEXT.search(context) and _VISIT_AREA.search(context))


def public_evidence_requested(text: str, *, has_context: bool = False) -> bool:
    """Whether an actionable public recommendation or evidence request needs a read."""
    folded = intent_text(text)
    return (_public_evidence_candidate(folded, has_context=has_context)
            and not prohibits_web(folded))


def public_evidence_tool(text: str, *, has_context: bool = False) -> str:
    """Read an explicitly supplied page, otherwise look up the public topic."""
    if not public_evidence_requested(text, has_context=has_context):
        return ""
    return "web_fetch" if single_page_url(text) else "web_search"


def rich_answer_requested(text: str, *, has_context: bool = False) -> bool:
    """Opt in to more than a source link for a concrete public request."""
    folded = intent_text(text)
    if _TEXT_OR_LINKS_ONLY.search(folded) or _NO_ANSWER_MEDIA.search(folded):
        return False
    return public_evidence_requested(folded, has_context=has_context)


def answer_map_allowed(text: str) -> bool:
    """Whether a verified place supplied by this answer may be displayed."""
    folded = intent_text(text)
    return not (_TEXT_OR_LINKS_ONLY.search(folded) or _NO_ANSWER_MAP.search(folded)
                or prohibits_web(folded))


def prohibits_writes(folded: str) -> bool:
    topic = _ARTIFACT_TOPIC.search(folded)
    return bool(_NO_SAVE.search(folded) or _SAVE_NEGATION.search(folded)
                or (topic and _NO_ARTIFACT.search(folded[:topic.start()])))


def prohibits_memory(folded: str) -> bool:
    return bool(_NO_MEMORY.search(folded))


def _artifact_steps(text: str) -> Tuple[str, ...]:
    folded = intent_text(PAGE_URL.sub(
        lambda match: " link " + match[0].removeprefix(match[0].rstrip(".,!;")), text))
    clauses = [clause.strip() for clause in re.split(
        r"[!?;]+|(?<!\bca)(?<!\bbzw)(?<!\busw)(?<!\bdr)(?<!\bnr)\.(?=\s|$)", folded)]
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
    if (long_output_size(text) is not None
            and re.match(_REQUEST_PREFIX + rf"(?:{_CREATE}|{_MODAL})\b", folded)
            and re.search(rf"\b{_CREATE}\b", folded)
            and not _EXISTING_ARTIFACT.search(folded)):
        if allows_web and _CURRENT_OR_RESEARCH.search(folded):
            return RESEARCH_AND_WRITE
        return WRITE_NOTE
    return ()


def needs_artifact_research(text: str) -> bool:
    """Whether a named long-form task explicitly needs current sources."""
    return _artifact_steps(text) in (RESEARCH_AND_WRITE, FETCH_AND_WRITE)

_LONG_PROMPT_CHARS = 500
_LONG_PROMPT_WORDS = 35
_MANY_QUESTIONS = 2
_LONG_OUTPUT_TOKENS = 512

# Work that needs more than one short hop: a source to weigh, not a fact to
# look up. Written on folded text (umlauts already expanded to ae/oe/ue).
_ANALYSIS = re.compile(
    r"\b(dossier\w*|analys\w*|auswert\w*|vergleich\w*|vergleiche\w*|vergl(?:ich|te)|"
    r"gegenueberstell\w*|compare\w*|comparison\w*|"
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
_SIZE_NUMBER = r"(?:[1-9]\d{0,2}(?:[.,]\d{3}){1,2}|[1-9]\d{0,6})"
_OUTPUT_SIZE = re.compile(
    rf"\b({_SIZE_NUMBER})(?:\s*(?:bis|und|to|[-–—])\s*({_SIZE_NUMBER}))?"
    r"(?:\s+|-)((?:woerter(?:n)?|words?|zeichen|characters?|chars?|seiten?|pages?))\b")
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
_SWARM_MODE_HINT = re.compile(
    r"\b(?:im\s+schwarm|per\s+schwarm|mit\s+(?:dem\s+)?schwarm|im\s+swarm|"
    r"per\s+swarm|with\s+swarm|swarm[- ]?modus|schwarm[- ]?modus|"
    r"parallel(?:\s+schreiben|\s+erstellen|\s+im\s+fleet)?|ueber\s+die\s+fleet)\b")
_SEQUENTIAL_MODE_HINT = re.compile(
    r"\b(?:sequen[tz]iell|sequential|ohne\s+(?:schwarm|swarm)|einzeln\s+hintereinander|single[- ]?worker)\b")
_WORKERS_HINT = re.compile(
    r"\b(?:mit\s+)?(1[0-6]|[1-9])\s*(?:parallel(?:en)?\s+)?(?:workern?|arbeitern?|agenten|agents?)\b")
_DOSSIER_SETTINGS_TOPIC = re.compile(
    r"\b(?:dossier[- ]?(?:einstellung\w*|limit\w*|grenze\w*|laenge\w*|umfang\w*|konfig\w*|"
    r"settings?|config\w*|modus|mode|schwarm|swarm|worker\w*|abschnitt\w*|sektion\w*)|"
    r"(?:schwarm|swarm)[- ]?(?:einstellung\w*|modus|mode|worker\w*|konfig\w*|settings?|config\w*)|"
    r"(?:limit\w*|grenze\w*|einstellung\w*|laenge\w*|umfang\w*|worker\w*|modus|mode)\b[^.!?;]*\bdossiers?\b|"
    r"\bdossiers?\b[^.!?;]*\b(?:limit\w*|grenze\w*|einstellung\w*|laenge\w*|umfang\w*|worker\w*|modus|mode|schwarm|swarm)\b|"
    r"maximale[rn]?\s+dossier\w*)\b")
_DOSSIER_SETTINGS_VERB = re.compile(
    r"\b(?:zeig\w*|wie\s+(?:sind|ist|lang|viel|hoch)|darf\s+ein\s+dossier|"
    r"stell\w*|setz\w*|aender\w*|erhoeh\w*|senk\w*|aktivier\w*|deaktivier\w*|"
    r"schalt\w*|konfigurier\w*|zuruecksetz\w*|"
    r"show|get|set|change|raise|increase|enable|disable|configure|reset)\b")


def dossier_mode_override(text: str) -> str:
    """Detect an inline per-request execution mode hint (swarm or sequential)."""
    folded = intent_text(text or "")
    if _SEQUENTIAL_MODE_HINT.search(folded):
        return "sequential"
    if _SWARM_MODE_HINT.search(folded) or _WORKERS_HINT.search(folded):
        return "swarm"
    return ""


def dossier_workers_override(text: str):
    """Detect an explicit per-request worker count (1..16) in dialog."""
    match = _WORKERS_HINT.search(intent_text(text or ""))
    return int(match[1]) if match else None


_EXPORT_FORMAT_NOUN = (
    r"(?:docx|odt|rtf|xlsx|draw\.?io|diagrams\.net|"
    r"word[- ]?(?:datei\w*|dokument\w*)|excel(?:[- ]?(?:tabelle\w*|datei\w*|mappe\w*))?|"
    r"csv[- ]?(?:datei\w*|tabelle\w*|export\w*)|svg[- ]?(?:diagramm\w*|grafik\w*|datei\w*|export\w*)|"
    r"pdf[- ]?(?:export\w*|datei\w*|dokument\w*)|html[- ]?(?:export\w*|datei\w*|dokument\w*))"
)
_EXPORT_VERB = re.compile(
    r"\b(?:exportier\w*|konvertier\w*|umwandel\w*|wandl\w*|export|convert)\b"
)
_EXPORT_FORMAT_TARGET = re.compile(
    rf"\b(?:als|in(?:\s+ein(?:e[mnrs]?)?)?|zu(?:\s+ein(?:er|em))?|nach|as(?:\s+an?)?|to|into)\s+"
    rf"(?:{ _EXPORT_FORMAT_NOUN }|csv|svg|pdf|html)\b"
)
_EXPORT_CREATE = re.compile(
    rf"\b(?:{_CREATE}|speicher(?:e|n)?|save)\b[^.!?;]*\b{_EXPORT_FORMAT_NOUN}\b"
)


def document_export_requested(text: str) -> bool:
    """True when the user asks to export or convert a note, table, or diagram locally."""
    raw = str(text or "")
    folded = intent_text(raw)
    if not folded or prohibits_writes(folded):
        return False
    if document_path(raw) and not _EXPORT_VERB.search(folded):
        return False
    if _EXPORT_VERB.search(folded) and (
        _EXPORT_FORMAT_TARGET.search(folded)
        or re.search(rf"\b(?:{_EXPORT_FORMAT_NOUN}|csv|svg|pdf|html|datei|dokument|tabelle|diagramm)\b", folded)
    ):
        return True
    if _EXPORT_CREATE.search(folded) or (
        _EXPORT_FORMAT_TARGET.search(folded)
        and re.search(r"\b(?:speicher\w*|erstell\w*|erzeug\w*|generier\w*|ausgeb\w*|save|generate)\b", folded)
    ):
        return True
    return False


def dossier_settings_requested(text: str) -> bool:
    """True when the user asks to inspect or update dossier/swarm configuration."""
    folded = intent_text(text or "")
    if not folded or _CREATE_REQUEST.search(folded):
        return False
    if _DOSSIER_SETTINGS_TOPIC.search(folded) and _DOSSIER_SETTINGS_VERB.search(folded):
        return True
    if re.search(r"\b(?:wie\s+(?:lang|viel\w*)\s+darf\s+ein\s+dossier|"
                 r"dossier[- ]?(?:einstellung\w*|settings?|config)\s*$)\b", folded):
        return True
    return False


def long_output_requested(text: str) -> bool:
    return long_output_size(text) is not None


_DE_UNITS = {
    "ein": 1, "eine": 1, "einen": 1, "einem": 1, "einer": 1, "eins": 1,
    "zwei": 2, "zwo": 2, "drei": 3, "vier": 4, "fuenf": 5, "sechs": 6,
    "sieben": 7, "acht": 8, "neun": 9,
}
_DE_TEENS = {
    "zehn": 10, "elf": 11, "zwoelf": 12, "dreizehn": 13, "vierzehn": 14,
    "fuenfzehn": 15, "sechzehn": 16, "siebzehn": 17, "achtzehn": 18, "neunzehn": 19,
}
_DE_TENS = {
    "zwanzig": 20, "dreissig": 30, "vierzig": 40, "fuenfzig": 50,
    "sechzig": 60, "siebzig": 70, "achtzig": 80, "neunzig": 90,
}
_EN_NUMS = {
    "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6,
    "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12,
    "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16,
    "seventeen": 17, "eighteen": 18, "nineteen": 19,
    "twenty": 20, "thirty": 30, "forty": 40, "fifty": 50,
    "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90,
}
_SIZE_UNIT_WORD = r"(?:woerter(?:n)?|words?|zeichen|characters?|chars?|seiten?|pages?)"
_K_SHORTHAND = re.compile(
    rf"\b([1-9]\d{{0,2}}(?:[.,]\d)?)k(?=\s*(?:(?:bis|und|to|[-–—])\s*\S+\s+)?{_SIZE_UNIT_WORD}\b)"
)
_NUMBER_WORD_TOKEN = (
    r"(?:(?:[a-z]+)?(?:tausend|hundert)(?:[a-z]+)?|"
    r"ein(?:e[nmrs]?|s)?|zwei|zwo|drei|vier|fuenf|sechs|sieben|acht|neun|"
    r"zehn|elf|zwoelf|(?:drei|vier|fuenf|sech|sieb|acht|neun)zehn|"
    r"(?:(?:ein|zwei|drei|vier|fuenf|sechs|sieben|acht|neun)und)?"
    r"(?:zwanzig|dreissig|vierzig|fuenfzig|sechzig|siebzig|achtzig|neunzig)|"
    r"one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|"
    r"thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|"
    r"twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety|hundred|thousand)"
)
_NUMBER_PHRASE = rf"(?:{_NUMBER_WORD_TOKEN}(?:[\s-]+{_NUMBER_WORD_TOKEN}){{0,4}})"
_WORD_SIZE_CONTEXT = re.compile(
    rf"\b({_NUMBER_PHRASE})(?:(\s*(?:bis|und|to|[-–—])\s*)({_NUMBER_PHRASE}|{_SIZE_NUMBER}))?"
    rf"((?:\s+|-){_SIZE_UNIT_WORD})\b"
)

# Code / file-path floor raise: questions naming source or configuration files
# need the large model unless answered by verified local document extraction.
_CODE_EXTENSION = (
    r"(?:toml|rs|py|ts|tsx|js|jsx|swift|json|ya?ml|sh|c|cc|cpp|h|hpp|sql|lock|env|service|plist)"
)
_CODE_FILEPATH = re.compile(
    rf"(?:^|(?<=[\s\"'`(]))(?:~/|\.\.?/)?[a-z0-9_.-]+(?:/[a-z0-9_.-]+)*\.{_CODE_EXTENSION}\b"
    r"|\b(?:cargo\.toml|makefile|dockerfile|cmakelists\.txt)\b"
)
_STRUCTURED_OUTPUT = re.compile(
    r"\b(?:json[- ]?schema|(?:strict|streng\w*|valid\w*|gueltig\w*|rein\w*)\s+"
    r"(?:json|yaml|toml|xml)|"
    r"(?:nur|ausschliesslich|exakt|only|strictly)\s+"
    r"(?:(?:als|in|mit|valid\w*|gueltig\w*)\s+){0,2}(?:json|yaml|toml|xml)|"
    r"(?:structured|struktur\w*|with|using|mit|als|in)\s+(?:an?\s+|ein\w*\s+)?openui\b|"
    r"openui[- ]?(?:summary|uebersicht|dashboard|block|ansicht|report|vergleich))\b"
)
# Domain-agnostic critique/verification of cited sources or factual claims.
_SOURCE_EVIDENCE_NOUN = (
    r"(?:quelle\w*|beleg\w*|link\w*|angab\w*|zahl\w*|wert\w*|behauptung\w*|"
    r"source\w*|citation\w*|reference\w*|figure\w*|number\w*|claim\w*)"
)
_SOURCE_CRITIQUE_CUE = (
    r"(?:allgemein\w*\s+(?:beschreibung\w*|uebersicht\w*|seite\w*|text\w*|info\w*)"
    r"|stimmt\s+(?:so\s+)?nicht|falsch\w*|fehler\w*|erfund\w*|halluzin\w*|"
    r"unbelegt\w*|nicht\s+belegt|belegt\s+(?:das\s+)?nicht|"
    r"steht\s+(?:da|dort|darin)?\s*(?:gar\s+)?nicht|keine\s+konkret\w*|"
    r"veraltet\w*|ungenau\w*|irrefuehr\w*|widerspr\w*|"
    r"(?:ueber)?pruef\w*|verifizier\w*|korrigier\w*|woher\s+hast\s+du|"
    r"generic\w*|wrong|incorrect|hallucinat\w*|made\s+up|unverified|"
    r"doesn'?t\s+(?:say|show|match)|not\s+in\s+the\s+source|fact[- ]?check|verify)"
)
_SOURCE_CRITIQUE = re.compile(
    rf"(?=\b.*{_SOURCE_EVIDENCE_NOUN}\b)(?=\b.*{_SOURCE_CRITIQUE_CUE}\b)"
    r"|\b(?:das\s+stimmt\s+(?:so\s+)?nicht|das\s+ist\s+falsch|"
    r"woher\s+hast\s+du\s+(?:diese|die)\s+(?:zahl\w*|wert\w*|angab\w*|info\w*)|"
    r"das\s+steht\s+(?:gar\s+)?nicht\s+in\s+(?:der|den|deiner)\s+quelle\w*|"
    r"that(?:'s|\s+is)\s+(?:wrong|incorrect|made\s+up)|"
    r"where\s+did\s+you\s+get\s+(?:that|those)\s+(?:number\w*|figure\w*|data))\b"
)
# Domain-agnostic time-bound external lookup: relative/explicit time cue plus
# a concrete external place/target (not local power, notes, memory, or clock).
_LIVE_TIME_CUE = re.compile(
    r"\b(?:heute|heutig\w*|morgen|morgig\w*|uebermorgen|gestern|aktuell\w*|"
    r"derzeit\w*|momentan|wochenende|naechst\w*\s+(?:woche|tage?)|"
    r"today|tomorrow|yesterday|tonight|currently|this\s+weekend|next\s+week)\b"
)
_EXTERNAL_TARGET_PHRASE = re.compile(
    r"\b(?:in|auf|an|am|fuer|nach|bei|beim|rund\s+um|near|around|for)\s+"
    r"(?:(?:der|dem|den|die|das|the)\s+)?"
    r"(?!(?:uns|mir|dir|mein\w*|unser\w*|dein\w*|my|our|haus|wohnung|"
    r"notiz\w*|kalender\w*|gedaechtnis|erinnerung\w*|chat|gespraech|"
    r"film|buch|roman|text|internet|web|netz|"
    r"heute|morgen|uebermorgen|gestern|jetzt|aktuell\w*|woche|wochenende|"
    r"tag|tage|monat|jahr|stunde|minute|uhr|zeit|today|tomorrow|yesterday|"
    r"allgemein\w*|detail|theorie|praxis|naehe)\b)[a-z][\w-]{2,}\b"
)
_PURE_CLOCK_QUESTION = re.compile(
    r"\b(?:wie\s+viel\s+uhr|wie\s+spaet|welches\s+datum|welcher\s+wochentag|"
    r"what\s+time\s+is\s+it|what\s+date\s+is\s+it)\b"
)


def external_live_fact_query(text: str) -> bool:
    """True for a time-bound question about an external place or target.

    Domain-agnostic: covers forecasts, schedules, prices, traffic, events, and
    openings without embedding domain keywords. Excludes local power, system
    status, personal notes/memory, pure clock queries, and offline requests.
    """
    raw = str(text or "")
    folded = intent_text(raw)
    if not folded:
        return False
    if (prohibits_web(folded) or local_power_requested(folded)
            or system_status_requested(folded) or local_lookup_scope(folded)
            or _PRIVATE_EVIDENCE.search(folded) or _PRIVATE_LOCATION.search(folded)
            or _WORDING_REQUEST.match(folded) or _FICTIONAL_VISIT.search(folded)
            or _PURE_CLOCK_QUESTION.search(folded)):
        return False
    has_time = bool(next(calendar_mentions(raw), None) or _LIVE_TIME_CUE.search(folded))
    if not has_time:
        return False
    return bool(_EXTERNAL_TARGET_PHRASE.search(folded))


def _parse_de_under_100(token: str):
    if not token:
        return 0
    if token in _DE_UNITS:
        return _DE_UNITS[token]
    if token in _DE_TEENS:
        return _DE_TEENS[token]
    if token in _DE_TENS:
        return _DE_TENS[token]
    if "und" in token:
        left, right = token.split("und", 1)
        if left in _DE_UNITS and right in _DE_TENS:
            return _DE_UNITS[left] + _DE_TENS[right]
    return None


def _parse_de_under_1000(token: str):
    if not token:
        return 0
    if "hundert" in token:
        left, right = token.split("hundert", 1)
        hundreds = 1 if not left else _DE_UNITS.get(left)
        if hundreds is None:
            return None
        rem = _parse_de_under_100(right) if right else 0
        if rem is None:
            return None
        return hundreds * 100 + rem
    return _parse_de_under_100(token)


def _parse_number_words(phrase: str):
    """Parse folded German or English spelled-out positive integers up to 999,999."""
    raw = phrase.strip().lower()
    if not raw:
        return None
    if re.fullmatch(_SIZE_NUMBER, raw):
        return int(raw.replace(".", "").replace(",", ""))
    compact = re.sub(r"[\s-]+", "", raw)
    if "tausend" in compact:
        left, right = compact.split("tausend", 1)
        thousands = 1 if not left else _parse_de_under_1000(left)
        if thousands is None or thousands <= 0:
            return None
        rem = _parse_de_under_1000(right) if right else 0
        if rem is None:
            return None
        return thousands * 1000 + rem
    de_val = _parse_de_under_1000(compact)
    if de_val is not None and de_val > 0:
        return de_val
    tokens = [tok for tok in re.split(r"[\s-]+", raw) if tok and tok != "and"]
    if not tokens:
        return None
    total, current, matched = 0, 0, False
    for tok in tokens:
        if tok in _EN_NUMS:
            current += _EN_NUMS[tok]
            matched = True
        elif tok == "hundred":
            current = (current or 1) * 100
            matched = True
        elif tok == "thousand":
            total += (current or 1) * 1000
            current = 0
            matched = True
        else:
            return None
    value = total + current
    return value if matched and value > 0 else None


def _normalize_size_numbers(folded: str) -> str:
    """Normalize spelled-out numbers and k-shorthand adjacent to output size units."""
    def repl_k(match):
        val = float(match[1].replace(",", "."))
        return str(int(round(val * 1000)))

    text = _K_SHORTHAND.sub(repl_k, folded)

    def repl_words(match):
        first = _parse_number_words(match[1])
        if first is None:
            return match[0]
        if match[3]:
            second = _parse_number_words(match[3])
            if second is None:
                return match[0]
            # Handle German shorthand like "drei bis fuenftausend woerter".
            if first < 100 and second >= 1000 and second % 1000 == 0:
                first *= 1000
            return f"{first}{match[2]}{second}{match[4]}"
        return f"{first}{match[4]}"

    return _WORD_SIZE_CONTEXT.sub(repl_words, text)


def long_output_size(text: str, *, words_per_page: int = 350):
    """Return the requested lower bound, optional upper bound, and unit."""
    for match in _OUTPUT_SIZE.finditer(_normalize_size_numbers(intent_text(text))):
        first, last = (int(value.replace(".", "").replace(",", "")) if value else None
                       for value in (match[1], match[2]))
        token = match[3]
        if token.startswith(("seite", "page")):
            first = first * words_per_page
            last = last * words_per_page if last is not None else None
            unit = "words"
        elif token.startswith(("woerter", "word")):
            unit = "words"
        else:
            unit = "characters"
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
    if len(folded.strip()) >= _LONG_PROMPT_CHARS or len(folded.split()) >= _LONG_PROMPT_WORDS:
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
    if not PAGE_URL.search(raw) and _CODE_FILEPATH.search(folded):
        features.append("code_file")
    if _STRUCTURED_OUTPUT.search(folded):
        features.append("structured_output")
    if _SOURCE_CRITIQUE.search(folded):
        features.append("source_critique")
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


_SOLAR_SUPPLY = (
    r"(?:(?:solar)?ueberschuss|sonnenstrom|sonnenenergie|pv(?:-anlage)?|solarstrom|balkonkraftwerk|"
    r"solar(?:\s+(?:surplus|generation|power|production|energy))?|pv\s+(?:generation|power|output)|"
    r"green\s+grid)")
_GATE_STATUS = (
    r"(?:powergate(?:[- ]?(?:status|modus|mode|freigabe\w*|budget|tier|verdict|grant))?|"
    r"(?:power|solar|energie|energy|strom)[- ]?(?:status|budget|surplus|generation))")
_METER_TOPIC = (
    rf"(?:{_SOLAR_SUPPLY}|{_GATE_STATUS}|watt|watts|kwh|akku|hausakku|akkustand|batterie|heimbatterie|"
    r"batteriestand|energiestatus|stromstatus|strom|netzstrom|energie|energy|wechselrichter|inverter|"
    r"freigabe\w*|surplus|battery|soc|grid|solar)")
_POWER_WORD = re.compile(rf"\b{_METER_TOPIC}\b")
_LOCAL_METER = re.compile(
    r"\b(?:bei uns|hier im haus|hier vor ort|haben wir|ziehen wir|produzieren wir|at home|here)\b|"
    rf"\b(?:unser|mein|our|my|current|live|local|active)(?:e[mnrs]?)?\s+"
    rf"(?:(?:local|active|current)\s+){{0,2}}{_METER_TOPIC}\b")
_METER_STATE = (
    rf"(?:akku(?:stand)?|batteriestand|hausakku|heimbatterie|(?:solar)?ueberschuss|"
    rf"{_GATE_STATUS}|energiestatus|stromstatus|pv-leistung|freigabe\w*|"
    r"solar\s+(?:surplus|generation|power)|battery\s+(?:soc|level|state)|energy\s+(?:status|budget|efficiency))")
_NAMED_METER_STATE = re.compile(
    rf"\b(?:der|die|das|den|dem|the) {_METER_STATE}"
    r"(?:\s+(?:gerade|aktuell|jetzt|momentan|denn|bitte|now|currently|right now))*\s*$")
_LIVE_NOW = re.compile(r"\b(?:gerade|aktuell|jetzt|momentan|currently|now|live)\b")
_METER_QUESTION = re.compile(
    r"\b(?:wie\s*viel|wie voll|wie hoch|wie steht|wie ist|status|zeig(?:e)?|"
    r"was zeigt|was liefert|was sagt|welches tier|wie lange|"
    r"check|show|report|list|compare|summarize|summary|overview|what(?:'s|\s+is)|how\s+(?:much|full|high))\b")
_POWERGATE_META = re.compile(
    r"\b(?:wie funktioniert|erklaer\w*|beschreib\w*|was ist (?:ein |das )?powergate|"
    r"how does\b[^.!?]*\bpowergate|explain\b[^.!?]*\bpowergate|what is\b[^.!?]*\bpowergate)\b")
_POWERGATE_LIVE = re.compile(
    r"\b(?:powergate\b[^.!?]*\b(?:gerade|aktuell|jetzt|momentan|currently|now|live|status|freigabe\w*|frei|tier|budget|modus|mode|verdict|grant)|"
    r"(?:status|freigabe\w*|tier|budget|verdict|grant)\b[^.!?]*\bpowergate)\b")
_SOLAR_DEVICE_QUESTION = re.compile(
    rf"\b(?:(?:reicht|ist genug|haben wir(?: gerade| jetzt| aktuell)? genug|is there enough|do we have enough)\b"
    rf"[^.!?]*\b{_SOLAR_SUPPLY}\b|"
    rf"(?:kann ich|koennen wir|can (?:i|we))\b(?=[^.!?]*\b{_SOLAR_SUPPLY}\b)"
    r"[^.!?]*\b(?:betreiben|anschalten|einschalten|starten|laufen lassen|nutzen|waschen|run|start|use)\b)")
_BARE_METER = re.compile(
    rf"^(?:energiestatus|stromstatus|akkustand|batteriestand|ueberschuss|"
    rf"{_GATE_STATUS}|solar(?:ueberschuss|leistung|\s+(?:status|surplus|generation))?|"
    r"sonne|pv(?:-leistung)?|akku|power(?:\s+status)?|energy(?:\s+status)?|battery(?:\s+soc)?)[?.! ]*$")


def local_power_requested(folded: str) -> bool:
    """Recognize a request for this installation's live readings."""
    for clause in re.split(r"[?!;]|\.(?:\s|$)|\bund (?:dann |danach )?|\band (?:then )?", folded):
        stripped = clause.strip()
        if _BARE_METER.fullmatch(stripped):
            return True
        if not _POWER_WORD.search(clause) or is_unit_calculation(clause):
            continue
        if _POWERGATE_META.search(clause):
            continue
        if _POWERGATE_LIVE.search(clause):
            return True
        local = _LOCAL_METER.search(clause)
        if _METER_QUESTION.search(clause) and (local or _NAMED_METER_STATE.search(clause)):
            return True
        if _SOLAR_DEVICE_QUESTION.search(clause) and (local or _LIVE_NOW.search(clause)):
            return True
    return False


_SYSTEM_STRONG = re.compile(
    r"\b(?:system|cluster|flotte|fleet|hardware|geraet\w*|device\w*|rechner\w*|"
    r"maschine\w*|host\w*|knoten|node\w*|worker\w*|channel\w*|lane\w*|gpu\w*|npu\w*|"
    r"accelerator\w*|auslastung|kapazitaet\w*|capabilit\w*|capacity|utilization)\b")
_SYSTEM_MODELS = re.compile(r"\bmodell?\w*\b")
_SYSTEM_STATUS_WORD = re.compile(
    r"\b(?:status|uebersicht|zustand|zeig\w*|liste|nenne|welche\w*|wer|was|"
    r"wie viele|wie geht|wie ist|wie steht|wie hoch|wie voll|gibt es|laeuft|laufen|"
    r"erreichbar|online|offline|verfuegbar|belegt|ausgelastet|frei|bereit|aktiv|da|"
    r"check|show|list|compare|overview|summary|summarize|report|inspect|efficiency|"
    r"active|running|ready|available|idle|standby|busy|warm|cold|loaded|reachable|"
    r"free|slots?|draw|power|energy|solar|surplus|which|what|how\s+many|currently|live|local)\b")
_SYSTEM_MODEL_WORD = re.compile(
    r"\b(?:welche\w*|laufen|laeuft|geladen|verfuegbar|bereit|aktiv|im haus|"
    r"bei uns|gerade|aktuell|jetzt|status|uebersicht|zeig\w*|"
    r"which|running|loaded|available|ready|active|local|currently|live|now|"
    r"overview|summary|compare|list|show|check)\b")
_SYSTEM_META = re.compile(
    r"\b(?:was ist (?:ein|eine|einer|einen|einem)|was sind|wie funktioniert|"
    r"erklaer\w*|beschreib\w*|"
    r"what (?:is|are) (?:a|an|the)?|how (?:does|do)|explain|describe)\b")
_SYSTEM_BARE = re.compile(
    r"^(?:(?:der|die|das|the) )?(?:system(?:\s*status|\s*uebersicht|\s*zustand|\s*overview)?|"
    r"cluster(?:\s*status)?|geraete(?:status|uebersicht)?|devices?|flotte|fleet(?:\s*status|\s*overview)?|"
    r"hardware|workers?|auslastung|modelle?|models?|was laeuft(?: gerade)?|"
    r"what(?:'s|\s+is)\s+running|wer ist (?:da|online)|"
    r"laeuft alles(?: rund)?|alles (?:ok|okay|gut))[?.! ]*$")


_WORKSPACE_MENTION = re.compile(
    r"\b(?:edge\s*-?\s*ever|edgeever|workspace|arbeitsbereich|notizbuch|notizbuecher|memos?)\b"
    r"|@fluxibri\b[^.!?\n]{0,60}\b(?:kommentar\w*|checkbox\w*|marker\w*|notiz\w*|aufgabe\w*)\b"
    r"|\b(?:kommentar\w*|checkbox\w*|marker\w*)\b[^.!?\n]{0,60}@fluxibri\b"
)
_WORKSPACE_LOCAL_HINT = re.compile(
    r"\b(?:haushaltsnotiz\w*|lokal\w*\s+notiz\w*|\.fluxibri/notes)\b"
)
_WORKSPACE_WRITE = re.compile(
    r"\b(?:erstell\w*|anleg\w*|schreib\w*|speicher\w*|aktualisier\w*|bearbeit\w*|"
    r"ergaenz\w*|aender\w*|notier\w*|leg\w*\s+an|exportier\w*|"
    r"abarbeit\w*|beantwort\w*|erledig\w*|loes\w*|aufloes\w*|resolv\w*|verarbeit\w*|hinzufueg\w*)\b"
)
_WORKSPACE_EDIT_EXISTING = re.compile(
    r"@fluxibri\b|\b(?:kommentar\w*|aktualisier\w*|bearbeit\w*|ergaenz\w*|aender\w*|"
    r"abarbeit\w*|beantwort\w*|erledig\w*|aufloes\w*|resolv\w*|verarbeit\w*|hinzufueg\w*)\b"
)
_WORKSPACE_MEMO_ID = re.compile(r"\bmemo_[a-zA-Z0-9]{6,}\b")


def workspace_memo_id(text: str) -> str:
    match = _WORKSPACE_MEMO_ID.search(str(text or ""))
    return match.group(0) if match else ""


def workspace_requested(folded: str) -> bool:
    return bool(_WORKSPACE_MENTION.search(folded or ""))


_SHORT_CONFIRMATION = re.compile(
    r"^(?:ja|jo|jup|gerne?|ja\s+gerne?|ja\s+bitte|klar|sicher|ok|okay|pas?st|"
    r"mach\s+das|leg(?:e)?\s+sie\s+an|erstell(?:e)?\s+sie|bitte|los|alles\s+klar)[!. ]*$"
)
_OFFER_NOTE_WRITE = re.compile(
    r"\bnotiz\b[^.!?\n]{0,80}\b(?:anleg\w*|erstell\w*|speicher\w*|schreib\w*)\b"
    r"|\b(?:anleg\w*|erstell\w*|speicher\w*|schreib\w*)\b[^.!?\n]{0,80}\bnotiz\b"
)


def is_short_confirmation(text: str) -> bool:
    return bool(_SHORT_CONFIRMATION.fullmatch(intent_text(text or "")))


def assistant_offered_note_tool(assistant_text: str) -> str:
    """Return 'workspace_write' or 'note_write' when the prior reply offered to save a note."""
    folded = intent_text(assistant_text or "")
    if not folded or not _OFFER_NOTE_WRITE.search(folded):
        return ""
    if workspace_requested(folded) and not workspace_local_explicit(folded):
        return "workspace_write"
    return "note_write"


def workspace_local_explicit(folded: str) -> bool:
    return bool(_WORKSPACE_LOCAL_HINT.search(folded or ""))


def workspace_write_requested(folded: str) -> bool:
    return workspace_requested(folded) and bool(_WORKSPACE_WRITE.search(folded or "")) and not prohibits_writes(folded or "")


def workspace_tool_for_turn(text: str) -> str:
    folded = intent_text(text or "")
    if not workspace_requested(folded) or workspace_local_explicit(folded):
        return ""
    if workspace_memo_id(text):
        return "workspace_read"
    if workspace_write_requested(folded) and not _WORKSPACE_EDIT_EXISTING.search(folded):
        return "workspace_write"
    return "workspace_list"


def system_status_requested(folded: str) -> bool:
    """Recognize a request for a plain overview of devices, models and load."""
    for clause in re.split(r"[?!;]|\.(?:\s|$)|\bund\b|\band\b", folded):
        stripped = clause.strip()
        if not stripped:
            continue
        if _SYSTEM_BARE.fullmatch(stripped):
            return True
        if re.search(
                r"\b(?:ist|sind)\s+(?:denn\s+)?(?:gerade\s+)?(?:alles|alle)\s+"
                r"(?:erreichbar|online|offline|bereit|verfuegbar|ok|okay|gut|frei)\b",
                stripped):
            return True
        if _SYSTEM_META.search(stripped):
            continue
        if (_SYSTEM_STRONG.search(stripped)
                and _SYSTEM_STATUS_WORD.search(stripped)):
            return True
        if (_SYSTEM_MODELS.search(stripped)
                and _SYSTEM_MODEL_WORD.search(stripped)):
            return True
    return False


def tool_prohibitions(text: str) -> frozenset[str]:
    """Explicit limits on the current request, including a continuation."""
    folded = intent_text(text)
    denied = WEB_READ_TOOLS if prohibits_web(folded) or _browser_action(text) else frozenset()
    if not browser_target(text):
        denied = denied | {"browser_open"}
    if prohibits_memory(folded):
        denied = denied | {"memory_search", "memory_save"}
    return denied | MUTATING_TOOLS if prohibits_writes(folded) else denied


@dataclass(frozen=True)
class TurnPlan:
    requirement: Requirement
    floor: str
    model: str
    access: ToolAccess
    tools: Tuple[str, ...] = ()
    prepare: bool = False
    tool_budget: int = 0
    work_steps: Tuple[str, ...] = ()
    public_lookup: bool = False

    @property
    def tools_disabled(self) -> bool:
        return not self.access.allowed(next_tool=self.tools[0] if self.tools else "")

    @property
    def denied_tools(self) -> Tuple[str, ...]:
        return tuple(sorted(self.access.available - self.access.allowed()))

    def pi_options(self) -> dict:
        options = {"required_tier": self.floor}
        if self.access.private_context:
            options["private_context"] = True
        if self.access.closed or (self.access.available and self.tools_disabled):
            options["disable_tools"] = True
        elif self.tools:
            options["required_tool"] = self.tools[0]
            if len(self.tools) > 1:
                options["followup_tool"] = self.tools[1]
            if self.prepare:
                options["prepare_tool"] = self.tools[0]
        if self.model == SMALL_ROUTE:
            options["prefer_small"] = True
        if not options.get("disable_tools") and self.denied_tools:
            options["denied_tools"] = self.denied_tools
        if self.tool_budget:
            options["tool_budget"] = self.tool_budget
        if self.public_lookup and not options.get("disable_tools"):
            options["public_lookup"] = True
        return options


def plan_turn(text: str, *, calibration=None, explicit_tier: str = "",
              operator_model: str = "", job_class: str = "interactive",
              tools=(), required_tool: str = "", capability_only: bool = False,
              infer_work: bool = True, tool_budget: int = 0,
              work_steps=None, permission_text: str | None = None,
              has_context: bool = False) -> TurnPlan:
    """Plan a turn from intent and the tools the caller actually exposes."""
    available = frozenset(tools)
    permission_text = text if permission_text is None else permission_text
    folded = intent_text(permission_text)
    denied = set(tool_prohibitions(permission_text))
    if "power_status" in available and not local_power_requested(folded):
        denied.add("power_status")
    if "system_status" in available and not system_status_requested(folded):
        denied.add("system_status")
    ws_active = workspace_requested(folded) and not workspace_local_explicit(folded)
    if not workspace_requested(folded):
        denied.update({"workspace_list", "workspace_read", "workspace_write"} & available)
    elif ws_active:
        denied.update({"note_list", "note_read", "note_write"} & available)
    if required_tool in denied:
        required_tool = ""
    if "memory_search" in available:
        if required_tool == "memory_search":
            denied.update(PUBLIC_TOOLS)
        else:
            denied.add("memory_search")
    inferred = ()
    if work_steps is None and infer_work and required_tool in (
            "", "web_search", "web_fetch", "note_write", "power_status",
            "system_status", "current_time"):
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
    if not ws_active:
        permitted_writes.update(tool for _, tool in write_intents(folded))
        if _WIKI_EDIT.search(folded):
            permitted_writes.add("note_write")
    if "workspace_write" in available and workspace_write_requested(folded):
        permitted_writes.add("workspace_write")
    ws_tool = workspace_tool_for_turn(permission_text) if ws_active and not planned_work and not completed_work else ""
    if ws_tool and ws_tool in available - denied and not required_tool and not capability_only:
        required_tool = ws_tool
    if "dossier_settings" in available and dossier_settings_requested(folded):
        permitted_writes.add("dossier_settings")
        if not required_tool and not planned_work:
            required_tool = "dossier_settings"
    if "document_export" in available and document_export_requested(permission_text):
        permitted_writes.add("document_export")
        if not required_tool and not planned_work and not permitted_writes - {"document_export"}:
            required_tool = "document_export"
    denied.update(MUTATING_TOOLS - permitted_writes)
    if required_tool in denied:
        required_tool = ""
    evidence_tool = (public_evidence_tool(permission_text, has_context=has_context)
                     if WEB_READ_TOOLS & available else "")
    if not (required_tool or planned_work or completed_work or permitted_writes or capability_only):
        if evidence_tool in available - denied:
            required_tool = evidence_tool
    if planned_work or completed_work:
        sequence = planned_work
        requirement = required_tier(text, explicit="large")
    elif capability_only and not required_tool:
        sequence = ()
        requirement = Requirement("small", "capability_question")
    else:
        sequence = (required_tool,) if required_tool in available else ()
        requirement = required_tier(text, explicit=explicit_tier)
        if not (explicit_tier or operator_model or required_tool):
            requirement = choose_tier(requirement, calibration)
    # Live web lookups require reliable structured tool calls and grounded
    # synthesis; the smallest edge model tends to skip tool_choice and
    # hallucinate current facts instead.
    if (not explicit_tier and not operator_model and not planned_work and not completed_work
            and job_class == "interactive" and requirement.tier == "small"
            and sequence in (("web_search",), ("web_fetch",))
            and not dated_opening_request(text)):
        requirement = Requirement("large", "web_lookup", requirement.features + ("web_lookup",))
    if (not explicit_tier and not operator_model and not planned_work and not completed_work
            and job_class == "interactive" and requirement.tier == "small"
            and sequence in (("workspace_list",), ("workspace_read",), ("workspace_write",))):
        requirement = Requirement("large", "workspace", requirement.features + ("workspace",))
    floor = "" if operator_model and not (planned_work or completed_work) else requirement.tier
    # Time-bound external-fact questions keep floor="small" (so Powergate still
    # admits them under low solar surplus) but avoid pinning SMALL_ROUTE so
    # Powergate serves the large model whenever solar surplus covers it.
    prefer_small_route = (
        floor == "small"
        and not (job_class == "interactive" and not capability_only and external_live_fact_query(text))
    )
    model = operator_model or (SMALL_ROUTE if prefer_small_route else "")
    public_lookup = (job_class == "interactive" and not planned_work and not permitted_writes
                     and not ({"analysis", "long_output"} & set(requirement.features))
                     and (sequence == ("web_search",)
                          or (sequence == ("web_fetch",) and evidence_tool == "web_fetch"))
                     and not dated_opening_request(text))
    if public_lookup and sequence == ("web_search",):
        denied.update(available - WEB_READ_TOOLS)
    access = ToolAccess(available, available - denied,
                        closed=completed_work or (capability_only and not sequence))
    return TurnPlan(requirement, floor, model, access, sequence,
                    prepare=(not operator_model and job_class == "interactive"
                             and floor == "large" and bool(sequence)
                             and sequence[0] in PREPARATION_TOOLS),
                    tool_budget=0 if completed_work else max(
                        tool_budget,
                        4 if ("workspace_write" in permitted_writes and sequence in (("workspace_list",), ("workspace_read",))) else 0,
                        2 if floor == "large" and available else 0,
                        len(sequence) if len(sequence) > 1 else 0),
                    work_steps=planned_work,
                    public_lookup=public_lookup)

def select_tools(text, *, available=FLUXIBRI_TOOL_NAMES, lessons=(), no_memory=False,
                 browser_url="", memory_available=True, required_tool=""):
    """Select relevant tools from the existing catalog for a turn.

    Pure function: delegates permission and intent gating to :func:`plan_turn`
    so tool-denial rules live in one place without importing ``tool_intent``.
    """
    del lessons
    available_names = [name for name in (available or FLUXIBRI_TOOL_NAMES)
                       if name in FLUXIBRI_TOOL_NAMES]
    if not available_names:
        available_names = [name for name in FLUXIBRI_TOOL_NAMES]
    raw = text or ""
    folded = intent_text(raw)
    eligible = [
        name for name in available_names
        if not ((no_memory or not memory_available) and name in ("memory_search", "memory_save"))
        and not (not browser_url and name == "browser_open")
        and not (not document_path(raw) and name == "document_read")
    ]
    forced = required_tool
    if not forced:
        scope = local_lookup_scope(folded)
        if scope == "memory":
            forced = "memory_search"
        elif scope == "notes":
            forced = "note_list"
        elif document_path(raw):
            forced = "document_read"
        elif browser_target(raw):
            forced = "browser_open"
    plan = plan_turn(raw, tools=tuple(eligible), required_tool=forced)
    selected_set = set(plan.access.available - set(plan.denied_tools))
    if forced in eligible and forced not in plan.denied_tools:
        selected_set.add(forced)
    return tuple(name for name in FLUXIBRI_TOOL_NAMES if name in selected_set)


strategic_tools = select_tools
strategic_tool_selection = select_tools
