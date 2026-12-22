"""Optional, local Webxtract article extraction for an explicit experiment.

This module does not fetch URLs or enable itself. Callers keep control over
network checks and must fall back when the optional dependency cannot provide
a usable article. The installed package, including its model, stays outside
the repository.
"""

import importlib
import logging
from pathlib import Path

_LOG = logging.getLogger(__name__)
_VERSION = "0.0.2"
_MAX_HTML_BYTES = 400_000
_MIN_BODY_CHARS = 80
_MIN_BODY_WORDS = 8


def extract_article(html, *, url=None):
    """Return a usable article body, or ``None`` for the caller's fallback.

    Only the explicitly qualified upstream package version is supported.
    Supplying its own bundled checkpoint explicitly prevents the upstream
    ``WEBXTRACT_CHECKPOINT`` environment override from choosing another file.
    No input or URL is included in diagnostic messages.
    """
    if not isinstance(html, str) or not html or len(html) > _MAX_HTML_BYTES:
        return None
    if url is not None and not isinstance(url, str):
        return None
    try:
        if len(html.encode("utf-8")) > _MAX_HTML_BYTES:
            return None
    except UnicodeEncodeError:
        return None

    try:
        package = importlib.import_module("webxtract")
    except ImportError:
        _LOG.warning("Optional Webxtract dependency unavailable (ImportError)")
        return None
    except Exception as error:  # contain optional third-party initialization
        _LOG.warning("Optional article extractor unavailable (%s)", type(error).__name__)
        return None

    try:
        if getattr(package, "__version__", None) != _VERSION:
            _LOG.warning("Optional Webxtract dependency has an unsupported version")
            return None
        module_path = getattr(package, "__file__", None)
        if not isinstance(module_path, str) or not module_path:
            return None
        checkpoint = Path(module_path).resolve().parent / "tiny.bin"
        if not checkpoint.is_file():
            _LOG.warning("Optional Webxtract checkpoint is unavailable")
            return None
        result = package.extract(html, url=url, bundle_path=checkpoint)
        if getattr(result, "is_article", None) is not True:
            return None
        body = getattr(result, "body_text", None)
        if not isinstance(body, str):
            return None
        body = body.strip()
        if not _MIN_BODY_CHARS <= len(body) <= _MAX_HTML_BYTES or len(body.split()) < _MIN_BODY_WORDS:
            return None
        return body
    except Exception as error:  # a failed optional extractor must not block fallback
        _LOG.warning("Optional article extraction failed (%s)", type(error).__name__)
        return None
