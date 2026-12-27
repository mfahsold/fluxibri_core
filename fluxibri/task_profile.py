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
import math
import re
from typing import Any, Mapping, Optional, Sequence, Tuple

from .documents import document_path
from .search_core import PAGE_URL, dated_opening_request, fold_text, single_page_url
from .calibration import choose_tier
from .tool_access import ToolAccess
from .tool_catalog import (FLUXIBRI_TOOL_NAMES, PREPARATION_TOOLS, PUBLIC_TOOLS,
                            REPEAT_SAFE_TOOLS as MUTATING_TOOLS, WEATHER_TOOL, WEB_READ_TOOLS)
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
    r"(?:^|[.!?;]\s*)(?=[^.!?;]*\b(?:such\w*|find\w*|schau\w*|lies|nachschlag\w*)\b)[^.!?;]*?"
    r"\bin\s+(?:(?:mein\w*|unser\w*|dein\w*|den|dem|der)\s+)?"
    r"(?P<scope>notizen|gedaechtnis|erinnerungen)\b")
_PRIVATE_EVIDENCE = re.compile(
    r"\b(?:mein\w*|unser\w*|dein\w*|my|our)\s+(?:privat\w*\s+)?"
    r"(?:notiz\w*|erinnerung\w*|gedaechtnis|unterlagen|datei\w*|kalender\w*|"
    r"buchung\w*|reservierung\w*|einladung\w*|reiseplan\w*|adresse\w*|wohnung\w*|"
    r"hotel\w*|unterkunft\w*|"
    r"(?:chat)?verlauf|foto\w*|bilder\w*|video\w*|notes|memories|files|photos|booking\w*)\b")
_VENUE = (r"(?:(?:weihnachts|floh|wochen)ma(?:rkt|erkt)\w*|muse(?:um|en)|"
          r"sehenswuerdig\w*|restaurants?|caf[eé]s?|konzert\w*|festivals?|"
          r"veranstaltung\w*|ausflugsziel\w*|christmas markets?|museums?|attractions?|events?)")
_PUBLIC_VENUE = re.compile(rf"\b{_VENUE}\b")
_VISIT_CHOICE = re.compile(
    _ACTION_PREFIX + rf"(?:(?:welche[rsn]?|was fuer|which)\s+"
    rf"(?:(?:besonders|schoen\w*|best\w*|beliebt\w*|traditionell\w*)\s+){{0,3}}{_VENUE}|"
    r"(?:wo (?:gibt es|finde ich)|where are)|"
    r"(?:empfiehl|empfehl(?:e)?|zeig(?:e)?|nenn(?:e)?|gib|recommend|show|give|"
    r"tipps?|ich suche)|"
    rf"(?:{_MODAL}|(?:can|could) you|wohin|was|what|where|hast du)"
    r"(?=[^.!?;]*\b(?:empf(?:iehl|ehl)\w*|besuch\w*|tipps?|schoenst\w*|"
    r"best(?:e[nrms]?)?|recommend\w*|visit|things to do)\b))\b")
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
    + r"(?:(?:was (?:kann|koennte|soll) (?:ich|man|wir))"
      r"\b[^.!?;]{0,80}\b(?:machen|unternehmen|besichtigen|ansehen|do|visit)\s*(?=[.!?;]|$)|"
      r"what (?:can|should) (?:i|we) (?:do|visit)\b[^.!?;]{0,80}|"
      r"(?:wo (?:kann|koennte|soll) (?:ich|man|wir)|where (?:can|should) (?:i|we))"
      r"\b[^.!?;]{0,80}\b(?:fruehstuecken|essen gehen|kaffee trinken|eat|have breakfast)\b[^.!?;]{0,50}|"
      r"(?:hast du|gibt es)\s+(?:tipps?|ideen?)\s+fuer\s+(?:ein\w*\s+)?"
      r"(?:ausflug|besuch|tagesausflug|wochenende)\b[^.!?;]{0,80})")
_VISIT_CONTEXT = re.compile(
    r"\b(?:ich bin|wir sind|i am|we are)\s+(?:\w+\s+){0,4}(?:in|near)\s+")
_NAMED_SITE = (r"(?:[\w-]{3,}(?:markt|platz|stieg|ufer|bahnhof|park|kai|museum)|"
               r"[\w-]{3,}\s+(?:wunderland|museum|bahnhof|aussichtsturm|stadttheater))")
_LOCATION_QUESTION = (r"(?:wo (?:ist|liegt|befindet sich)|wann (?:oeffnet|schliesst)|"
                      r"wie (?:komme ich|kommen wir)|where (?:is|are)|how (?:can i|do i) get to)")
_POSSESSIVE_TARGET = r"(?:mein\w*|unser\w*|dein\w*|my|our)\b"
_LOCATION_REQUEST = re.compile(
    _ACTION_PREFIX + rf"{_LOCATION_QUESTION}\s+(?!{_POSSESSIVE_TARGET})[^.!?;]{{0,80}}\b{_NAMED_SITE}\b")
_PRIVATE_LOCATION = re.compile(_ACTION_PREFIX + rf"{_LOCATION_QUESTION}\s+{_POSSESSIVE_TARGET}")
_WORDING_REQUEST = re.compile(
    _REQUEST_PREFIX + r"(?:uebersetz\w*|formulier\w*|paraphrasier\w*|translate|rephrase)\b")
_EVIDENCE_ACTION = r"(?:zeig\w*|nenn\w*|verlink\w*|find\w*|such\w*|show|find|give|link)"
_EVIDENCE_MEDIA = r"(?:foto\w*|webseitenbild\w*|bilder?|bildenr|biler|video\w*|links?|quellen?|quellne|quelen|photos?|images?|sources?)"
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
_MAP_MEDIA = r"(?:(?:3d[- ]?)?karten?|kart(?:en|ne)ausschnit\w*|katenauschnitt\w*|maps?)"
# Context follow-ups like "jetzt einmal zusammengefasst mit quellen und bildern
# und kartenausschnitten anreichern" omit the subject because it is already in
# the conversation history.
_RICH_ENRICH_VERBS = r"(?:anreichern|bereichern|ergaenz\w*|zusammenfass\w*|aufbereit\w*|beleg\w*|zeigen|zeig\w*|verlink\w*|nachweis\w*)"
_RICH_FOLLOWUP = re.compile(
    rf"(?=[^.!?]*\b(?:mit|inkl\.?|inklusive|samt|plus|und|sowie|with|including)\b[^.!?]*\b(?:{_EVIDENCE_MEDIA}|{_MAP_MEDIA})\b)"
    rf"(?=[^.!?]*\b(?:{_RICH_ENRICH_VERBS}|quellen?|quellne|quelen|webseitenbild\w*|{_MAP_MEDIA})\b)"
    rf"[^.!?]*\b(?:{_EVIDENCE_MEDIA}|{_MAP_MEDIA})\b"
)
_OTHER_MEDIA = r"(?:medien|webseitenbild\w*|bilder?|bildenr|biler|foto\w*|video\w*|media|images?|photos?)"
_NO_ANSWER_MEDIA = re.compile(
    r"\b(?:ohne|kein\w*|without|no)\s+(?:(?:zusaetzlich\w*|extern\w*|eingebettet\w*|embedded)\s+)?"
    rf"(?:{_MAP_MEDIA}\s+(?:und|oder|and|or)\s+)?{_OTHER_MEDIA}\b")
_NO_ANSWER_MAP = re.compile(
    r"\b(?:ohne|kein\w*|without|no)\s+"
    r"(?:(?:ein\w*|a|eingebettet\w*|zusaetzlich\w*|embedded)\s+)?"
    rf"(?:{_OTHER_MEDIA}\s+(?:und|oder|and|or)\s+)?{_MAP_MEDIA}\b")
_FORECAST_TIME = (
    r"(?:heute|morgen|uebermorgen|aktuell|gerade|jetzt|am wochenende|wochenende|"
    r"diese woche|naechste woche|today|tomorrow|tonight|this weekend|weekend|"
    r"(?:am\s+)?(?:montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonntag|"
    r"monday|tuesday|wednesday|thursday|friday|saturday|sunday))"
    r"(?:\s+(?:frueh|morgens|vormittags|mittags|nachmittags|abends|abend|nachts|"
    r"morning|afternoon|evening|night))?"
)
_WEATHER_META = re.compile(
    r"\b(?:wie funktioniert|erklaer\w*|beschreib\w*|was ist ein(?:e|en|em|er)?|"
    r"was sind|geschichte|bedeutung|definition|buch|roman|gedicht|lied|film)\b"
)
_WEATHER_NOUN = re.compile(
    r"\b(?:wetter|wettervorhersage|wetterbericht|wetterlage|weather(?:\s+(?:forecast|report))?)\b"
)
_WEATHER_QUERY_CUE = re.compile(
    rf"\b(?:{_FORECAST_TIME}|wettervorhersage|wetterbericht|weather\s+(?:forecast|report)|"
    r"draussen|vor ort|bei uns|hier|temperatur\w*|regen|schnee|sonne|wind|"
    r"forecast|outside|rain|snow)\b|"
    r"\bwie (?:ist|wird|sieht) (?:denn )?(?:(?:gerade|aktuell|jetzt|eigentlich|mal|wohl|denn)\s+)*"
    r"(?:das )?(?:wetter|wetterbericht)|"
    r"\b(?:what(?:'s| is)|how(?:'s| is)) the weather\b|"
    r"^(?:(?:also|okay|ok|bitte|hallo|hey|hi|moin|fluxibri|sag mal|hoer mal)[, ]+)*"
    r"(?:wetter(?:vorhersage|bericht)?|weather(?:\s+(?:forecast|report))?)\b"
)
_WEATHER_PRECIP_OR_TEMP = re.compile(
    r"\b(?:(?:regnet|schneit|stuermt|gewittert|friert) es\b|"
    r"(?:wird|soll) es\b[^.!?]{0,40}\b(?:regnen|schneien|stuermen|gewittern|frieren|"
    r"sonnig|windig|kalt|warm|heiss|kuehl|nass|trocken)\b|"
    r"wie (?:warm|kalt|heiss|kuehl|windig|nass|sonnig) (?:ist|wird) es\b|"
    r"(?:will it|is it going to) (?:rain|snow)\b|"
    r"how (?:warm|cold|hot|windy) (?:is|will) it\b)"
)
_WEATHER_INDOOR_OBJECT = re.compile(
    r"\b(?:backofen|ofen|herd|wasser|boiler|heizung|raum|zimmer|wohnzimmer|kueche|"
    r"kuehlschrank|akku|batterie|cpu|gpu|motor|kaffee|tee|suppe|dusche)\b"
)
_WEATHER_WITHOUT_LOCATION = re.compile(
    _REQUEST_PREFIX + r"(?:(?:sag mal|hoer mal)[, ]+)?(?:"
    rf"wie (?:ist|wird) (?:denn )?(?:(?:{_FORECAST_TIME}\s+)?(?:das )?wetter"
    rf"|(?:das )?wetter(?: denn)?\s+{_FORECAST_TIME})"
    rf"|wetter(?:vorhersage|bericht)?(?:\s+(?:fuer\s+)?{_FORECAST_TIME})?"
    r"|(?:regnet|schneit) es (?:heute|morgen|uebermorgen)"
    r"|gibt es (?:eine[n]? )?wetter(?:vorhersage|bericht) fuer (?:heute|morgen|uebermorgen))"
    r"[?.!]*$"
)
_EXPLICIT_ORT_LINE = re.compile(r"(?:^|\n)\s*Ort:\s*([^\n]+)", re.IGNORECASE)
_WEATHER_PREP_PREFIX = re.compile(
    r"\b(?:in|bei|für|fuer|auf|am|rund\s+um|nahe|for|at)\s+",
    re.IGNORECASE,
)
_WEATHER_CLAUSE_END = re.compile(r"[\n.!?;,]")
_ST_ABBREV_RE = re.compile(r"\bSt\.\s+")
_POSTCODE_RE = re.compile(r"\b(\d{5})\b")
_DATE_TOKEN_RE = re.compile(r"^(?:\d{1,2}\.\d{1,2}\.(?:\d{2,4})?|\d{4}-\d{2}-\d{2}|\d{1,2}\.?|\d{4})$")
_PLACE_CONNECTORS = frozenset({"am", "an", "der", "den", "des", "im", "ob", "unter", "vor", "auf"})
_WEATHER_NON_PLACE_WORDS = frozenset({
    "also", "aber", "abend", "abends", "aeh", "aehm", "aktuell", "aktuelle", "aktuellen",
    "allen", "alles", "als", "am", "an", "assistent", "auch", "auf", "aus", "ausflug",
    "balkon", "bei", "beim", "bitte", "braucht", "brauche", "brauchst", "brauchen", "check",
    "da", "dabei", "danke", "denn", "der", "die", "das", "dem", "den", "des", "dieser",
    "diesem", "diesen", "dieses", "dir", "doch", "dort", "draussen", "du", "eigentlich",
    "ein", "eine", "einem", "einen", "einer", "eines", "es", "etwa", "euch", "fahrrad",
    "fluxibri", "friert", "fuer", "frueh", "garten", "genau", "gerade", "gern", "gerne",
    "gewitter", "gewittert", "gibt", "grad", "habe", "haben", "hallo", "hat", "haus",
    "heiss", "heute", "hey", "hi", "hier", "hoer", "ich", "im", "in", "internet", "ist",
    "ja", "jacke", "januar", "februar", "maerz", "april", "mai", "juni", "juli", "august",
    "september", "oktober", "november", "dezember", "jetzt", "kalt", "kann", "kannst",
    "koennen", "koenntest", "kommende", "kommenden", "kommender", "komme", "kommen", "kuehl",
    "kurz", "lage", "mal", "mein", "meine", "meinem", "meinen", "meiner", "meines", "mich",
    "mir", "mit", "mittag", "mittags", "moin", "montag", "dienstag", "mittwoch", "donnerstag",
    "freitag", "samstag", "sonntag", "morgen", "morgens", "morgige", "morgigen", "nach",
    "nachmittag", "nachmittags", "nacht", "nachts", "naehe", "naechste", "naechsten", "nass",
    "nein", "netz", "noch", "nun", "oder", "okay", "ok", "ort", "position", "prognose",
    "regen", "regenschirm", "regnen", "regnet", "region", "reise", "sag", "sage", "sagen",
    "schau", "schaue", "schauen", "schnee", "schneien", "schneit", "schnell", "schon",
    "sehen", "servus", "sieht", "sich", "sie", "sind", "so", "soll", "sonne", "sonnig",
    "spaziergang", "standort", "stadt", "stunde", "stunden", "stuermt", "such", "suche",
    "suchen", "tag", "tage", "tagen", "temperatur", "temperaturen", "trocken", "ueber",
    "ueberhaupt", "uebermorgen", "um", "umgebung", "und", "ungefaehr", "uns", "unser",
    "unsere", "unserem", "unseren", "unserer", "unseres", "urlaub", "vielleicht", "voice",
    "von", "vor", "vormittag", "vormittags", "warm", "was", "web", "werden", "wetter",
    "wetterbericht", "wetterlage", "wettervorhersage", "wie", "wind", "windig", "wir",
    "wird", "wirklich", "woche", "wochen", "wochenende", "wohl", "wohnung", "zu", "zum",
    "zur", "zuhause",
    "what", "whats", "what's", "how", "hows", "how's", "it", "its", "it's", "is", "are",
    "will", "be", "the", "weather", "forecast", "report", "like", "today", "tomorrow",
    "tonight", "this", "next", "week", "weekend", "morning", "afternoon", "evening", "night",
    "rain", "snow", "raining", "snowing", "going", "to", "warm", "cold", "hot", "windy",
    "outside", "here", "my", "our", "current", "location", "area", "position", "please",
    "actually", "really", "just", "tell", "me", "can", "could", "would", "should", "you",
    "check", "for", "at", "on", "of", "about", "do", "does", "we", "need", "an", "a",
    "umbrella", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday",
})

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


def _has_configured_location(location: Optional[Mapping[str, Any]]) -> bool:
    if not isinstance(location, Mapping):
        return False
    city = " ".join(str(location.get("city") or "").split()).strip()
    if city:
        return True
    lat, lon = location.get("lat"), location.get("lon")
    return (
        not isinstance(lat, bool) and isinstance(lat, (int, float)) and math.isfinite(lat)
        and not isinstance(lon, bool) and isinstance(lon, (int, float)) and math.isfinite(lon)
    )


def is_weather_query(text: str) -> bool:
    """True when ``text`` asks for a live weather, precipitation, or outdoor temperature forecast."""
    raw = str(text or "")
    if not raw.strip() or PAGE_URL.search(raw) or document_path(raw):
        return False
    folded = intent_text(raw)
    if not folded or prohibits_web(folded) or _WEATHER_META.search(folded):
        return False
    if write_intents(folded) and not _EXPLICIT_ORT_LINE.search(raw):
        return False
    if _WEATHER_NOUN.search(folded) and _WEATHER_QUERY_CUE.search(folded):
        return True
    if _WEATHER_PRECIP_OR_TEMP.search(folded) and not _WEATHER_INDOOR_OBJECT.search(folded):
        # Require a forecast-time, outdoor, or explicit-place cue for bare temperature questions.
        if re.search(r"\b(?:regnet|schneit|stuermt|gewittert|friert|regnen|schneien|rain|snow)\b", folded):
            return True
        if re.search(rf"\b(?:{_FORECAST_TIME}|draussen|outside|hier|bei uns|vor ort|in\s+[a-z])", folded):
            return True
    return False


def extract_weather_location(text: str) -> str:
    """Extract an explicitly named city or postcode from a weather or location message."""
    raw = str(text or "").strip()
    if not raw:
        return ""
    ort = _EXPLICIT_ORT_LINE.search(raw)
    if ort:
        place = " ".join(ort.group(1).split()).strip(" ,.;:!?")
        if place and fold_text(place) not in _WEATHER_NON_PLACE_WORDS:
            return place
    for match in _WEATHER_PREP_PREFIX.finditer(raw):
        tail = raw[match.end():]
        # Keep "St. " intact when scanning to the end of the clause.
        protected = _ST_ABBREV_RE.sub("St_ ", tail)
        end_match = _WEATHER_CLAUSE_END.search(protected)
        segment = (protected[:end_match.start()] if end_match else protected).replace("St_ ", "St. ").strip()
        words = re.findall(r"St\.|[A-Za-zÄÖÜäöüß0-9][A-Za-zÄÖÜäöüß0-9.\-']*", segment)
        picked: list[str] = []
        idx = 0
        while idx < len(words):
            word = words[idx] if words[idx] == "St." else words[idx].rstrip(".,;:!?")
            folded = fold_text(word)
            if not word or _DATE_TOKEN_RE.fullmatch(word):
                break
            if folded in _WEATHER_NON_PLACE_WORDS:
                # Preserve German compound place connectors like "Frankfurt am Main"
                # or "Rothenburg ob der Tauber" only when followed by another place word.
                if (picked and folded in _PLACE_CONNECTORS and idx + 1 < len(words)):
                    nxt = words[idx + 1] if words[idx + 1] == "St." else words[idx + 1].rstrip(".,;:!?")
                    nxt_folded = fold_text(nxt)
                    if nxt_folded in _PLACE_CONNECTORS and idx + 2 < len(words):
                        nxt2 = words[idx + 2] if words[idx + 2] == "St." else words[idx + 2].rstrip(".,;:!?")
                        if nxt2 and not _DATE_TOKEN_RE.fullmatch(nxt2) and fold_text(nxt2) not in _WEATHER_NON_PLACE_WORDS:
                            picked.extend((word, nxt, nxt2))
                            idx += 3
                            continue
                    elif nxt and not _DATE_TOKEN_RE.fullmatch(nxt) and nxt_folded not in _WEATHER_NON_PLACE_WORDS:
                        picked.extend((word, nxt))
                        idx += 2
                        continue
                break
            picked.append(word)
            if len(picked) >= 4:
                break
            idx += 1
        if picked:
            candidate = " ".join(picked).strip(" -")
            if len(candidate) >= 2 and any(ch.isalpha() for ch in candidate):
                return candidate
    postcode = _POSTCODE_RE.search(raw)
    if postcode:
        return postcode.group(1)
    # Fallback for bare forms like "Wetter Hamburg", "Wetterbericht München morgen".
    tokens = re.findall(r"[A-Za-zÄÖÜäöüß0-9][A-Za-zÄÖÜäöüß0-9.\-']*", raw)
    residue = []
    for token in tokens:
        clean = token.rstrip(".,;:!?")
        folded = fold_text(clean)
        if not clean or _DATE_TOKEN_RE.fullmatch(clean):
            continue
        if folded in _WEATHER_NON_PLACE_WORDS:
            continue
        if len(folded) < 3 and not clean.isupper():
            continue
        residue.append(clean)
    if residue and any(any(ch.isalpha() for ch in item) for item in residue):
        return " ".join(residue[:4])
    return ""


def weather_location_from_context(
    context_turns: Optional[Sequence[Mapping[str, Any]]],
) -> str:
    """Recover a user-stated place from recent conversation turns (never from unverified hits)."""
    if not context_turns:
        return ""
    for turn in reversed(tuple(context_turns)[-6:]):
        if not isinstance(turn, Mapping):
            continue
        user_text = str(turn.get("user") or "").strip()
        if not user_text:
            continue
        if _EXPLICIT_ORT_LINE.search(user_text):
            place = extract_weather_location(user_text)
            if place:
                return place
        if is_weather_query(user_text) or _VISIT_CONTEXT.search(intent_text(user_text)):
            place = extract_weather_location(user_text)
            if place:
                return place
    return ""


def weather_needs_location(
    text: str,
    *,
    configured_location: Optional[Mapping[str, Any]] = None,
    context_turns: Optional[Sequence[Mapping[str, Any]]] = None,
) -> bool:
    """True when a weather forecast query has no city, no configured location, and no context place."""
    if _has_configured_location(configured_location):
        return False
    if not is_weather_query(text):
        return False
    if extract_weather_location(text):
        return False
    if weather_location_from_context(context_turns):
        return False
    return True


def with_weather_location(question: str, location: str) -> str:
    """Resolve the location clarification using the existing weather intent."""
    location = location.strip()
    if not weather_needs_location(question) or not location:
        raise ValueError("the question does not have a pending location clarification")
    return f"{question.strip()}\nOrt: {location}"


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
            r"\b(?:recherche\w*|web[- ]?suche\w*|quellen?\b|quellne\b|quelen\b|"
            r"kart(?:en|ne)ausschnit\w*|katenauschnitt\w*)", folded)):
        return True
    if _VISIT_CHOICE.search(folded) and _PUBLIC_VENUE.search(folded) and _PLACE_DETAIL.search(folded):
        return True
    outing = _OUTING_REQUEST.search(folded)
    if not outing:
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
_TRAVEL_PLANNING = re.compile(
    r"\b(?:rundroute\w*|reiseroute\w*|urlaubsroute\w*|roadtrip\w*|geheimtipps?|"
    r"c(?:am|ma)pingpl(?:ae|a)tz\w*|stellpl(?:ae|a)tz\w*|itinerary)\b"
)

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
    r"(?:(?:als|in|mit|valid\w*|gueltig\w*)\s+){0,2}(?:json|yaml|toml|xml))\b"
)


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
    if _TRAVEL_PLANNING.search(folded):
        features.append("travel_planning")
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
_GATE_STATUS = (
    r"(?:powergate(?:[- ]?(?:status|modus|mode|freigabe\w*|budget|tier))?|"
    r"(?:power|solar|energie|strom)[- ]?(?:status|budget))")
_METER_TOPIC = (
    rf"(?:{_SOLAR_SUPPLY}|{_GATE_STATUS}|watt|kwh|akku|hausakku|akkustand|batterie|heimbatterie|"
    r"batteriestand|energiestatus|stromstatus|strom|netzstrom|energie|wechselrichter|freigabe\w*)")
_POWER_WORD = re.compile(rf"\b{_METER_TOPIC}\b")
_LOCAL_METER = re.compile(
    r"\b(?:bei uns|hier im haus|hier vor ort|haben wir|ziehen wir|produzieren wir)\b|"
    rf"\b(?:unser|mein)(?:e[mnrs]?)?\s+{_METER_TOPIC}\b")
_METER_STATE = (
    rf"(?:akku(?:stand)?|batteriestand|hausakku|heimbatterie|(?:solar)?ueberschuss|"
    rf"{_GATE_STATUS}|energiestatus|stromstatus|pv-leistung|freigabe\w*)")
_NAMED_METER_STATE = re.compile(
    rf"\b(?:der|die|das|den|dem) {_METER_STATE}"
    r"(?:\s+(?:gerade|aktuell|jetzt|momentan|denn|bitte))*\s*$")
_LIVE_NOW = re.compile(r"\b(?:gerade|aktuell|jetzt|momentan)\b")
_METER_QUESTION = re.compile(
    r"\b(?:wie\s*viel|wie voll|wie hoch|wie steht|wie ist|status|zeig(?:e)?|"
    r"was zeigt|was liefert|was sagt|welches tier|wie lange)\b")
_POWERGATE_META = re.compile(
    r"\b(?:wie funktioniert|erklaer\w*|beschreib\w*|was ist (?:ein |das )?powergate)\b")
_POWERGATE_LIVE = re.compile(
    r"\b(?:powergate\b[^.!?]*\b(?:gerade|aktuell|jetzt|momentan|status|freigabe\w*|frei|tier|budget|modus|mode)|"
    r"(?:status|freigabe\w*|tier|budget)\b[^.!?]*\bpowergate)\b")
_SOLAR_DEVICE_QUESTION = re.compile(
    rf"\b(?:(?:reicht|ist genug|haben wir(?: gerade| jetzt| aktuell)? genug)\b"
    rf"[^.!?]*\b{_SOLAR_SUPPLY}\b|"
    rf"(?:kann ich|koennen wir)\b(?=[^.!?]*\b{_SOLAR_SUPPLY}\b)"
    r"[^.!?]*\b(?:betreiben|anschalten|einschalten|starten|laufen lassen|nutzen|waschen)\b)")
_BARE_METER = re.compile(
    rf"^(?:energiestatus|stromstatus|akkustand|batteriestand|ueberschuss|"
    rf"{_GATE_STATUS}|solar(?:ueberschuss|leistung)|sonne|pv(?:-leistung)?|akku)[?.! ]*$")


def local_power_requested(folded: str) -> bool:
    """Recognize a request for this installation's live readings."""
    for clause in re.split(r"[?!;]|\.(?:\s|$)|\bund (?:dann |danach )?", folded):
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
    r"\b(?:system|cluster|flotte|fleet|hardware|geraet\w*|rechner\w*|"
    r"maschine\w*|knoten|node\w*|worker\w*|gpu\w*|npu\w*|auslastung|kapazitaet\w*)\b")
_SYSTEM_MODELS = re.compile(r"\bmodell\w*\b")
_SYSTEM_STATUS_WORD = re.compile(
    r"\b(?:status|uebersicht|zustand|zeig\w*|liste|nenne|welche\w*|wer|was|"
    r"wie viele|wie geht|wie ist|wie steht|wie hoch|wie voll|gibt es|laeuft|laufen|"
    r"erreichbar|online|offline|verfuegbar|belegt|ausgelastet|frei|bereit|aktiv|da)\b")
_SYSTEM_MODEL_WORD = re.compile(
    r"\b(?:welche\w*|laufen|laeuft|geladen|verfuegbar|bereit|aktiv|im haus|"
    r"bei uns|gerade|aktuell|jetzt|status|uebersicht|zeig\w*)\b")
_SYSTEM_META = re.compile(
    r"\b(?:was ist (?:ein|eine|einer|einen|einem)|was sind|wie funktioniert|"
    r"erklaer\w*|beschreib\w*)\b")
_SYSTEM_BARE = re.compile(
    r"^(?:(?:der|die|das) )?(?:system(?:status|uebersicht|zustand)?|"
    r"cluster(?:status)?|geraete(?:status|uebersicht)?|flotte|fleet|hardware|"
    r"auslastung|modelle?|was laeuft(?: gerade)?|wer ist (?:da|online)|"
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
    for clause in re.split(r"[?!;]|\.(?:\s|$)|\bund\b", folded):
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
    if required_tool == WEATHER_TOOL and WEATHER_TOOL not in available and "web_search" in available - denied:
        required_tool = "web_search"
    if required_tool in denied:
        required_tool = ""
    if "memory_search" in available:
        if required_tool == "memory_search":
            denied.update(PUBLIC_TOOLS)
        else:
            denied.add("memory_search")
    inferred = ()
    if work_steps is None and infer_work and required_tool in (
            "", "web_search", "web_fetch", WEATHER_TOOL, "note_write", "power_status",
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
    # hallucinate weather/current facts instead.
    if (not explicit_tier and not operator_model and not planned_work and not completed_work
            and job_class == "interactive" and requirement.tier == "small"
            and sequence in (("web_search",), ("web_fetch",), (WEATHER_TOOL,))
            and not dated_opening_request(text)):
        requirement = Requirement("large", "web_lookup", requirement.features + ("web_lookup",))
    if (not explicit_tier and not operator_model and not planned_work and not completed_work
            and job_class == "interactive" and requirement.tier == "small"
            and sequence in (("workspace_list",), ("workspace_read",), ("workspace_write",))):
        requirement = Requirement("large", "workspace", requirement.features + ("workspace",))
    floor = "" if operator_model and not (planned_work or completed_work) else requirement.tier
    model = operator_model or (SMALL_ROUTE if floor == "small" else "")
    public_lookup = (job_class == "interactive" and not planned_work and not permitted_writes
                     and not ({"analysis", "long_output"} & set(requirement.features))
                     and (sequence in (("web_search",), (WEATHER_TOOL,))
                          or (sequence == ("web_fetch",) and evidence_tool == "web_fetch"))
                     and not dated_opening_request(text))
    if public_lookup and sequence in (("web_search",), (WEATHER_TOOL,)):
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
                 browser_url="", memory_available=True):
    """Select relevant tools from the existing catalog for a turn.

    Pure function: reads the request and an optional lesson list, returns the
    subset of ``available`` that the request can honestly use.
    """
    available_names = [name for name in (available or FLUXIBRI_TOOL_NAMES)
                       if name in FLUXIBRI_TOOL_NAMES]
    if not available_names:
        available_names = [name for name in FLUXIBRI_TOOL_NAMES]
    available_set = set(available_names)

    folded = intent_text(text or "")
    denied = set(tool_prohibitions(text or ""))
    if no_memory or not memory_available:
        denied |= {"memory_search", "memory_save"}
    if not browser_url:
        denied |= {"browser_open"}
    if not local_power_requested(folded):
        denied.add("power_status")
    if not system_status_requested(folded):
        denied.add("system_status")
    if not document_path(text or ""):
        denied.add("document_read")
    if not dossier_settings_requested(folded):
        denied.add("dossier_settings")
    if not workspace_requested(folded):
        denied |= {"workspace_list", "workspace_read", "workspace_write"}
    else:
        if not workspace_write_requested(folded):
            denied.add("workspace_write")
        if not workspace_local_explicit(folded):
            denied |= {"note_list", "note_read", "note_write"}
    export_wanted = document_export_requested(text or "")
    if not export_wanted:
        denied.add("document_export")

    writes = () if prohibits_writes(folded) else write_intents(folded)
    write_tools = {tool for _, tool in writes}
    artifact_steps = set(_artifact_steps(text or ""))
    if "memory_save" not in write_tools:
        denied.add("memory_save")
    if "note_write" not in write_tools and "note_write" not in artifact_steps:
        denied.add("note_write")
    if not writes and not artifact_steps and not export_wanted:
        denied |= {"note_list", "note_read"}
    forced = _forced_tool(text or "")
    if prohibits_web(folded) or not (public_evidence_tool(text or "")
                                     or explicit_fetch_requested(folded)
                                     or forced in WEB_READ_TOOLS
                                     or bool(WEB_READ_TOOLS & artifact_steps)):
        denied |= WEB_READ_TOOLS
    elif forced != WEATHER_TOOL and not is_weather_query(text or ""):
        denied.add(WEATHER_TOOL)
    if local_lookup_scope(folded) != "memory":
        denied.add("memory_search")
    if local_lookup_scope(folded) != "notes" and not export_wanted:
        denied |= {"note_list", "note_read"}

    selected = []
    for name in available_names:
        if name in denied:
            continue
        selected.append(name)
    if forced in available_set and forced not in denied and forced not in selected:
        selected.append(forced)

    selected_set = set(selected)
    return tuple(name for name in FLUXIBRI_TOOL_NAMES if name in selected_set)


def _forced_tool(text):
    try:
        from .tool_intent import ToolIntent
        return ToolIntent()._tool_for_turn(text)
    except Exception:
        return ""


strategic_tools = select_tools
strategic_tool_selection = select_tools
