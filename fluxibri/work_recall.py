"""Conservative topic recall over the original requests for saved work."""

import re
from typing import Optional, Sequence

from .search_core import SEARCH_NOISE_WORDS, fold_text
from .work_checkpoint import ARTIFACT_TYPES


_WORDS = re.compile(r"[^\W_]{2,}")
CONTINUE_REQUEST = re.compile(
    r"(?:ja[,. ]+)?(?:mach(?:e)? das(?: gern(?:e)?)?|"
    r"fahr(?:e)? (?:(?:gern(?:e)?|bitte) )?fort|"
    r"(?:(?:mach(?:e)?|schreib(?:e)?) (?:(?:gern(?:e)?|bitte) )?)?weiter|"
    r"setz(?:e)? (?:bitte )?fort|"
    r"kannst du (?:(?:da|damit|bitte) )?(?:weitermachen|fortfahren))[.! ]*")
_WORK_TYPE = rf"(?:{ARTIFACT_TYPES}|recherche|aufgabe|auftrag)"
_WORK_REFERENCE = (
    r"(?:(?:dem|den|der|das|die|meinem|mein|unserem|unser) )?" + _WORK_TYPE
    + r" (?:(?:über|ueber|zu(?:m|r)?|für|fuer) )?(?P<topic>.{1,160}?)")
_POLITE = r"(?:(?:bitte|gern(?:e)?) )?"
_FINISH = r"(?:(?:noch|bitte) )*(?:zu ende|fertig)"
_WRITE = r"(?:schreib(?:e)?|verfass(?:e)?) "
_CONTINUATIONS = (
    re.compile(r"(?:mach(?:e)?|arbeit(?:e)?|fahr(?:e)?|setz(?:e)?) "
               + _POLITE + r"(?:(?:mit|bei|an) )?" + _WORK_REFERENCE + r" "
               + _POLITE + r"(?:weiter|fort)"),
    re.compile(r"(?:fahr(?:e)? " + _POLITE + r"fort|mach(?:e)? " + _POLITE + r"weiter) "
               r"(?:mit|bei) " + _WORK_REFERENCE),
    re.compile(r"nimm " + _POLITE + _WORK_REFERENCE + r" wieder auf"),
    re.compile(r"(?:mach(?:e)?|arbeit(?:e)?|fahr(?:e)?|setz(?:e)?) " + _POLITE
               + r"(?:mit )?(?:(?:dem|den|der|das|die|meinem|mein|unserem|unser) )?"
               r"(?P<topic>.{1,160}?)[ -]" + _WORK_TYPE + r" " + _POLITE + r"(?:weiter|fort)"),
    re.compile(_WORK_REFERENCE + r" fortsetzen"),
    re.compile(_WRITE + _POLITE + _WORK_REFERENCE + " " + _FINISH),
)
_CONTINUE_FOCUSED_WORK = re.compile(
    rf"(?:(?:mach(?:e)?|fahr(?:e)?|setz(?:e)?) {_POLITE}(?:mit )?"
    rf"(?:(?:dem|den|der|das|die) )?{_WORK_TYPE} {_POLITE}(?:weiter|fort)|"
    rf"{_WRITE}{_POLITE}(?:den|das|die) {_WORK_TYPE} {_FINISH})")
# A short vocative ending in a comma may vary with transcription.
_PROGRESS_QUESTION = re.compile(
    r"(?:(?:aehm?|also|hey|fluxibri)[, ]+)*(?:[^\W\d_]+,\s*)?"
    r"(?:wie weit bist du(?: (?:denn|schon|jetzt|damit))*|"
    r"bist du(?: (?:denn|schon|jetzt|damit))* fertig|"
    r"(?:recherchierst|suchst|schreibst) du(?: (?:denn|das|noch|schon|immer|daran|gerade))+)")
_RESEARCH_FOLLOWUP = re.compile(
    r"(?=.*\b(?:such(?:e|en)?|recherchier(?:e|en)?|schau(?:e|en)?)\b)"
    r"(?=.*\b(?:allgemeiner|breiter|genauer|konkreter|tiefer|mehr|dazu|darueber|"
    r"zu (?:dem|diesem) thema|zum thema)\b)")

_FILLER = SEARCH_NOISE_WORDS | frozenset(
    "ab aber als am an auf aus bei bis das dein dem den denn der des die dir doch "
    "dort du durch ein eine einem einen einer eines es fuer gern gerne ich ihr im "
    "in ist ja kann man mein mich mit mir nach ob oder ohne sie sich so ueber um "
    "und uns unter vom von vor war was welche wenn wer wie wir wo zu zum zur "
    "anfang anfangen analyse arbeit aufgabe auftrag ausarbeitung bericht dossier erstell erstelle erstellen "
    "fahre fahr fort fortfahren fortsetzen fertig mach mache machen notiz recherche "
    "recherchier recherchiere recherchieren schreib schreibe schreiben stand "
    "thema vergleich leitfaden weitermachen weiter weitergehen zusammenfassung".split())
_SUFFIXES = ("innen", "ern", "en", "er", "es", "e", "n", "s")
_MAX_CHOICES = 3


def _spoken_request(text: str) -> str:
    phrase = " ".join(text.lower().split()).rstrip(".!? ")
    phrase = phrase.removeprefix("und ").removeprefix("bitte ")
    return phrase.removesuffix(" bitte").rstrip(", ")


def generic_continuation(text: str) -> bool:
    return bool(CONTINUE_REQUEST.fullmatch(_spoken_request(text)))


def research_followup(text: str) -> bool:
    """A search follow-up that points back to the previous topic."""
    return bool(_RESEARCH_FOLLOWUP.search(fold_text(_spoken_request(text))))


def work_progress_requested(text: str) -> bool:
    return bool(_PROGRESS_QUESTION.fullmatch(fold_text(_spoken_request(text))))


def continuation_topic(text: str) -> Optional[str]:
    """Distinguish a bare continuation, a named one and ordinary dialogue."""
    phrase = _spoken_request(text)
    if CONTINUE_REQUEST.fullmatch(phrase) or _CONTINUE_FOCUSED_WORK.fullmatch(phrase):
        return ""
    for pattern in _CONTINUATIONS:
        match = pattern.fullmatch(phrase)
        if match:
            return match["topic"]
    return None


def _terms(text: str) -> set[str]:
    return set(_WORDS.findall(fold_text(text))) - _FILLER


def _stem(word: str) -> str:
    return next((word[:-len(end)] for end in _SUFFIXES
                 if word.endswith(end) and len(word) >= len(end) + 4), word)


def _score(query: set[str], request: str) -> int:
    words = _terms(request)
    stems = {_stem(word) for word in words}
    score = 0
    for term in query:
        if term in words:
            score += 3
            continue
        stem = _stem(term)
        if stem in stems:
            score += 2
        elif any(min(len(stem), len(other)) >= 5 and (stem in other or other in stem)
                 for other in stems if other.isalpha() and term.isalpha()):
            score += 1
        else:
            # Every topic anchor matters: "Windkraft in Frankreich" must
            # not pick a German wind dossier merely because wind overlaps.
            return 0
    return score


def recall_work(candidates: Sequence[dict], topic: str,
                current: Optional[dict] = None) -> dict:
    """Resolve an explicit topic or a bare continuation without guessing.

    Candidates are already eligible to resume, in display order. Ranking
    orders clarification choices. It never breaks a tie between tasks
    that all match the topic. Evidence text does not enter the lookup.
    """
    if not topic.strip():
        if current is not None:
            return {"status": "match", "work": current}
        matches = [work for work in candidates if work["stage"] != "saved"]
        if not matches:
            matches = list(candidates)
    else:
        query = _terms(topic)
        ranked = [(_score(query, work["request"]), work) for work in candidates] if query else []
        ranked.sort(key=lambda pair: pair[0], reverse=True)
        matches = [work for score, work in ranked if score]
    if len(matches) == 1:
        return {"status": "match", "work": matches[0]}
    if matches:
        return {"status": "ambiguous", "choices": matches[:_MAX_CHOICES]}
    return {"status": "missing"}
