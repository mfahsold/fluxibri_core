"""One diagnostic language for the voice chain.

Human logs answer "what happened?".  JSON Lines answers "which stage, in
which session/turn, with which result, and how long did it take?"  The two
are deliberately the same records, not a verbose mode and a second truth.

Environment:

    FLUXIBRI_LOG_LEVEL    DEBUG | INFO | WARNING | ERROR (default INFO)
    FLUXIBRI_LOG_FORMAT   text | json (default text on stderr)
    FLUXIBRI_LOG_JSON     optional JSONL file path, independent of stderr
    FLUXIBRI_LOG_AUDIO    1 logs every audio window (very noisy; debug only)

No third-party dependencies: the gate and the voice runtime stay standard
library Python.
"""

from __future__ import annotations

from contextlib import contextmanager
from contextvars import ContextVar
import datetime as _datetime
import json
import logging
import os
import sys
import uuid

_CONTEXT = ContextVar("fluxibri_voice_context", default={})
_CONFIGURED = False


def new_id(prefix: str) -> str:
    """Short, log-friendly identity; correlation matters more than secrecy."""
    return "%s_%s" % (prefix, uuid.uuid4().hex[:10])


def context() -> dict:
    return dict(_CONTEXT.get())


@contextmanager
def bind(**fields):
    """Add fields to every record emitted inside this scope."""
    merged = dict(_CONTEXT.get())
    merged.update({key: value for key, value in fields.items()
                   if value is not None})
    token = _CONTEXT.set(merged)
    try:
        yield merged
    finally:
        _CONTEXT.reset(token)


def _plain(value):
    if isinstance(value, (str, int, float, bool)) or value is None:
        return value
    if isinstance(value, dict):
        return {str(k): _plain(v) for k, v in value.items()}
    if isinstance(value, (list, tuple)):
        return [_plain(v) for v in value]
    return repr(value)


def fields_for(record: logging.LogRecord) -> dict:
    fields = dict(_CONTEXT.get())
    fields.update(getattr(record, "fields", {}) or {})
    return {key: _plain(value) for key, value in fields.items()}


class ContextFilter(logging.Filter):
    def filter(self, record):
        record.context_fields = fields_for(record)
        return True


class TextFormatter(logging.Formatter):
    """Readable in a terminal and greppable in a file."""

    def format(self, record):
        fields = fields_for(record)
        context = ""
        session = fields.pop("session_id", None)
        turn = fields.pop("turn_id", None)
        if session:
            context += " session=%s" % session
        if turn:
            context += " turn=%s" % turn
        event = getattr(record, "event", "")
        event_part = " [%s]" % event if event else ""
        extras = ""
        if fields:
            extras = " | " + " ".join(
                "%s=%s" % (key, fields[key]) for key in sorted(fields))
        message = record.getMessage()
        stamp = self.formatTime(record, "%Y-%m-%dT%H:%M:%S")
        line = "%s %-5s %s%s%s: %s%s" % (
            stamp, record.levelname, record.name, context, event_part,
            message, extras)
        if record.exc_info:
            line += "\n" + self.formatException(record.exc_info)
        return line


class JsonFormatter(logging.Formatter):
    def format(self, record):
        payload = {
            "ts": _datetime.datetime.now(_datetime.timezone.utc).isoformat(
                timespec="milliseconds"),
            "level": record.levelname.lower(),
            "logger": record.name,
            "event": getattr(record, "event", "log"),
            "message": record.getMessage(),
        }
        payload.update(fields_for(record))
        if record.exc_info:
            payload["exception"] = self.formatException(record.exc_info)
        return json.dumps(payload, ensure_ascii=False, sort_keys=True)


def configure_logging(component: str = "voice", stream=None):
    """Configure stderr plus an optional JSONL sink.

    Idempotent per process.  Tests may pass a stream; production leaves it on
    stderr, where the session service and launchd can capture it.
    """
    global _CONFIGURED
    level_name = os.environ.get("FLUXIBRI_LOG_LEVEL", "").strip().upper()
    if not level_name:
        level_name = "DEBUG" if os.environ.get("CHAIN_VERBOSE") else "INFO"
    level = getattr(logging, level_name, logging.INFO)
    fmt = os.environ.get("FLUXIBRI_LOG_FORMAT", "text").strip().lower()
    if fmt not in ("text", "json"):
        fmt = "text"

    root = logging.getLogger()
    if _CONFIGURED:
        for handler in list(root.handlers):
            root.removeHandler(handler)
    root.setLevel(level)
    handler = logging.StreamHandler(stream or sys.stderr)
    handler.addFilter(ContextFilter())
    handler.setFormatter(JsonFormatter() if fmt == "json" else TextFormatter())
    root.addHandler(handler)

    json_path = os.environ.get("FLUXIBRI_LOG_JSON", "").strip()
    if json_path:
        try:
            os.makedirs(os.path.dirname(os.path.abspath(json_path)),
                        exist_ok=True)
            file_handler = logging.FileHandler(json_path, encoding="utf-8")
            file_handler.setLevel(level)
            file_handler.addFilter(ContextFilter())
            file_handler.setFormatter(JsonFormatter())
            root.addHandler(file_handler)
        except OSError as error:
            # Diagnostics must not take down the voice service.  The text log
            # records where the JSONL sink failed, and the service continues.
            logging.getLogger(component).error(
                "JSONL logging unavailable: %s", error,
                extra={"event": "logging.file_failed",
                       "fields": {"path": json_path,
                                  "error": repr(error)}})
    _CONFIGURED = True
    logging.getLogger(component).debug(
        "logging configured", extra={"event": "logging.configured",
                                     "fields": {"level": level_name,
                                                "format": fmt,
                                                "json_path": json_path or None}})
    return level


def log_event(logger, level: int, event: str, message: str = "", **fields):
    logger.log(level, message or event,
               extra={"event": event, "fields": fields})


def debug(logger, event: str, message: str = "", **fields):
    log_event(logger, logging.DEBUG, event, message, **fields)


def info(logger, event: str, message: str = "", **fields):
    log_event(logger, logging.INFO, event, message, **fields)


def warning(logger, event: str, message: str = "", **fields):
    log_event(logger, logging.WARNING, event, message, **fields)


def error(logger, event: str, message: str = "", **fields):
    log_event(logger, logging.ERROR, event, message, **fields)
