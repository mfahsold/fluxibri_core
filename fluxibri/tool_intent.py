"""Shared intent rules for the household tool catalog."""

import re

from .search_core import dated_opening_request
from .task_profile import (
    browser_target, explicit_fetch_requested, intent_text, is_unit_calculation, local_lookup_scope,
    needs_artifact_research, prohibits_web, prohibits_writes, required_tier,
    tool_prohibitions, write_intents,
)

_WEATHER = re.compile(r"\b(?:wetter|wettervorhersage)\b")
_WEATHER_STATUS = re.compile(
    r"\b(?:heute|morgen|uebermorgen|aktuell|gerade|wochenende)\b|"
    r"\bwie (?:ist|wird) (?:das )?wetter\b|^wetter(?:\s+[\w-]+){0,3}[?.!]*$")
_PRECIPITATION_FORECAST = re.compile(
    r"\b(?:regnet|schneit) es\b[^.!?]*\b(?:heute|morgen|uebermorgen|am wochenende)\b")
_OPENING_HOURS = re.compile(
    r"\b(?:hat|ist)\b[^.!?]*\b(?:heute|morgen|jetzt)\b[^.!?]*\b(?:offen|geoeffnet)\b|"
    r"^oeffnungszeiten\s+\w")
_CLOCK = re.compile(
    r"\b(?:wie\s*viel uhr ist es|wie spaet ist es|aktuelle uhrzeit|"
    r"welche[rsn]? (?:datum|tag|wochentag|uhrzeit) (?:ist (?:es )?|haben wir )(?:heute)?|"
    r"heute fuer ein tag)\b|"
    r"^(?:(?:nenn(?:e)?|sag(?:e)?) (?:mir )?(?:bitte )?)?"
    r"(?:uhrzeit|datum|wochentag)(?:(?:, ?| und )(?:uhrzeit|datum|wochentag)){1,2}"
    r"(?=[?.!]|$)")
_CLOCK_OTHER_CONTEXT = re.compile(r"\b(?:in|wenn|falls|um|morgen|gestern|wochen)\b")
_SOLAR_SUPPLY = r"(?:(?:solar)?ueberschuss|sonnenstrom|sonnenenergie|pv(?:-anlage)?|solarstrom|balkonkraftwerk)"
_POWER_WORD = re.compile(
    rf"\b(?:{_SOLAR_SUPPLY}|watt|kwh|akku|hausakku|akkustand|batterie|heimbatterie|"
    r"batteriestand|strom|netzstrom|energie|wechselrichter|freigabe\w*)\b")
_LOCAL_METER = re.compile(
    r"\b(?:bei uns|unser(?:e[mnrs]?)?|hier im haus|haben wir|ziehen wir|produzieren wir|"
    r"gerade|aktuell|jetzt|die pv|dem akku|der akku|freigabe)\b")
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

_WEB_COMMAND = re.compile(
    r"(?:^|[.!?;]\s*|\b(?:aber|und dann|und|danach|anschliessend)\s+)"
    r"(?:(?:also|okay|ok|bitte|hallo|hey|guenther|aeh|aehm)[, ]+)*"
    r"(?:suche\b|such (?:mal|bitte|nach|im)\b|recherchiere\b|"
    r"google\b|schau(?:e)? (?:bitte )?nach\b)")
_RESEARCH_BASIS = re.compile(
    r"\b(?:basierend auf|auf (?:der )?(?:grundlage|basis))\s+"
    r"(?:dein(?:er|en)|einer|neuer|eigener)\s+(?:eigenen?\s+)?recherch(?:e|en)\b")
_NOTE_LABEL = r"(?:[\w-]*notiz|einkaufsliste)"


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
        r"nachschau\w*|such\w*)\b", flags=re.IGNORECASE)
    WEB_REQUEST_FILLER = frozenset(
        "aber auch bitte das dem den denn der die doch eben eigentlich ein eine "
        "einen gar guenter guenther günter günther halt hier im in internet "
        "jetzt mal mir netz nicht noch oder schon selbst selber ueber über "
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

    def _tool_for_turn(self, lowered: str) -> str:
        folded = intent_text(lowered)
        forced = next((tool for verbs, tool in self._READ_INTENTS
                       if any(re.search(r"\b" + v + r"\b", folded) for v in verbs)), "")
        if forced:
            return forced
        scope = local_lookup_scope(folded)
        if scope:
            return "memory_search" if scope == "memory" else "note_list"
        if browser_target(lowered):
            return "browser_open"
        web_denied = "web_fetch" in tool_prohibitions(lowered)
        if not web_denied and explicit_fetch_requested(folded):
            return "web_fetch"
        writes = () if prohibits_writes(folded) else write_intents(folded)
        web_command = _WEB_COMMAND.search(folded) or _RESEARCH_BASIS.search(folded)
        if not web_denied and (
                needs_artifact_research(folded)
                or (web_command and (not writes or web_command.start() <= writes[0][0]))):
            return "web_search"
        if writes and writes[0][0] == 0:
            return writes[0][1]
        if not web_denied and (
                self._is_web_request(folded)
                or _PRECIPITATION_FORECAST.search(folded)
                or _OPENING_HOURS.search(folded)
                or dated_opening_request(lowered)
                or (_WEATHER.search(folded) and _WEATHER_STATUS.search(folded))):
            return "web_search"
        if writes:
            return writes[0][1]
        if ((folded in ("uhrzeit", "uhrzeit?") or _CLOCK.search(folded))
                and not _CLOCK_OTHER_CONTEXT.search(folded)):
            return "current_time"
        if (_BARE_METER.fullmatch(folded)
                or (_POWER_WORD.search(folded) and _LOCAL_METER.search(folded)
                    and (_METER_QUESTION.search(folded) or _SOLAR_DEVICE_QUESTION.search(folded))
                    and not is_unit_calculation(folded))):
            return "power_status"
        return ""

    def _forced_tool(self, lowered: str) -> str:
        return self._tool_for_turn(lowered)
