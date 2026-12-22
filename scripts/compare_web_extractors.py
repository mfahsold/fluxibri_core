#!/usr/bin/env python3
"""Compare local HTML extraction on operator-provided snapshots and checks.

Manifest JSON: {"cases": [{"id": "example", "html": "page.html",
 "contains": ["required phrase"], "excludes": ["navigation phrase"],
 "title": "Expected title", "authors": ["Name"], "date": "2026-01-01",
 "charset": "iso-8859-1"}]}.
Paths are relative to the manifest. No page is downloaded or stored, and the
JSON report contains check results and timings rather than page contents.
"""
from __future__ import annotations

import argparse
import importlib.metadata
import logging
import json
import os
from pathlib import Path
import statistics
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

_LOG = logging.getLogger(__name__)
try:
    from fluxibri import tools  # noqa: E402
except Exception as error:  # an optional dependency can fail while loading the baseline
    _LOG.warning("Fluxibri baseline unavailable (%s)", type(error).__name__)
    tools = None

MAX_BYTES = 400_000
MAX_CHARS = 20_000


def _normalize(value):
    return " ".join(str(value or "").casefold().split())


def _body_text(value):
    return "\n".join(" ".join(line.split()) for line in (value or "").splitlines() if line.strip())[:MAX_CHARS]


def _check(text, includes, excludes):
    normalized = _normalize(text)
    return {"required_found": sum(_normalize(s) in normalized for s in includes),
            "required_total": len(includes),
            "excluded_found": sum(_normalize(s) in normalized for s in excludes),
            "excluded_total": len(excludes)}


def _load_candidate(name):
    if name == "stdlib":
        if tools is None:
            return None
        def parse(html, url):
            return {"body": " ".join(tools._parse_html(html).parts)[:MAX_CHARS]}
        return parse
    if name in ("fluxibri-baseline", "fluxibri-webxtract"):
        if tools is None:
            return None
        def parse(html, url):
            # This runner is single-threaded; confine the opt-in to this call.
            old = os.environ.get("FLUXIBRI_WEB_EXTRACTOR")
            os.environ["FLUXIBRI_WEB_EXTRACTOR"] = "webxtract" if name == "fluxibri-webxtract" else ""
            try:
                captured = []
                body = tools.extract_main_text(html, url=url, max_chars=1500,
                                               _capture_candidate=captured)
                result = {"body": body}
                if name == "fluxibri-webxtract":
                    result["used_webxtract"] = bool(captured and captured[0] is not None)
                return result
            finally:
                if old is None:
                    os.environ.pop("FLUXIBRI_WEB_EXTRACTOR", None)
                else:
                    os.environ["FLUXIBRI_WEB_EXTRACTOR"] = old
        return parse
    if name == "trafilatura":
        try:
            import trafilatura
        except ImportError:
            return None
        except Exception as error:  # optional package initialization boundary
            _LOG.warning("Optional extractor unavailable (%s)", type(error).__name__)
            return None
        def parse(html, url):
            text = trafilatura.extract(html, url=url or None, include_comments=False,
                                        include_tables=True, favor_recall=True, output_format="txt")
            return {"body": _body_text(text)}
        return parse
    if name == "webxtract":
        try:
            import webxtract
            from webxtract import extract
        except (ImportError, OSError):
            return None
        except Exception as error:  # optional package initialization boundary
            _LOG.warning("Optional extractor unavailable (%s)", type(error).__name__)
            return None
        # Ignore WEBXTRACT_CHECKPOINT and use the installed package's own model.
        checkpoint = Path(webxtract.__file__).resolve().parent / "tiny.bin"
        def parse(html, url):
            result = extract(html, url=url or None, bundle_path=checkpoint)
            return {"body": _body_text(result.body_text),
                    "is_article": result.is_article,
                    "title": result.title, "authors": result.authors,
                    "date": result.published_at}
        return parse
    raise ValueError("unknown candidate")


def compare(manifest_path, repeats=5, include_fluxibri=False):
    path = Path(manifest_path).resolve()
    manifest = json.loads(path.read_text(encoding="utf-8"))
    cases = manifest.get("cases") if isinstance(manifest, dict) else None
    if not isinstance(cases, list) or not cases or len(cases) > 500:
        raise ValueError("manifest must contain 1–500 cases")
    if not 1 <= repeats <= 100:
        raise ValueError("repeats must be between 1 and 100")
    names = ("stdlib", "trafilatura", "webxtract")
    if include_fluxibri:
        names += ("fluxibri-baseline", "fluxibri-webxtract")
    candidates = {name: _load_candidate(name) for name in names}
    report = {"input_byte_limit": MAX_BYTES, "body_char_limit": MAX_CHARS,
              "timing": "first call and median warm in-process extraction; excludes imports, fetch and metadata for baseline extractors; model cache persists across cases",
              "repeats": repeats, "candidates": {}}
    if include_fluxibri:
        report["fluxibri_note"] = ("Both Fluxibri candidates use a 1500-character excerpt without network or rich-source selection. "
                                  "The webxtract candidate reports whether the adapter supplied its excerpt; otherwise it fell back.")
        report["webxtract_raw_import_available"] = candidates["webxtract"] is not None
    for name, extractor in candidates.items():
        entry = {"available": extractor is not None, "cases": []}
        report["candidates"][name] = entry
        if extractor is None:
            continue
        if name not in ("stdlib", "fluxibri-baseline", "fluxibri-webxtract"):
            try:
                entry["version"] = importlib.metadata.version(name)
            except importlib.metadata.PackageNotFoundError:
                entry["version"] = "unknown"
        for case in cases:
            if not isinstance(case, dict) or not isinstance(case.get("id"), str) or not isinstance(case.get("html"), str):
                raise ValueError("each case needs string id and html")
            for field in ("contains", "excludes", "authors"):
                value = case.get(field, [])
                if not isinstance(value, list) or any(not isinstance(s, str) or not s.strip() for s in value):
                    raise ValueError("case check lists must contain nonempty strings")
            html_path = (path.parent / case["html"]).resolve()
            if not html_path.is_relative_to(path.parent):
                raise ValueError("snapshot must be inside the manifest directory")
            with html_path.open("rb") as handle:
                original_bytes = os.fstat(handle.fileno()).st_size
                raw = handle.read(MAX_BYTES)
            charset = case.get("charset", "")
            if not isinstance(charset, str):
                raise ValueError("charset must be a string")
            # Match web_fetch: HTTP charset if provided, else UTF-8; unknown
            # codec falls back to UTF-8. Input limit is on original bytes.
            try:
                html = raw.decode(charset or "utf-8", "replace")
                effective_charset = charset or "utf-8"
            except LookupError:
                html = raw.decode("utf-8", "replace")
                effective_charset = "utf-8"
            url = case.get("url", "")
            if not isinstance(url, str):
                raise ValueError("url must be a string")
            item = {"id": case["id"], "input_bytes": len(raw),
                    "input_original_bytes": original_bytes,
                    "input_truncated": original_bytes > len(raw),
                    "charset": effective_charset,
                    "decoded_utf8_bytes": len(html.encode("utf-8"))}
            if name in ("fluxibri-baseline", "fluxibri-webxtract"):
                item["body_char_limit"] = 1500
            try:
                start = time.perf_counter()
                extractor(html, url)
                item["first_call_ms"] = round((time.perf_counter() - start) * 1000, 3)
                durations = []
                for _ in range(repeats):
                    start = time.perf_counter()
                    extracted = extractor(html, url)
                    durations.append((time.perf_counter() - start) * 1000)
                body = extracted.get("body") or ""
                if name == "webxtract":
                    item["is_article"] = extracted.get("is_article")
                if name == "fluxibri-webxtract":
                    item["used_webxtract"] = extracted.get("used_webxtract")
                item.update({"ok": bool(body.strip()), "body_chars": len(body),
                             "median_ms": round(statistics.median(durations), 3),
                             **_check(body, case.get("contains", []), case.get("excludes", []))})
                if name == "trafilatura" and any(field in case for field in ("title", "date", "authors")):
                    import trafilatura
                    start = time.perf_counter()
                    document = trafilatura.extract_metadata(html, default_url=url or None)
                    item["metadata_ms"] = round((time.perf_counter() - start) * 1000, 3)
                    if document is not None:
                        extracted.update({"title": document.title, "date": document.date,
                                          "authors": [document.author] if document.author else []})
                meta = {}
                for field in ("title", "date"):
                    if field in case:
                        meta[field] = (None if field not in extracted or extracted[field] is None
                                       else _normalize(extracted[field]) == _normalize(case[field]))
                if "authors" in case:
                    values = extracted.get("authors")
                    meta["authors"] = (None if values is None else
                                       sorted(map(_normalize, values)) == sorted(map(_normalize, case["authors"])))
                item["metadata"] = meta
            except Exception as error:  # an extractor is an optional dependency boundary
                item.update({"ok": False, "error": type(error).__name__})
            entry["cases"].append(item)
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", help="local JSON manifest and HTML snapshots")
    parser.add_argument("--repeats", type=int, default=5)
    parser.add_argument("--include-fluxibri", action="store_true",
                        help="also compare Fluxibri baseline and opt-in excerpts with fallback (no network)")
    args = parser.parse_args(argv)
    try:
        result = compare(args.manifest, args.repeats, args.include_fluxibri)
    except (OSError, ValueError, TypeError) as error:
        parser.error(str(error))
    print(json.dumps(result, indent=2, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
