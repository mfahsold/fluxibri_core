"""Shared intent rules for the household tool catalog."""

import re

from .task_profile import needs_artifact_research, required_tier

WEATHER_RE = re.compile(r"\b(?:wetter\w*|vorhersage)\b", re.IGNORECASE)


class ToolIntent:
    """Identify unambiguous tool requests before starting a model."""

    # A 9b that "decides" to use memory often just claims it did (measured
    # 2026-12-01: "Ich habe mir gemerkt…" — nothing on disk). The chain does
    # the deciding: intent verbs name the exact tool, and llama.cpp honours
    # a named tool_choice as a hard demand. Models lie; routing does not.
    # (verb fragments, matched lowercased and umlaut-insensitive)
    # Compiled with word boundaries so English/German substrings (like "such a
    # good idea", "versuchen", or "im Netz suchen") never force the wrong tool.
    INTENT_TOOLS = (
        ((r"\bschreib\s+in\b", r"\bschreib\s+mir\b", r"\bnotier\w*\b"), "note_write"),
        ((r"\bmerk(?:e)?\s+dir\b", r"\bvergiss\s+nicht\b"), "memory_save"),
        ((r"\bwie\s*viel\s+uhr\b", r"\buhrzeit\b", r"\bwie\s+sp(?:ä|ae)t\b",
          r"\bwelche[rnsm]?\s+(?:datum|tag|wochentag)\b",
          r"\bheute\s+f(?:ü|ue)r\s+ein\s+tag\b"), "current_time"),
        # power before web: "wie viel Überschuss" is a meter question,
        # even though "wie viel" also occurs in web questions.
        ((r"\b(?:ü|u)berschuss\b", r"\bsonne(?:nstrom|nenergie)?\b", r"\bwatt\b",
          r"\bkwh\b", r"\bakku\b", r"\benergie\b", r"\bfreigabe\w*\b",
          r"\bwie\s+lange\b", r"\bpv\b", r"\bnetzstrom\b", r"\bstromnetz\b"), "power_status"),
        # Imperative and first person only. "Suchst du immer noch?" is a
        # status question; the 2026-12-09 log shows it spent a forced search
        # and 22.6 s instead of answering. The model may still call the tool
        # in auto mode when a second-person question really needs it.
        ((r"\bsuch(?:e|en)\b", r"\bsuch\s+(?:mal|bitte|nach|im)\b",
          r"\bsucht\s+(?:mal|bitte|nach|im)\b",
          r"\brecherchier(?:e|t|en)\b", r"\bgoogle(?:n|t)?\b",
          r"\bnachschau\w*\b"), "web_search"),
    )

    CAPABILITY_QUESTION = re.compile(
        r"\b(kannst du|koennen sie|können sie|was kannst|welche aufgaben|"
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
    STRONG_INTENTS = (
        (("welche notizen", "liste die notizen", "liste meine notizen"), "note_list"),
        (("lies die notiz", "lies mir die notiz", "lies meine notiz",
          "was steht in der notiz", "die notiz vorlesen"), "note_read"),
        (("was hast du dir gemerkt", "woran erinnerst du dich",
          "was weißt du noch über"), "memory_search"),
        (("merk dir", "dir merken", "merke dir", "vergiss nicht", "behalt",
          "ins gedächtnis", "ins gedaechtnis"), "memory_save"),
        (("notier", "schreib mir", "schreib in", "als notiz speichern",
          "erstelle eine notiz", "eine notiz machen"), "note_write"),
    )

    @classmethod
    def _is_capability_question(cls, lowered: str) -> bool:
        return bool(cls.CAPABILITY_QUESTION.search(lowered))

    def capability_only(self, lowered: str) -> bool:
        if not self._is_capability_question(lowered):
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
        clause = lowered
        for segment in re.split(r"[.!?]+", lowered):
            if cls.WEB_REQUEST_MODAL.search(segment):
                clause = segment
                break
        modal = cls.WEB_REQUEST_MODAL.search(clause)
        if not modal or re.match(r"^\s*was\s+kannst\b", clause):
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
        forced = next((tool for verbs, tool in self.STRONG_INTENTS
                       if any(v in lowered for v in verbs)), "")
        if forced:
            return forced
        if (self._is_web_request(lowered) or WEATHER_RE.search(lowered)
                or needs_artifact_research(lowered)):
            # A weather question is a live-data question even when it is
            # phrased without "suche": measured 2026-12-08, the model
            # promised a search and never called the tool.
            return "web_search"
        if self._is_capability_question(lowered):
            # "Kannst du im Internet recherchieren?" asks about abilities.
            # No forced search, and the answer must not claim one is running.
            return ""
        return self._forced_tool(lowered)

    def _forced_tool(self, lowered: str) -> str:
        for patterns, tool in self.INTENT_TOOLS:
            if any(re.search(pattern, lowered) for pattern in patterns):
                return tool
        return ""
