"""Source verification helpers for dossier generation.

Provides URL validation and basic source checking so that
dossiers can verify their references are real and reachable.
"""

from __future__ import annotations

import urllib.error
import urllib.request
from typing import Optional


def check_url(url: str, *, timeout: float = 5.0) -> bool:
    """Check if a URL is reachable (HEAD request, fallback GET)."""
    try:
        req = urllib.request.Request(url, method="HEAD")
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return resp.status < 400
    except urllib.error.HTTPError as e:
        # Some servers reject HEAD; try GET
        if e.code in (405, 403):
            try:
                req = urllib.request.Request(url, method="GET")
                with urllib.request.urlopen(req, timeout=timeout) as resp:
                    return resp.status < 400
            except Exception:
                return False
        return e.code < 400
    except Exception:
        return False


def extract_urls(text: str) -> list[str]:
    """Extract URLs from text."""
    import re
    pattern = r'https?://[^\s<>"\')\]]+'
    return re.findall(pattern, text)


def verify_sources(text: str, *, timeout: float = 5.0) -> dict:
    """Verify all URLs in text and return a report."""
    urls = extract_urls(text)
    results = {}
    for url in urls:
        results[url] = check_url(url, timeout=timeout)
    return {
        "total": len(urls),
        "reachable": sum(1 for v in results.values() if v),
        "unreachable": [u for u, v in results.items() if not v],
        "details": results,
    }
