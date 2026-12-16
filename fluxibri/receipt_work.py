"""Pure transitions and evidence validation for a bounded two-receipt comparison."""

from __future__ import annotations

from dataclasses import dataclass
from datetime import date
import hashlib
import json
import re
import unicodedata

from .documents import DocumentError, extract
from .ui_strings import t

KIND = "receipts"
SCHEMA = 1
STAGES = 2
MAX_SOURCE_CHARS = 5400
MAX_SOURCE_PAGES = 4
MAX_REPLY_CHARS = 4096
MAX_EVIDENCE_CHARS = 240
MAX_AMOUNT_CENTS = 99999999999
CURRENCIES = {"EUR": "€", "USD": "US$", "CHF": "SFr.", "GBP": "£"}
FIELDS = ("issuer", "receipt_id", "amount_cents", "currency", "due")
DATE_TOKEN = re.compile(r"(?<!\d)(?:\d{4}-\d{2}-\d{2}|\d{1,2}\.\d{1,2}\.\d{4})(?!\d)")
DATE_ROLE = re.compile(
    r"\b(?:(?P<due>fällig(?:keit(?:sdatum)?)?|zahlbar\s+bis|zahlungs(?:frist|ziel|termin)|"
    r"due(?:\s+date)?|pay(?:able)?\s+by)|rechnungsdatum|belegdatum|ausstellungsdatum|"
    r"invoice\s+date|issue\s+date|issued(?:\s+on)?)\b")
DATE_SEPARATOR = re.compile(r"(?:[\s:(–-]|\b(?:am|bis|spätestens|on|by|until|zum|den|is|ist)\b)*")
TOTAL_ROLE = re.compile(
    r"\b(?:gesamtbetrag|gesamtsumme|zahlbetrag|summe zur zahlung|brutto und fällig|"
    r"zu zahlen|endbetrag|total|amount due|balance due)\b")
CREDIT = re.compile(r"\b(?:gutschrift|stornorechnung|credit note)\b")
FIELD_BREAK = re.compile(r"[\n|]+|(?<=[.!?])\s+(?=[^\W\d_])")


class ReceiptError(ValueError):
    """The selected documents or their extracted fields need review."""


def _digest(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def read_sources(paths):
    if (not isinstance(paths, (tuple, list)) or len(paths) != STAGES
            or not all(isinstance(path, str) and 1 <= len(path) <= 4096 for path in paths)):
        raise ReceiptError(t("receipts.pick_two"))
    sources = []
    for path in paths:
        try:
            result = extract(path, pages_limit=MAX_SOURCE_PAGES, char_limit=MAX_SOURCE_CHARS)
        except (DocumentError, OSError, UnicodeError) as error:
            raise ReceiptError(t("receipts.unreadable")) from error
        if result["truncated"] or result["pages"] > result["pages_read"]:
            raise ReceiptError(t("receipts.too_long", pages=MAX_SOURCE_PAGES, chars=MAX_SOURCE_CHARS))
        name = " ".join(result["name"].split())
        sources.append({"name": name, "text": result["text"], "digest": _digest(result["text"])})
    if sources[0]["digest"] == sources[1]["digest"]:
        raise ReceiptError(t("receipts.duplicate_source"))
    return sources


def source_version(sources):
    if (not isinstance(sources, list) or len(sources) != STAGES
            or any(not isinstance(row, dict) or not isinstance(row.get("name"), str)
                   or not isinstance(row.get("text"), str)
                   or not 1 <= len(row["text"]) <= MAX_SOURCE_CHARS
                   or row.get("digest") != _digest(row["text"]) for row in sources)):
        raise ReceiptError(t("receipts.changed"))
    if sources[0]["digest"] == sources[1]["digest"]:
        raise ReceiptError(t("receipts.duplicate_source"))
    return _digest(json.dumps([SCHEMA, *sources], sort_keys=True, ensure_ascii=False))


def new_checkpoint(version: str) -> dict:
    return {"version": version, "stages": [{"attempt": 0, "state": "pending"} for _ in range(STAGES)]}


def _with_stage(checkpoint, stage, attempt, state, **fields):
    stages = list(checkpoint["stages"])
    stages[stage] = {"attempt": attempt, "state": state, **fields}
    return {**checkpoint, "stages": stages}


def start_attempt(checkpoint, stage: int) -> dict:
    """Fence any interrupted caller before requesting the unfinished branch."""
    row = checkpoint["stages"][stage]
    if row["state"] == "accepted":
        return checkpoint
    return _with_stage(checkpoint, stage, row["attempt"] + 1, "active")


def _current(checkpoint, stage, attempt, version):
    row = checkpoint["stages"][stage]
    return checkpoint["version"] == version and row["state"] == "active" and row["attempt"] == attempt


def accept_receipt(checkpoint, stage: int, attempt: int, version: str, receipt: dict) -> dict:
    if not _current(checkpoint, stage, attempt, version):
        return checkpoint
    return _with_stage(checkpoint, stage, attempt, "accepted", receipt=receipt)


def release_attempt(checkpoint, stage: int, attempt: int, version: str) -> dict:
    if not _current(checkpoint, stage, attempt, version):
        return checkpoint
    return _with_stage(checkpoint, stage, attempt, "pending")


def join_ready(checkpoint) -> bool:
    return all(row["state"] == "accepted" for row in checkpoint["stages"])


def extraction_prompt(source):
    from .prompts import REPO_PROMPTS_DIR

    instructions = (REPO_PROMPTS_DIR / "receipt_from_text.txt").read_text(encoding="utf-8")
    return instructions + json.dumps(source["text"], ensure_ascii=False)


def _normalized(value):
    return " ".join(unicodedata.normalize("NFKC", value).split()).casefold()


def _has(text, value):
    return bool(re.search(r"(?<!\w)" + re.escape(value) + r"(?!\w)", text))


def _currency_in(text, currency):
    return _has(text, currency.casefold()) or CURRENCIES[currency].casefold() in text


def _amount_in(text, amount, currency):
    if not _currency_in(text, currency):
        return False
    whole, cents = divmod(amount, 100)
    unit = rf"(?:{currency.casefold()}|{re.escape(CURRENCIES[currency].casefold())})"
    units_left = re.compile(rf"(?<!\w){unit}(?:\s*\))?[:\s]*$")
    units_right = re.compile(rf"^[\s(]*{unit}(?!\w)")
    amounts = set()
    for grouped in {str(whole), f"{whole:,}", f"{whole:,}".replace(",", "."),
                    f"{whole:,}".replace(",", " "), f"{whole:,}".replace(",", "'")}:
        for separator in (".", ","):
            amounts.add(f"{grouped}{separator}{cents:02d}")
        if cents == 0:
            amounts.add(grouped)
    numbers = "|".join(re.escape(value) for value in sorted(amounts, key=len, reverse=True))
    for match in re.finditer(rf"(?<![\w.,'])(?:{numbers})(?!\w|[.,]\d)", text):
        prefix, suffix = text[:match.start()], text[match.end():]
        before = units_left.search(prefix)
        after = units_right.match(suffix)
        if before is None and after is None:
            continue
        previous = (prefix[:before.start()] if before else prefix).rstrip()
        following = (suffix[after.end():] if after else suffix).lstrip()
        if (not previous.endswith(("-", "−", "–", "(", "'"))
                and not (previous and previous[-1].isdigit())
                and not following.startswith(("-", "−", "–", ")"))):
            return True
    return False


def _due_dates(text):
    dates = set()
    start = 0
    for match in DATE_TOKEN.finditer(text):
        labels = list(DATE_ROLE.finditer(text, start, match.start()))
        start = match.end()
        if (not labels or not labels[-1]["due"]
                or not DATE_SEPARATOR.fullmatch(text, labels[-1].end(), match.start())):
            continue
        token = match.group()
        try:
            if "." in token:
                day, month, year = (int(part) for part in token.split("."))
                dates.add(date(year, month, day).isoformat())
            else:
                dates.add(date.fromisoformat(token).isoformat())
        except ValueError:
            dates.add("")
    return dates


def _payable_amount(source, amount, currency):
    for line in FIELD_BREAK.split(source):
        line = _normalized(line)
        role = TOTAL_ROLE.search(line)
        if role and _amount_in(line[role.end():], amount, currency):
            return True
    return False


def _unique_fields(pairs):
    fields = dict(pairs)
    if len(fields) != len(pairs):
        raise ValueError("Duplicate receipt field.")
    return fields


@dataclass(frozen=True)
class Receipt:
    issuer: str
    receipt_id: str
    amount_cents: int
    currency: str
    due: str
    evidence: dict

    @classmethod
    def parse(cls, answer, source):
        error = ReceiptError(t("receipts.invalid"))
        if not isinstance(answer, str) or len(answer) > MAX_REPLY_CHARS:
            raise error
        answer = answer.strip()
        fenced = re.fullmatch(r"```(?:json)?\s*\n(.*?)\n```", answer, re.I | re.S)
        try:
            value = json.loads(fenced[1] if fenced else answer, object_pairs_hook=_unique_fields)
        except (ValueError, RecursionError):
            raise error from None
        if not isinstance(value, dict) or value.keys() != {*FIELDS, "evidence"}:
            raise error
        evidence = value["evidence"]
        if not isinstance(evidence, dict) or evidence.keys() != set(FIELDS):
            raise error
        issuer, receipt_id, amount, currency, due = (value[key] for key in FIELDS)
        if (not isinstance(issuer, str) or not 1 <= len(issuer.strip()) <= 120
                or not isinstance(receipt_id, str) or not 1 <= len(receipt_id.strip()) <= 80
                or not all(ch.isprintable() for ch in issuer + receipt_id)
                or type(amount) is not int or not 0 < amount <= MAX_AMOUNT_CENTS
                or not isinstance(currency, str) or currency not in CURRENCIES
                or not isinstance(due, str) or not re.fullmatch(r"\d{4}-\d{2}-\d{2}", due)):
            raise error
        try:
            day = date.fromisoformat(due)
        except ValueError:
            raise error from None
        document = _normalized(source["text"])
        if any(not isinstance(quote, str) or not 1 <= len(quote.strip()) <= MAX_EVIDENCE_CHARS
               or _normalized(quote) not in document for quote in evidence.values()):
            raise error
        quotes = {field: _normalized(quote) for field, quote in evidence.items()}
        dates = {due} | {f"{d}.{m}.{day.year}" for d in (day.day, f"{day.day:02d}")
                         for m in (day.month, f"{day.month:02d}")}
        if (CREDIT.search(document)
                or not _has(quotes["issuer"], _normalized(issuer))
                or not _has(quotes["receipt_id"], _normalized(receipt_id))
                or not _amount_in(quotes["amount_cents"], amount, currency)
                or not _payable_amount(source["text"], amount, currency)
                or not _currency_in(quotes["currency"], currency)
                or not any(_has(quotes["due"], option) for option in dates)
                or _due_dates(document) != {due}):
            raise error
        return cls(issuer.strip(), receipt_id.strip(), amount, currency, due, evidence)


def compare(first: Receipt, second: Receipt) -> dict:
    """Join verified fields only, preserving ties and never mixing currencies."""
    if (_normalized(first.issuer), _normalized(first.receipt_id)) == (
            _normalized(second.issuer), _normalized(second.receipt_id)):
        if (first.amount_cents, first.currency, first.due) == (second.amount_cents, second.currency, second.due):
            raise ReceiptError(t("receipts.duplicate"))
        raise ReceiptError(t("receipts.conflict"))
    if first.currency != second.currency:
        raise ReceiptError(t("receipts.mixed_currency"))
    earliest = min(first.due, second.due)
    return {"total_cents": first.amount_cents + second.amount_cents,
            "currency": first.currency, "first_due": earliest,
            "first_receipts": [row.receipt_id for row in (first, second) if row.due == earliest]}
