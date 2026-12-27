"""Shared intent rules for the household tool catalog."""

import re

from .search_core import dated_opening_request
from .tools import document_path
from .work_recall import research_followup
from .task_profile import (
    browser_target, explicit_fetch_requested, intent_text, is_weather_query, local_lookup_scope,
    local_power_requested, needs_artifact_research, prohibits_web, prohibits_writes,
    public_evidence_tool, required_tier, system_status_requested, tool_prohibitions,
    workspace_requested, workspace_tool_for_turn, write_intents,
)
from .tool_catalog import WEATHER_TOOL

_WEATHER = re.compile(r"\b(?:wetter|wettervorhersage|wetterbericht|wetterlage|weather)\b")
_WEATHER_STATUS = re.compile(
    r"\b(?:heute|morgen|uebermorgen|aktuell|gerade|wochenende|today|tomorrow|weekend|forecast)\b|"
    r"\bwie (?:ist|wird) (?:denn )?(?:das )?wetter\b|^(?:wetter|wettervorhersage|wetterbericht|weather)(?:\s+[\w-]+){0,4}[?.!]*$")
_PRECIPITATION_FORECAST = re.compile(
    r"\b(?:regnet|schneit|stuermt|gewittert) es\b[^.!?]*\b(?:heute|morgen|uebermorgen|am wochenende|draussen|in\s+\w)\b|"
    r"\b(?:will it|is it going to) (?:rain|snow)\b")
_OPENING_HOURS = re.compile(
    r"\b(?:hat|ist)\b[^.!?]*\b(?:heute|morgen|jetzt)\b[^.!?]*\b(?:offen|geoeffnet)\b|"
    r"^oeffnungszeiten\s+\w")
_WEB_COMMAND = re.compile(
    r"(?:^|[.!?;]\s*|\b(?:aber|und dann|und|danach|anschliessend)\s+)"
    r"(?:(?:also|okay|ok|ja|nein|doch|jetzt|nun|gerne?|bitte|hallo|hey|hi|moin|fluxibri|aeh|aehm)[, ]+)*"
    r"(?:suche\b|such (?:(?:noch|mal|bitte|gezielt|weiter|genauer|intensiver|gruendlicher|ausfuehrlicher|fuer mich|mir|uns)\s+){0,4}(?:nach|im)\b|recherchiere\b|"
    r"google\b|schau(?:e)? (?:bitte )?nach\b|"
    r"(?:mach(?:e)?|fuehr(?:e)?)\s+(?:(?:mir|uns|bitte|mal|jetzt|nun|dazu)\s+)*"
    r"(?:eine\s+)?(?:[\w-]+\s+){0,2}recherch(?:e|en)\b)")
_RESEARCH_BASIS = re.compile(
    r"\b(?:basierend auf|auf (?:der )?(?:grundlage|basis))\s+"
    r"(?:dein(?:er|en)|einer|neuer|eigener)\s+(?:eigenen?\s+)?recherch(?:e|en)\b")
_RESEARCH_QUALIFIER = (
    r"(?:(?:hoch|brand)?aktuell\w*|neuest\w*|neu(?:er|en|em)|frisch\w*|umfassend\w*|"
    r"gruendlich\w*|eigen(?:er|en)|live|online|web|internet)"
)
_RESEARCH_ENRICHMENT = re.compile(
    rf"(?=[^.!?]*\b(?:reichere|anreichern|ergaenz(?:e|en)?|aktualisier(?:e|en)?|"
    rf"erweiter(?:e|n)?|ueberarbeit(?:e|en)?|vervollstaendig(?:e|en)?|"
    rf"unterfuetter(?:e|n)?|beleg(?:e|en)?)\b)"
    rf"[^.!?]*\b(?:(?:mit|durch|anhand)\s+(?:ein(?:er|em)\s+)?(?:{_RESEARCH_QUALIFIER}[-\s]+)*"
    rf"(?:recherch(?:e|en)|web[- ]?suche)\b|"
    rf"(?:(?:hoch|brand)?aktuell\w*|neuest\w*)\s+(?:[\w-]+\s+){{0,2}}"
    rf"(?:recherch\w*|quellen?|studien|erkenntniss\w*|ergebniss\w*|forschungen|entwicklungen|news|nachrichten)\b|"
    rf"(?:mit|inkl\.?|inklusive|samt)\s+(?:[\w-]+\s+){{0,3}}"
    rf"(?:quellen?|quellne|quelen|webseitenbild\w*|bilder?|bildenr|fotos?|kart(?:en|ne)ausschnit\w*|maps?)\b)"
)
_CURRENT_FINDINGS = (
    r"(?:erkenntniss\w*|forschungsergebniss\w*|forschungen|entwicklung\w*|"
    r"studien|projekten?|news|nachrichten)"
)
_CURRENT_TOPIC_RESEARCH = re.compile(
    rf"\b(?:mit|inklusive|samt)\s+(?:den\s+)?(?:(?:hoch|brand)?aktuell\w*|neuest\w*)\s+"
    rf"(?:[\w-]+\s+){{0,2}}{_CURRENT_FINDINGS}\b"
    rf"|\b(?:was sind|welche\s+{_CURRENT_FINDINGS}\s+gibt es|wie ist der aktuelle stand)\b"
    rf"[^.!?]*\b(?:(?:hoch|brand)?aktuell\w*|neuest\w*)\s+(?:[\w-]+\s+){{0,2}}{_CURRENT_FINDINGS}\b"
    rf"|\bwas sind(?:\s+(?:denn|da|dabei|dort|aktuell|gerade))*\s+die\s+"
    rf"(?:(?:hoch|brand)?aktuell\w*|neuest\w*)\s+(?:[\w-]+\s+){{0,2}}{_CURRENT_FINDINGS}\b"
)
_META_EXPLANATION = re.compile(
    r"^(?:(?:hallo|hey|hi|moin|fluxibri|bitte)[, ]+)*"
    r"(?:was ist\s+ein(?:e|en|em|er)?\b|"
    r"(?:kannst|koenntest|wuerdest)\s+du\s+(?:mir\s+|uns\s+|bitte\s+)*erklaer\w*,\s*(?:was|wie|wozu)\b|"
    r"erklaer(?:e)?\s+(?:mir\s+|uns\s+|bitte\s+)*(?:was|wie|wozu)\b)"
)
_NOTE_LABEL = r"(?:[\w-]*notiz|einkaufsliste)"


def _explicit_current_research(folded: str):
    if _META_EXPLANATION.search(folded):
        return None
    for clause in re.split(r"[.!?;]+", folded):
        clause = clause.strip()
        if not clause or _META_EXPLANATION.search(clause):
            continue
        match = _RESEARCH_ENRICHMENT.search(clause) or _CURRENT_TOPIC_RESEARCH.search(clause)
        if match:
            return match
    return None


class ToolIntent:
    """Identify unambiguous tool requests before starting a model."""

    CAPABILITY_QUESTION = re.compile(
        r"\b(kannst du|koenntest du|wuerdest du|koennen sie|was kannst|welche aufgaben|"
        r"welche werkzeuge|bist du in der lage)\b")
    WEB_REQUEST_MODAL = re.compile(
        r"\b(kannst du|kannste|koenntest du|könntest du|wuerdest du|würdest du|"
        r"koennen sie|können sie)\b")
    WEB_PLACE = re.compile(r"\b(internet|web|netz)\b")
    WEB_SEARCH_VERB = re.compile(
        r"\b(recherchier\w*|googl\w*|herausfind\w*|rausfind\w*|"
        r"nachschau\w*|such\w*|anreichern|reichere)\b", flags=re.IGNORECASE)
    WEB_REQUEST_FILLER = frozenset(
        "aber auch bitte das dem den denn der die doch eben eigentlich ein eine "
        "einen gar fluxibri halt hier im in internet jetzt mal mir netz "
        "nicht noch oder schon selbst selber ueber über "
        "ueberhaupt überhaupt und vom von web wirklich zu zum zur".split())
    # "etwas/was", a named topic after "nach", or explicit information.
    # "kannst du im Internet recherchieren?" has none: it asks about a
    # capability. "kannst du etwas im Internet?" is an elliptical ORDER,
    # even though the verb fell off the end (field case, 2026-12-02).
    WEB_REQUEST_OBJECT = re.compile(
        r"\b(etwas|was|infos?|informationen|das|dies|jenes|"
        r"nach\s+\S+|herausfinden|rausfinden)\b")
    # Two tiers, learned the field way (2026-12-02): Germans phrase orders
    # as questions — "Kannst du dir merken, dass…" is an ORDER, while
    # "Kannst du im Internet recherchieren?" is small talk about abilities.
    # Tier 1 wins over the modal guard; a concrete web request is tier 1 too.
    _READ_INTENTS = (
        (("welche notizen", "liste die notizen", "liste meine notizen",
          r"(?:kannst|koenntest) du (?:mir |bitte )*(?:die|meine|unsere) notizen (?:auflisten|anzeigen)",
          r"zeig(?:e)? (?:mir )?(?:die|meine|unsere|vorhandene) notizen"), "note_list"),
        (("lies die notiz", "lies mir die notiz", "lies meine notiz",
          "was steht in der notiz", "die notiz vorlesen",
          r"lies (?:mir )?(?:die|meine|unsere) einkaufsliste",
          rf"(?:kannst|koenntest) du (?:mir |bitte )*(?:die|meine|unsere) {_NOTE_LABEL}[^.!?]*?\b(?:lesen|vorlesen)",
          r"was steht (?:auf|in) (?:der|meiner|unserer) einkaufsliste"), "note_read"),
        ((r"was hast du dir(?: ueber [^.!?]+?)? gemerkt", "woran erinnerst du dich",
          "was weisst du noch ueber", r"erinnerst du dich an\s+\S+",
          r"(?:kannst|koenntest) du dich an .+? erinnern",
          r"was habe ich dir ueber .+? erzaehlt"), "memory_search"),
    )

    @classmethod
    def _is_capability_question(cls, lowered: str) -> bool:
        return bool(cls.CAPABILITY_QUESTION.search(intent_text(lowered)))

    def capability_only(self, lowered: str) -> bool:
        if not self._is_capability_question(lowered):
            return False
        lowered = intent_text(lowered)
        if self._tool_for_turn(lowered):
            return False
        prior = required_tier(lowered)
        return (prior.tier == "small" or
                (prior.features == ("analysis",) and
                 bool(self.WEB_SEARCH_VERB.search(lowered)) and
                 not self._is_web_request(lowered)))

    @classmethod
    def _is_web_request(cls, lowered: str) -> bool:
        """A polite question is an order once it names the work or topic.

        "Kannst du im Internet recherchieren?" asks about an ability and stays
        free. "Kannst du etwas im Internet?" and "Kannst du recherchieren,
        was es ... gibt?" are real searches: the second one never even needs
        the word "Internet" (field log 2026-12-02), and without this branch
        it fell through to the capability guard and was answered as talk.
        """
        # Evaluate only the clause containing the modal so a second sentence
        # ("Kannst du nicht im Internet recherchieren? Ich dachte, du hast
        # solche Tools.") does not masquerade as a search topic.
        lowered = intent_text(lowered)
        if prohibits_web(lowered):
            return False
        clause = lowered
        for segment in re.split(r"[.!?]+", lowered):
            if cls.WEB_REQUEST_MODAL.search(segment):
                clause = segment
                break
        modal = cls.WEB_REQUEST_MODAL.search(clause)
        if not modal or re.match(r"^\s*was\s+kannst\b", clause):
            return False
        if re.match(r"\s+(?:(?:mir|uns|mal|bitte)\s+)*(?:erklaeren|definieren|"
                    r"beschreiben|uebersetzen)\b", clause[modal.end():]):
            return False
        place = cls.WEB_PLACE.search(clause)
        obj = cls.WEB_REQUEST_OBJECT.search(clause)
        if place and obj:
            return True
        verb = cls.WEB_SEARCH_VERB.search(clause)
        if not verb:
            return False
        # A bare "kannst du suchen?" is still a capability question. Any
        # content word outside the modal, verb and grammatical filler is a
        # topic the user wants researched.
        outside = clause[modal.end():verb.start()] + " " + clause[verb.end():]
        words = re.findall(r"[a-zäöüß]+", outside)
        return any(len(word) >= 3 and word not in cls.WEB_REQUEST_FILLER
                   for word in words)

    def _tool_for_turn(self, lowered: str, *, has_context: bool = False) -> str:
        folded = intent_text(lowered)
        if workspace_requested(folded):
            ws_tool = workspace_tool_for_turn(lowered)
            if ws_tool:
                if (self._is_capability_question(folded)
                        and re.search(r"\b(?:zugreifen|arbeiten|kooperieren|verbinden|zusammenarbeiten)\b", folded)):
                    return ""
                return ws_tool
        forced = next((tool for verbs, tool in self._READ_INTENTS
                       if any(re.search(r"\b" + v + r"\b", folded) for v in verbs)), "")
        if forced:
            return forced
        scope = local_lookup_scope(folded)
        if scope:
            return "memory_search" if scope == "memory" else "note_list"
        if document_path(lowered):
            # A path the user typed is a handed-over document, not a search.
            return "document_read"
        if browser_target(lowered):
            return "browser_open"
        web_denied = "web_fetch" in tool_prohibitions(lowered)
        evidence_tool = (public_evidence_tool(lowered, has_context=has_context)
                         if not web_denied else "")
        if not web_denied and (explicit_fetch_requested(folded) or evidence_tool == "web_fetch"):
            return "web_fetch"
        writes = () if prohibits_writes(folded) else write_intents(folded)
        web_command = (
            _WEB_COMMAND.search(folded)
            or _RESEARCH_BASIS.search(folded)
            or _explicit_current_research(folded)
        )
        if not web_denied and (
                needs_artifact_research(folded)
                or (research_followup(lowered) and not writes)
                or (web_command and (not writes or web_command.start() <= writes[0][0]))):
            return "web_search"
        if writes and writes[0][0] == 0:
            return writes[0][1]
        if not web_denied and not _META_EXPLANATION.search(folded) and not re.search(r"\bwie funktioniert\b", folded) and (
                is_weather_query(lowered)
                or _PRECIPITATION_FORECAST.search(folded)
                or (_WEATHER.search(folded) and _WEATHER_STATUS.search(folded))):
            return WEATHER_TOOL
        if not web_denied and (
                self._is_web_request(folded)
                or evidence_tool == "web_search"
                or _OPENING_HOURS.search(folded)
                or dated_opening_request(lowered)):
            return "web_search"
        if writes:
            return writes[0][1]
        if system_status_requested(folded):
            return "system_status"
        if local_power_requested(folded):
            return "power_status"
        return ""

    def _forced_tool(self, lowered: str) -> str:
        return self._tool_for_turn(lowered)
