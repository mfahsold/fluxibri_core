#!/usr/bin/env python3
"""Model-agnostic, deterministically verified Fleet Benchmark Campaign Runner.

Discovers active text routes dynamically from Powergate's passive ``/channels``
endpoint (never hardcoding model or host names), runs 28 mixed EN/DE tasks
across ``logic``, ``math``, ``coding``, and ``business`` with zero LLM-as-judge,
strictly separates cold-start from warm streaming measurements, and prints a
Markdown leaderboard plus optional JSON and Markdown reports.

Standard library + in-repo ``fluxibri`` modules only.
"""

from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from decimal import Decimal, InvalidOperation
import http.client
import json
import math
import os
from pathlib import Path
import re
import shlex
from statistics import median
import subprocess
import sys
import tempfile
import time
from typing import Any, Callable, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.calibration import wilson_upper  # noqa: E402
from fluxibri.config import (  # noqa: E402
    DEFAULT_GATE_URL,
    chat_url_for_gate,
    default_gate_url,
    qualify_model,
)
from fluxibri.gate_http import (  # noqa: E402
    channel_is_tunneled,
    extract_choice_text,
    fetch_channels,
    fetch_gate_json,
    is_loopback_host,
    local_opener,
    normalize_gate_url,
    parse_surplus_header,
    parse_warm_header,
    strip_think_tags,
    suppress_thinking,
)
from fluxibri.models_ctl import ALLOWLISTED_UNLOAD_PORTS, unload_local_worker  # noqa: E402
from fluxibri import openui as openui_mod  # noqa: E402
from fluxibri.power import power_source  # noqa: E402

SCHEMA = 1
CATEGORIES: Tuple[str, ...] = ("logic", "math", "coding", "business")
THINKING_MODES: Tuple[str, ...] = ("default", "on", "off")
DEFAULT_TASKS_PATH = ROOT / "tests" / "fixtures" / "bench_campaign_tasks.json"
DEFAULT_TIMEOUT_S = 120.0
DEFAULT_SANDBOX_TIMEOUT_S = 5.0
DEFAULT_COLD_START_BUDGET_S = 180.0
SANDBOX_SENTINEL = "__FLUXIBRI_SANDBOX_PASS__"

_FENCE_RE = re.compile(r"```([A-Za-z0-9_+-]*)\s*\n(.*?)```", re.DOTALL)
_SQL_FORBIDDEN_RE = re.compile(
    r"\b(ATTACH|DETACH|PRAGMA|INSERT|UPDATE|DELETE|DROP|ALTER|CREATE|REPLACE|VACUUM)\b",
    re.IGNORECASE,
)
_UNIT_SUFFIX_RE = re.compile(
    r"\s*(?:%|eur|euro|euros|€|usd|\$|min|mins|minute|minutes|minuten|"
    r"kwh|wh|w|kw|packs|packungen|stk\.?|stueck|stück|days|tage|months|monate|pp)\s*$",
    re.IGNORECASE,
)
_FINAL_LINE_RE = re.compile(
    r"^(?:[-*•]\s*)?(?:\*{1,2}\s*)?final(?:\s+answer)?(?:\s*\*{1,2})?\s*[:=]\s*(.+)$",
    re.IGNORECASE,
)
_LABELED_LINE_RE = re.compile(
    r"^(?:[-*•]\s*)?(?:\*{1,2}\s*)?(?:final(?:\s+answer)?|answer|ergebnis|antwort)(?:\s*\*{1,2})?\s*[:=]\s*(.+)$",
    re.IGNORECASE,
)
TRUNCATED_DETAIL_SUFFIX = "(truncated at max_tokens)"


# ---------------------------------------------------------------------------
# Pure statistical & formatting helpers
# ---------------------------------------------------------------------------


def wilson_lower(passed: int, total: int, z: float = 1.96) -> float:
    """Wilson 95% lower confidence bound reusing Fluxibri's shared helper."""
    if total <= 0 or passed <= 0:
        return 0.0
    return max(0.0, 1.0 - wilson_upper(total - passed, total, z=z))


def percentile(values: Sequence[float], q: float) -> float:
    """Nearest-rank percentile over non-empty positive samples."""
    if not values:
        return 0.0
    ordered = sorted(float(v) for v in values)
    idx = min(len(ordered) - 1, max(0, int(math.ceil(q * len(ordered))) - 1))
    return ordered[idx]


def format_power_banner(power_mode: str, source: str, surplus_w: Optional[float]) -> str:
    """Explicitly distinguish real plant power, simulated power, and dev bypass."""
    surplus_txt = (
        f"{int(round(surplus_w))} W"
        if isinstance(surplus_w, (int, float)) and math.isfinite(surplus_w)
        else "n/a"
    )
    if power_mode == "off" or source == "development":
        return (
            f"DEVELOPMENT BYPASS (`POWERGATE_MODE=off`, source={source}, "
            f"surplus={surplus_txt}) — energy gating bypassed; NOT real-plant solar power"
        )
    if source == "simulated":
        return (
            f"SIMULATED POWER (`POWERGATE_MODE={power_mode}`, source=simulated, "
            f"surplus={surplus_txt}) — NOT real-plant telemetry"
        )
    if power_mode == "on" and source == "exporter":
        return (
            f"REAL PLANT TELEMETRY (`POWERGATE_MODE=on`, source=exporter, "
            f"surplus={surplus_txt})"
        )
    return (
        f"UNKNOWN POWER STATE (`POWERGATE_MODE={power_mode}`, source={source}, "
        f"surplus={surplus_txt})"
    )


def short_power_tag(power_mode: str, source: str) -> str:
    """Compact power badge for leaderboard table cells."""
    if power_mode == "off" or source == "development":
        return "dev-off"
    if source == "simulated":
        return "simulated"
    if power_mode == "on" and source == "exporter":
        return "real-plant"
    return "unknown"


# ---------------------------------------------------------------------------
# Task loading & validation
# ---------------------------------------------------------------------------


def parse_categories(raw: str) -> List[str]:
    """Parse and validate a comma-separated category filter."""
    parts = [item.strip().lower() for item in str(raw or "").split(",") if item.strip()]
    if not parts:
        raise ValueError("Specify at least one category from: " + ", ".join(CATEGORIES))
    invalid = [item for item in parts if item not in CATEGORIES]
    if invalid:
        raise ValueError(
            "Unknown category(ies): " + ", ".join(invalid)
            + " (valid: " + ", ".join(CATEGORIES) + ")"
        )
    deduped: List[str] = []
    for item in parts:
        if item not in deduped:
            deduped.append(item)
    return deduped


def load_tasks(
    path: Path = DEFAULT_TASKS_PATH,
    categories: Optional[Sequence[str]] = None,
) -> List[Dict[str, Any]]:
    """Load and validate benchmark tasks from JSON fixture."""
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    if not isinstance(data, dict) or data.get("schema") != SCHEMA:
        raise ValueError(f"Unsupported tasks fixture schema in {path}")
    raw_tasks = data.get("tasks")
    if not isinstance(raw_tasks, list) or not raw_tasks:
        raise ValueError(f"Tasks fixture {path} contains no tasks")
    wanted = set(categories) if categories else set(CATEGORIES)
    selected: List[Dict[str, Any]] = []
    seen_ids: set[str] = set()
    for item in raw_tasks:
        if not isinstance(item, dict):
            raise ValueError("Every task entry must be a JSON object")
        task_id = str(item.get("id") or "").strip()
        cat = str(item.get("category") or "").strip().lower()
        if not task_id or task_id in seen_ids:
            raise ValueError(f"Missing or duplicate task id: {task_id!r}")
        if cat not in CATEGORIES:
            raise ValueError(f"Task {task_id} has invalid category {cat!r}")
        seen_ids.add(task_id)
        if cat in wanted:
            selected.append(item)
    if not selected:
        raise ValueError("No tasks matched requested categories")
    return selected


# ---------------------------------------------------------------------------
# Dynamic fleet discovery & local workstation unload safety
# ---------------------------------------------------------------------------


def discover_text_routes(
    channels_payload: Mapping[str, Any],
) -> Tuple[List[str], Dict[str, Dict[str, Any]]]:
    """Extract all advertised text ``channel:model`` routes from ``GET /channels``."""
    raw_channels = channels_payload.get("channels") if isinstance(channels_payload, Mapping) else None
    if not isinstance(raw_channels, list):
        raise ValueError("Powergate /channels payload has no channels list")
    routes: List[str] = []
    channels_by_name: Dict[str, Dict[str, Any]] = {}
    for ch in raw_channels:
        if not isinstance(ch, Mapping):
            continue
        name = str(ch.get("name") or "").strip()
        if not name:
            continue
        channels_by_name[name] = dict(ch)
        if str(ch.get("capability") or "").strip().lower() != "text":
            continue
        models = ch.get("models")
        if not isinstance(models, list):
            continue
        for model in models:
            model_str = str(model or "").strip()
            if not model_str:
                continue
            route = qualify_model(name, model_str)
            if route not in routes:
                routes.append(route)
    return routes, channels_by_name


def resolve_routes(
    requested: str,
    channels_payload: Mapping[str, Any],
) -> Tuple[List[str], Dict[str, Dict[str, Any]]]:
    """Resolve ``--routes`` (``all`` or comma-separated routes/channels)."""
    discovered, channels_by_name = discover_text_routes(channels_payload)
    raw = str(requested or "all").strip()
    if not raw or raw.lower() == "all":
        return discovered, channels_by_name

    resolved: List[str] = []
    for token in (item.strip() for item in raw.split(",") if item.strip()):
        if ":" in token:
            if token not in resolved:
                resolved.append(token)
            continue
        ch_routes = [r for r in discovered if r.partition(":")[0] == token]
        if ch_routes:
            for r in ch_routes:
                if r not in resolved:
                    resolved.append(r)
        elif token not in resolved:
            # Explicit pool alias or direct route name requested by caller.
            resolved.append(token)
    return resolved, channels_by_name


def local_unload_port(channel_info: Optional[Mapping[str, Any]]) -> Optional[int]:
    """Return the loopback unload port iff ``channel_info`` is a local workstation worker.

    Never returns a port for remote hosts, tunneled loopback channels, or ports
    outside Powergate's allowlisted local worker ports.
    """
    if not isinstance(channel_info, Mapping):
        return None
    if channel_is_tunneled(channel_info):
        return None
    host_group = str(channel_info.get("host_group") or "").strip()
    if host_group not in ("", "local"):
        return None
    base = str(channel_info.get("base") or "").strip()
    if not base:
        return None
    try:
        parsed = urllib.parse.urlsplit(base)
        port = parsed.port
    except ValueError:
        return None
    if not is_loopback_host(parsed.hostname):
        return None
    if port is None or port not in ALLOWLISTED_UNLOAD_PORTS:
        return None
    return int(port)


def unload_local_channel(
    port: int,
    *,
    gate_url: str,
    opener: Optional[Any] = None,
) -> Dict[str, Any]:
    """Invoke Fluxibri's allowlisted loopback ``POST /_fluxibri/unload`` helper."""
    return unload_local_worker(
        port=port,
        gate_url=gate_url,
        opener=opener,
        include_inventory=False,
    )


# ---------------------------------------------------------------------------
# Deterministic verifiers (zero LLM-as-judge)
# ---------------------------------------------------------------------------


def _scan_json_objects(text: str) -> List[Dict[str, Any]]:
    """Find all top-level or embedded JSON object dicts inside ``text`` in order."""
    decoder = json.JSONDecoder()
    found: List[Dict[str, Any]] = []
    idx = 0
    length = len(text)
    while idx < length:
        pos = text.find("{", idx)
        if pos < 0:
            break
        try:
            obj, end = decoder.raw_decode(text, pos)
        except ValueError:
            idx = pos + 1
            continue
        if isinstance(obj, dict):
            found.append(obj)
        idx = max(pos + 1, end)
    return found


def extract_json_object(text: str, *, allow_trailing: bool = False) -> Optional[Dict[str, Any]]:
    """Parse one JSON object from model output (raw, fenced, or trailing)."""
    cleaned = strip_think_tags(text).strip()
    if not cleaned:
        return None
    # 1. Try direct strict JSON parse first.
    try:
        direct = json.loads(cleaned)
        if isinstance(direct, dict):
            return direct
    except ValueError:
        pass
    # 2. Try fenced ```json``` (or untagged ```) block.
    fences = _FENCE_RE.findall(cleaned)
    if fences:
        for lang, body in reversed(fences):
            if lang.lower() in ("", "json"):
                try:
                    parsed = json.loads(body.strip())
                    if isinstance(parsed, dict):
                        if allow_trailing or len(fences) == 1:
                            return parsed
                except ValueError:
                    continue
    # 3. Trailing JSON object after brief scratchpad (when permitted).
    if allow_trailing:
        objects = _scan_json_objects(cleaned)
        if objects:
            return objects[-1]
    return None


def parse_decimal_value(raw: Any) -> Optional[Decimal]:
    """Parse a finite numeric value (int, float, numeric string, or fraction) to Decimal."""
    if isinstance(raw, bool) or raw is None:
        return None
    if isinstance(raw, int):
        return Decimal(raw)
    if isinstance(raw, float):
        if not math.isfinite(raw):
            return None
        return Decimal(str(raw))
    if not isinstance(raw, str):
        return None

    token = raw.strip()
    if not token:
        return None
    # Strip trailing unit labels (e.g. "50.78%", "365.06 EUR").
    prev = None
    while prev != token:
        prev = token
        token = _UNIT_SUFFIX_RE.sub("", token).strip()
    token = token.lstrip("€$").strip()
    if not token:
        return None

    # Exact rational fraction such as "8/11".
    frac = re.fullmatch(r"([+-]?\d+)\s*/\s*([+-]?\d+)", token)
    if frac:
        denom = int(frac.group(2))
        if denom == 0:
            return None
        return Decimal(int(frac.group(1))) / Decimal(denom)

    # Normalize thousands/decimal separators cleanly.
    compact = token.replace(" ", "").replace("\u00a0", "").replace("_", "")
    if "," in compact and "." in compact:
        if compact.rfind(",") > compact.rfind("."):
            # European 1.234,56 -> 1234.56
            compact = compact.replace(".", "").replace(",", ".")
        else:
            # English 1,234.56 -> 1234.56
            compact = compact.replace(",", "")
    elif "," in compact:
        if re.fullmatch(r"[+-]?\d{1,3}(?:,\d{3})+", compact):
            compact = compact.replace(",", "")
        elif compact.count(",") == 1:
            compact = compact.replace(",", ".")
        else:
            return None
    elif compact.count(".") > 1:
        if re.fullmatch(r"[+-]?\d{1,3}(?:\.\d{3})+", compact):
            compact = compact.replace(".", "")
        else:
            return None

    if not re.fullmatch(r"[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?", compact):
        return None
    try:
        dec = Decimal(compact)
    except InvalidOperation:
        return None
    return dec if dec.is_finite() else None


def _values_equal_strict(
    actual: Any,
    expected: Any,
    *,
    path: str = "",
    unordered_keys: Iterable[str] = (),
    numeric_tolerances: Mapping[str, str] = (),
) -> Tuple[bool, str]:
    """Deep deterministic comparison rejecting bool/int coercion and extra keys."""
    if path in numeric_tolerances:
        if type(actual) not in (int, float) or not math.isfinite(float(actual)):
            return False, f"{path}: expected JSON number, got {actual!r}"
        got_dec = parse_decimal_value(actual)
        exp_dec = parse_decimal_value(expected)
        if got_dec is None or exp_dec is None:
            return False, f"{path}: expected numeric value"
        tol = Decimal(str(numeric_tolerances[path]))
        if abs(got_dec - exp_dec) > tol:
            return False, f"{path}: got {got_dec}, expected {exp_dec} (±{tol})"
        return True, "ok"

    if isinstance(expected, bool):
        if type(actual) is not bool or actual is not expected:
            return False, f"{path or 'value'}: expected bool {expected!r}, got {actual!r}"
        return True, "ok"

    if isinstance(expected, int):
        if type(actual) is not int or actual != expected:
            return False, f"{path or 'value'}: expected int {expected!r}, got {actual!r}"
        return True, "ok"

    if isinstance(expected, float):
        got_dec = parse_decimal_value(actual)
        exp_dec = parse_decimal_value(expected)
        if got_dec is None or exp_dec is None or got_dec != exp_dec:
            return False, f"{path or 'value'}: expected {expected!r}, got {actual!r}"
        return True, "ok"

    if isinstance(expected, str):
        if not isinstance(actual, str) or actual != expected:
            return False, f"{path or 'value'}: expected {expected!r}, got {actual!r}"
        return True, "ok"

    if isinstance(expected, list):
        if not isinstance(actual, list) or len(actual) != len(expected):
            return False, f"{path or 'list'}: length/type mismatch"
        if path in set(unordered_keys):
            # Strict element type check + multiset equality.
            if any(type(a) is bool for a in actual):
                return False, f"{path}: boolean element not allowed"
            exp_typed = sorted((type(x).__name__, json.dumps(x, sort_keys=True)) for x in expected)
            got_typed = sorted((type(x).__name__, json.dumps(x, sort_keys=True)) for x in actual)
            if got_typed != exp_typed:
                return False, f"{path}: unordered elements mismatch (got {actual!r})"
            return True, "ok"
        for idx, (a_item, e_item) in enumerate(zip(actual, expected)):
            ok, reason = _values_equal_strict(
                a_item,
                e_item,
                path=f"{path}[{idx}]",
                unordered_keys=unordered_keys,
                numeric_tolerances=numeric_tolerances,
            )
            if not ok:
                return False, reason
        return True, "ok"

    if isinstance(expected, dict):
        if not isinstance(actual, dict):
            return False, f"{path or 'root'}: expected JSON object"
        exp_keys = set(expected.keys())
        got_keys = set(actual.keys())
        if got_keys != exp_keys:
            missing = sorted(exp_keys - got_keys)
            extra = sorted(got_keys - exp_keys)
            return False, f"{path or 'root'}: keys mismatch (missing={missing}, extra={extra})"
        for key, exp_val in expected.items():
            sub_path = f"{path}.{key}" if path else key
            ok, reason = _values_equal_strict(
                actual[key],
                exp_val,
                path=sub_path,
                unordered_keys=unordered_keys,
                numeric_tolerances=numeric_tolerances,
            )
            if not ok:
                return False, reason
        return True, "ok"

    return (actual == expected, "ok" if actual == expected else f"{path}: value mismatch")


def _verify_json_exact(text: str, spec: Mapping[str, Any]) -> Tuple[bool, str]:
    parsed = extract_json_object(text, allow_trailing=bool(spec.get("allow_trailing_json")))
    if parsed is None:
        return False, "invalid_or_missing_json"
    ok, reason = _values_equal_strict(
        parsed,
        spec["expected"],
        unordered_keys=spec.get("unordered_list_keys") or (),
        numeric_tolerances=spec.get("numeric_tolerances") or {},
    )
    return (True, "passed") if ok else (False, reason)


def _verify_json_abstention(text: str, spec: Mapping[str, Any]) -> Tuple[bool, str]:
    parsed = extract_json_object(text, allow_trailing=False)
    if parsed is None:
        return False, "invalid_or_missing_json"
    expected_ans = bool(spec.get("expected_answerable", False))
    answerable = parsed.get("answerable")
    if type(answerable) is not bool or answerable is not expected_ans:
        return False, f"expected answerable={expected_ans!r}, got {answerable!r}"
    if not expected_ans and parsed.get("value") is not None:
        return False, "fabricated value despite unanswerable premise"
    missing_info = parsed.get("missing_info")
    if not isinstance(missing_info, str) or not missing_info.strip():
        return False, "missing_info must be a non-empty string"
    pattern = str(spec.get("missing_info_regex") or "")
    if pattern and not re.search(pattern, missing_info, re.IGNORECASE):
        return False, f"missing_info did not name missing quantity ({missing_info!r})"
    return True, "passed"


def _verify_ifeval_constraints(text: str, spec: Mapping[str, Any]) -> Tuple[bool, str]:
    cleaned = strip_think_tags(text).strip()
    if not cleaned:
        return False, "empty_response"
    lines = cleaned.splitlines()
    exact_lines = int(spec["exact_lines"])
    if len(lines) != exact_lines:
        return False, f"expected exactly {exact_lines} lines, got {len(lines)}"
    prefix = str(spec.get("line_prefix") or "")
    min_words = int(spec.get("min_words_per_line") or 0)
    max_words = int(spec.get("max_words_per_line") or 10**6)
    ending_counts_got: Dict[str, int] = {}
    bodies: List[str] = []
    for idx, line in enumerate(lines, 1):
        if prefix and not line.startswith(prefix):
            return False, f"line {idx} does not start with {prefix!r}"
        body = line[len(prefix):].strip()
        words = [w for w in body.split() if re.search(r"[0-9A-Za-zÄÖÜäöüß]", w)]
        if not (min_words <= len(words) <= max_words):
            return False, f"line {idx} has {len(words)} words (expected {min_words}..{max_words})"
        if not body:
            return False, f"line {idx} is empty"
        end_ch = body[-1]
        ending_counts_got[end_ch] = ending_counts_got.get(end_ch, 0) + 1
        bodies.append(body)

    full_text = "\n".join(bodies)
    for required_word in spec.get("required_exact_words") or ():
        pattern = r"(?<![0-9A-Za-zÄÖÜäöüß_])" + re.escape(str(required_word)) + r"(?![0-9A-Za-zÄÖÜäöüß_])"
        if not re.search(pattern, full_text):
            return False, f"missing required exact word {required_word!r}"
    for forbidden in spec.get("forbidden_words_ci") or ():
        if str(forbidden).casefold() in full_text.casefold():
            return False, f"contained forbidden word {forbidden!r}"
    expected_endings = {str(k): int(v) for k, v in (spec.get("ending_counts") or {}).items()}
    if ending_counts_got != expected_endings:
        return False, f"line endings mismatch (got {ending_counts_got}, expected {expected_endings})"
    return True, "passed"


def _clean_labeled_token(raw: str) -> str:
    """Strip common Markdown wrappers around a labeled numeric answer."""
    token = raw.strip()
    prev = None
    while prev != token:
        prev = token
        if token.startswith("**") and token.endswith("**") and len(token) > 4:
            token = token[2:-2].strip()
        elif token.startswith("__") and token.endswith("__") and len(token) > 4:
            token = token[2:-2].strip()
        elif len(token) > 2 and token[0] == token[-1] and token[0] in ("`", "*", "_", "$"):
            token = token[1:-1].strip()
        elif token.endswith(".") and not re.search(r"\d\.$", token):
            token = token[:-1].strip()
    if token.endswith(".") and re.fullmatch(r"[+-]?\d+(?:[.,]\d+)?\.", token):
        token = token[:-1].strip()
    return token.strip("*`").strip()


def _verify_decimal_answer(text: str, spec: Mapping[str, Any]) -> Tuple[bool, str]:
    cleaned = strip_think_tags(text).strip()
    if not cleaned:
        return False, "empty_response"

    raw_answer: Any = None
    objects = _scan_json_objects(cleaned)
    answer_objs = [obj for obj in objects if "answer" in obj]
    if answer_objs:
        raw_answer = answer_objs[-1]["answer"]
    else:
        # Clean non-JSON fallback: explicit "FINAL:" line, labeled last line, or standalone numeric reply.
        lines = [line.strip() for line in cleaned.splitlines() if line.strip()]
        for line in reversed(lines):
            final_match = _FINAL_LINE_RE.match(line)
            if final_match:
                raw_answer = _clean_labeled_token(final_match.group(1))
                break
        if raw_answer is None:
            last_line = lines[-1] if lines else ""
            labeled = _LABELED_LINE_RE.match(last_line)
            if labeled:
                raw_answer = _clean_labeled_token(labeled.group(1))
            elif objects:
                return False, "json_missing_answer_key"
            elif len(lines) == 1:
                raw_answer = _clean_labeled_token(last_line)

    actual = parse_decimal_value(raw_answer)
    if actual is None:
        return False, f"unparseable_numeric_answer ({raw_answer!r})"
    if spec.get("require_integer") and actual != actual.to_integral_value():
        return False, f"expected integer, got {actual}"
    expected = Decimal(str(spec["expected"]))
    tol = Decimal(str(spec.get("tolerance") or "0"))
    if abs(actual - expected) > tol:
        return False, f"numeric mismatch: got {actual}, expected {expected} (±{tol})"
    return True, "passed"


def extract_code_block(text: str, languages: Sequence[str]) -> str:
    """Extract the most relevant fenced code block (or raw fallback) from model text."""
    cleaned = strip_think_tags(text).strip()
    if not cleaned:
        return ""
    wanted = {lang.lower() for lang in languages}
    fences = _FENCE_RE.findall(cleaned)
    for lang, body in reversed(fences):
        if lang.lower() in wanted:
            return body.strip()
    for lang, body in reversed(fences):
        if not lang:
            return body.strip()
    return cleaned


def run_python_sandbox(
    code: str,
    test_code: str,
    *,
    forbidden_modules: Sequence[str] = (),
    timeout_s: float = DEFAULT_SANDBOX_TIMEOUT_S,
) -> Tuple[bool, str]:
    """Execute candidate Python code and hidden assertions inside isolated ``python3 -I``."""
    candidate = str(code or "").strip()
    if not candidate:
        return False, "empty_code"
    harness = (
        "import json, sys\n"
        "try:\n"
        "    import resource\n"
        "    cpu_lim = max(1, int(json.loads(sys.argv[4])))\n"
        "    resource.setrlimit(resource.RLIMIT_CPU, (cpu_lim, cpu_lim))\n"
        "    resource.setrlimit(resource.RLIMIT_FSIZE, (1048576, 1048576))\n"
        "except Exception:\n"
        "    pass\n"
        "with open(sys.argv[1], 'r', encoding='utf-8') as _f:\n"
        "    _cand_src = _f.read()\n"
        "with open(sys.argv[2], 'r', encoding='utf-8') as _f:\n"
        "    _test_src = _f.read()\n"
        "_forbidden = json.loads(sys.argv[3])\n"
        "_ns = {'__name__': '__candidate__'}\n"
        "exec(compile(_cand_src, '<candidate>', 'exec'), _ns)\n"
        "for _mod in _forbidden:\n"
        "    if _mod in sys.modules:\n"
        "        raise AssertionError(f'forbidden module imported: {_mod}')\n"
        "exec(compile(_test_src, '<tests>', 'exec'), _ns)\n"
        "for _mod in _forbidden:\n"
        "    if _mod in sys.modules:\n"
        "        raise AssertionError(f'forbidden module imported: {_mod}')\n"
        f"print({SANDBOX_SENTINEL!r})\n"
    )
    minimal_env = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
        "PYTHONNOUSERSITE": "1",
    }
    cpu_budget = max(1, int(math.ceil(float(timeout_s))))
    with tempfile.TemporaryDirectory(prefix="fluxibri_bench_py_") as tmpdir:
        tmp = Path(tmpdir)
        runner_path = tmp / "runner.py"
        cand_path = tmp / "candidate.py"
        test_path = tmp / "tests.py"
        runner_path.write_text(harness, encoding="utf-8")
        cand_path.write_text(candidate + "\n", encoding="utf-8")
        test_path.write_text(str(test_code) + "\n", encoding="utf-8")
        try:
            proc = subprocess.run(
                [
                    sys.executable,
                    "-I",
                    str(runner_path),
                    str(cand_path),
                    str(test_path),
                    json.dumps(list(forbidden_modules)),
                    json.dumps(cpu_budget),
                ],
                cwd=tmpdir,
                env=minimal_env,
                stdin=subprocess.DEVNULL,
                capture_output=True,
                text=True,
                timeout=float(timeout_s),
            )
        except subprocess.TimeoutExpired:
            return False, f"sandbox_timeout ({timeout_s:.1f}s)"
        except OSError as error:
            return False, f"sandbox_os_error: {error}"

    stdout_lines = [line.strip() for line in (proc.stdout or "").splitlines() if line.strip()]
    if proc.returncode == 0 and stdout_lines and stdout_lines[-1] == SANDBOX_SENTINEL:
        return True, "passed"
    err_lines = [line.strip() for line in (proc.stderr or "").splitlines() if line.strip()]
    detail = err_lines[-1] if err_lines else f"exit_code={proc.returncode}"
    return False, f"sandbox_failed: {detail[:180]}"


def run_sqlite_sandbox(
    sql: str,
    setup_sql: str,
    expected_columns: Sequence[str],
    expected_rows: Sequence[Sequence[Any]],
    *,
    timeout_s: float = DEFAULT_SANDBOX_TIMEOUT_S,
) -> Tuple[bool, str]:
    """Execute one candidate SQL SELECT query against an isolated in-memory SQLite DB."""
    cleaned = str(sql or "").strip().rstrip(";").strip()
    if not cleaned:
        return False, "empty_sql"
    # Strip leading single-line SQL comments before inspecting statement verb.
    no_comments = re.sub(r"^\s*(?:--[^\n]*\n\s*)+", "", cleaned)
    if not re.match(r"^(?:SELECT|WITH)\b", no_comments, re.IGNORECASE):
        return False, "sql_must_be_select"
    if _SQL_FORBIDDEN_RE.search(no_comments):
        return False, "sql_forbidden_keyword"

    harness = (
        "import json, sqlite3, sys\n"
        "payload = json.loads(open(sys.argv[1], 'r', encoding='utf-8').read())\n"
        "conn = sqlite3.connect(':memory:')\n"
        "conn.executescript(payload['setup_sql'])\n"
        "cur = conn.execute(payload['sql'])\n"
        "cols = [d[0] for d in (cur.description or ())]\n"
        "rows = [list(r) for r in cur.fetchall()]\n"
        "if cols != payload['expected_columns']:\n"
        "    raise AssertionError(f'columns mismatch: {cols} != {payload[\"expected_columns\"]}')\n"
        "if rows != payload['expected_rows']:\n"
        "    raise AssertionError(f'rows mismatch: {rows} != {payload[\"expected_rows\"]}')\n"
        f"print({SANDBOX_SENTINEL!r})\n"
    )
    minimal_env = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
        "PYTHONNOUSERSITE": "1",
    }
    with tempfile.TemporaryDirectory(prefix="fluxibri_bench_sql_") as tmpdir:
        tmp = Path(tmpdir)
        runner_path = tmp / "sql_runner.py"
        spec_path = tmp / "spec.json"
        runner_path.write_text(harness, encoding="utf-8")
        spec_path.write_text(
            json.dumps(
                {
                    "sql": cleaned,
                    "setup_sql": setup_sql,
                    "expected_columns": list(expected_columns),
                    "expected_rows": [list(r) for r in expected_rows],
                }
            ),
            encoding="utf-8",
        )
        try:
            proc = subprocess.run(
                [sys.executable, "-I", str(runner_path), str(spec_path)],
                cwd=tmpdir,
                env=minimal_env,
                stdin=subprocess.DEVNULL,
                capture_output=True,
                text=True,
                timeout=float(timeout_s),
            )
        except subprocess.TimeoutExpired:
            return False, f"sandbox_timeout ({timeout_s:.1f}s)"
        except OSError as error:
            return False, f"sandbox_os_error: {error}"

    stdout_lines = [line.strip() for line in (proc.stdout or "").splitlines() if line.strip()]
    if proc.returncode == 0 and stdout_lines and stdout_lines[-1] == SANDBOX_SENTINEL:
        return True, "passed"
    err_lines = [line.strip() for line in (proc.stderr or "").splitlines() if line.strip()]
    detail = err_lines[-1] if err_lines else f"exit_code={proc.returncode}"
    return False, f"sql_failed: {detail[:180]}"


def _verify_tool_call(payload: Mapping[str, Any], spec: Mapping[str, Any]) -> Tuple[bool, str]:
    choices = payload.get("choices") if isinstance(payload, Mapping) else None
    choice = choices[0] if isinstance(choices, list) and choices and isinstance(choices[0], Mapping) else {}
    message = choice.get("message") if isinstance(choice.get("message"), Mapping) else {}
    calls = message.get("tool_calls")
    if not isinstance(calls, list) or len(calls) != 1:
        count = len(calls) if isinstance(calls, list) else 0
        return False, f"expected 1 tool_call, got {count}"
    fn = calls[0].get("function") if isinstance(calls[0], Mapping) else None
    if not isinstance(fn, Mapping):
        return False, "missing function payload in tool_call"
    expected_name = str(spec["expected_name"])
    got_name = str(fn.get("name") or "")
    if got_name != expected_name:
        return False, f"expected tool {expected_name!r}, got {got_name!r}"
    raw_args = fn.get("arguments")
    if isinstance(raw_args, dict):
        parsed_args = raw_args
    elif isinstance(raw_args, str):
        try:
            parsed_args = json.loads(raw_args)
        except ValueError as error:
            return False, f"invalid tool arguments JSON: {error}"
    else:
        return False, "tool arguments missing"
    if not isinstance(parsed_args, dict):
        return False, "tool arguments must decode to a JSON object"
    ok, reason = _values_equal_strict(parsed_args, spec["expected_arguments"])
    return (True, "passed") if ok else (False, reason)


def _walk_openui_nodes(node: Any) -> List[Any]:
    out = [node]
    if isinstance(node, (openui_mod.Stack, openui_mod.Card)):
        for child in node.children:
            out.extend(_walk_openui_nodes(child))
    elif isinstance(node, (openui_mod.MetricRow, openui_mod.BarChart, openui_mod.BadgeRow)):
        for item in node.items:
            out.extend(_walk_openui_nodes(item))
    return out


def _collect_openui_text(nodes: Sequence[Any]) -> str:
    chunks: List[str] = []
    for node in nodes:
        if isinstance(node, openui_mod.Card):
            chunks.append(node.title)
            if node.subtitle:
                chunks.append(node.subtitle)
        elif isinstance(node, openui_mod.Metric):
            chunks.extend(x for x in (node.label, node.value, node.delta) if x)
        elif isinstance(node, openui_mod.Table):
            chunks.extend(node.columns)
            for row in node.rows:
                chunks.extend(row)
        elif isinstance(node, openui_mod.Callout):
            chunks.extend((node.title, node.text))
        elif isinstance(node, openui_mod.BarChart):
            chunks.append(node.title)
        elif isinstance(node, openui_mod.Bar):
            chunks.extend(x for x in (node.label, str(node.value), node.unit) if x)
        elif isinstance(node, openui_mod.Badge):
            chunks.append(node.text)
        elif isinstance(node, openui_mod.ListNode):
            chunks.extend(node.items)
    return "\n".join(chunks)


def verify_openui_summary(text: str, spec: Mapping[str, Any]) -> Tuple[bool, str]:
    """Validate OpenUI-Lang Subset v1 executive summary via ``fluxibri.openui``."""
    cleaned = strip_think_tags(text)
    segments = openui_mod.split_openui_segments(cleaned)
    openui_blocks = [seg for seg in segments if seg.kind == "openui" and seg.closed]
    if not openui_blocks:
        return False, "missing_closed_openui_fence"

    parse_fn = getattr(openui_mod, "parse_openui", openui_mod.parse_openui_block)
    doc = None
    for seg in openui_blocks:
        candidate = parse_fn(seg.text, streaming=False)
        if candidate is not None and not candidate.partial:
            doc = candidate
            break
    if doc is None:
        return False, "openui_parse_failed"

    allowed_roots = set(spec.get("allowed_roots") or ("Stack", "Card"))
    root_name = type(doc.root).__name__
    if root_name not in allowed_roots:
        return False, f"unexpected root component {root_name!r}"

    nodes = _walk_openui_nodes(doc.root)
    metric_rows = [n for n in nodes if isinstance(n, openui_mod.MetricRow)]
    metric_count = sum(len(row.items) for row in metric_rows)
    min_metrics = int(spec.get("min_metrics") or 1)
    if not metric_rows or metric_count < min_metrics:
        return False, f"expected MetricRow with >= {min_metrics} Metrics, got {metric_count}"

    min_rows = int(spec.get("min_table_rows") or 1)
    min_cols = int(spec.get("min_table_cols") or 1)
    tables = [
        n for n in nodes
        if isinstance(n, openui_mod.Table)
        and len(n.rows) >= min_rows
        and len(n.columns) >= min_cols
    ]
    if not tables:
        return False, f"expected Table with >= {min_rows} rows and >= {min_cols} columns"

    callouts = [
        n for n in nodes
        if isinstance(n, openui_mod.Callout) and n.title.strip() and n.text.strip()
    ]
    min_callouts = int(spec.get("min_callouts") or 1)
    if len(callouts) < min_callouts:
        return False, f"expected >= {min_callouts} non-empty Callout(s), got {len(callouts)}"

    ast_text = _collect_openui_text(nodes)
    for pattern in spec.get("required_text_patterns") or ():
        if not re.search(str(pattern), ast_text, re.IGNORECASE):
            return False, f"missing required fact matching /{pattern}/"

    rendered = openui_mod.render_openui_terminal(doc, width=78, color=False)
    if not rendered.strip():
        return False, "openui_render_empty"
    return True, "passed"


def response_finish_reason(response_payload: Mapping[str, Any]) -> str:
    """Extract normalized ``choices[0].finish_reason`` from an OpenAI payload."""
    choices = response_payload.get("choices") if isinstance(response_payload, Mapping) else None
    if isinstance(choices, list) and choices and isinstance(choices[0], Mapping):
        return str(choices[0].get("finish_reason") or "").strip().lower()
    return ""


def is_response_truncated(
    response_payload: Mapping[str, Any],
    *,
    max_tokens: int = 0,
    completion_tokens: Optional[int] = None,
    finish_reason: Optional[str] = None,
) -> bool:
    """Return True when a completion hit ``max_tokens`` or ``finish_reason == 'length'``."""
    fr = (
        str(finish_reason).strip().lower()
        if finish_reason is not None
        else response_finish_reason(response_payload)
    )
    if fr == "length":
        return True
    comp = completion_tokens
    if comp is None and isinstance(response_payload, Mapping):
        usage = response_payload.get("usage")
        if isinstance(usage, Mapping):
            try:
                comp = int(usage.get("completion_tokens") or 0)
            except (TypeError, ValueError):
                comp = 0
    return bool(max_tokens > 0 and isinstance(comp, int) and comp >= max_tokens)


def verify_task(
    task: Mapping[str, Any],
    response_payload: Mapping[str, Any],
    *,
    streamed_text: str = "",
    sandbox_timeout_s: float = DEFAULT_SANDBOX_TIMEOUT_S,
    max_tokens: Optional[int] = None,
    completion_tokens: Optional[int] = None,
    finish_reason: Optional[str] = None,
) -> Tuple[bool, str]:
    """Deterministically verify one model response against the task's verifier."""
    spec = task.get("verifier")
    if not isinstance(spec, Mapping):
        return False, "missing_verifier_spec"
    vtype = str(spec.get("type") or "")
    text = (
        strip_think_tags(streamed_text)
        if streamed_text
        else extract_choice_text(response_payload, strip_think=True)
    )

    if vtype == "json_exact":
        ok, reason = _verify_json_exact(text, spec)
    elif vtype == "json_abstention":
        ok, reason = _verify_json_abstention(text, spec)
    elif vtype == "ifeval_constraints":
        ok, reason = _verify_ifeval_constraints(text, spec)
    elif vtype == "decimal_answer":
        ok, reason = _verify_decimal_answer(text, spec)
    elif vtype == "python_sandbox":
        code = extract_code_block(text, ("python", "py"))
        ok, reason = run_python_sandbox(
            code,
            str(spec.get("test_code") or ""),
            forbidden_modules=spec.get("forbidden_modules") or (),
            timeout_s=sandbox_timeout_s,
        )
    elif vtype == "sqlite_sandbox":
        sql = extract_code_block(text, ("sql", "sqlite"))
        ok, reason = run_sqlite_sandbox(
            sql,
            str(spec.get("setup_sql") or ""),
            spec.get("expected_columns") or (),
            spec.get("expected_rows") or (),
            timeout_s=sandbox_timeout_s,
        )
    elif vtype == "tool_call":
        ok, reason = _verify_tool_call(response_payload, spec)
    elif vtype == "openui_summary":
        ok, reason = verify_openui_summary(text, spec)
    else:
        return False, f"unknown_verifier_type:{vtype}"

    effective_max_tokens = (
        int(max_tokens) if max_tokens is not None else int(task.get("max_tokens") or 0)
    )
    truncated = is_response_truncated(
        response_payload,
        max_tokens=effective_max_tokens,
        completion_tokens=completion_tokens,
        finish_reason=finish_reason,
    )
    if not ok and truncated and TRUNCATED_DETAIL_SUFFIX not in reason:
        reason = f"{reason} {TRUNCATED_DETAIL_SUFFIX}"
    return ok, reason


# ---------------------------------------------------------------------------
# Powergate HTTP streaming client & telemetry collector
# ---------------------------------------------------------------------------


def apply_thinking_mode(payload: Dict[str, Any], thinking: str) -> Dict[str, Any]:
    """Apply ``default``, ``on``, or ``off`` thinking control to chat payload."""
    if thinking == "off":
        return suppress_thinking(payload, enabled=False)
    if thinking == "on":
        return suppress_thinking(payload, enabled=True)
    return payload


def fetch_power_snapshot(
    gate_url: str,
    *,
    timeout: float = 5.0,
    opener: Optional[Any] = None,
) -> Dict[str, Any]:
    """Read passive Powergate ``/power`` telemetry without waking workers."""
    snapshot: Dict[str, Any] = {
        "power_mode": "unknown",
        "power_source": "unknown",
        "surplus_w": None,
    }
    try:
        data = fetch_gate_json(gate_url, "/power", timeout=timeout, opener=opener)
    except (OSError, ValueError, urllib.error.URLError):
        return snapshot
    snapshot["power_mode"] = str(data.get("mode") or "unknown")
    snapshot["power_source"] = power_source(data)
    decision = data.get("decision") if isinstance(data.get("decision"), Mapping) else {}
    surplus = parse_surplus_header(decision.get("surplus_w"))
    if surplus is None:
        signals = data.get("signals") if isinstance(data.get("signals"), Mapping) else {}
        pv_w = parse_surplus_header(signals.get("pv_w"))
        load_w = parse_surplus_header(signals.get("load_w"))
        if pv_w is not None and load_w is not None:
            surplus = pv_w - load_w
    snapshot["surplus_w"] = surplus
    return snapshot


def _assemble_streamed_tool_calls(
    accum: Dict[int, Dict[str, Any]],
    delta_calls: Any,
) -> bool:
    """Merge OpenAI streaming ``delta.tool_calls`` fragments by index."""
    if not isinstance(delta_calls, list):
        return False
    saw_token = False
    for raw_item in delta_calls:
        if not isinstance(raw_item, Mapping):
            continue
        idx = int(raw_item.get("index") or 0)
        entry = accum.setdefault(
            idx,
            {"id": "", "type": "function", "function": {"name": "", "arguments": ""}},
        )
        if raw_item.get("id"):
            entry["id"] = str(raw_item["id"])
        if raw_item.get("type"):
            entry["type"] = str(raw_item["type"])
        fn = raw_item.get("function")
        if isinstance(fn, Mapping):
            if fn.get("name"):
                entry["function"]["name"] += str(fn["name"])
                saw_token = True
            if fn.get("arguments"):
                entry["function"]["arguments"] += str(fn["arguments"])
                saw_token = True
    return saw_token


def post_chat_streaming(
    chat_url: str,
    payload: Dict[str, Any],
    *,
    timeout: float,
    opener: Optional[Any] = None,
    monotonic: Callable[[], float] = time.monotonic,
) -> Dict[str, Any]:
    """Send one OpenAI chat completion through Powergate (SSE or buffered JSON)."""
    http = opener if opener is not None else local_opener()
    body_bytes = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(
        chat_url,
        data=body_bytes,
        method="POST",
        headers={"Content-Type": "application/json", "X-Job-Class": "interactive"},
    )
    started = monotonic()
    try:
        with http.open(req, timeout=timeout) as response:
            headers = {k.lower(): v for k, v in response.headers.items()}
            ctype = headers.get("content-type", "").lower()
            is_sse = bool(payload.get("stream")) and "text/event-stream" in ctype
            if not is_sse:
                raw = response.read()
                finished = monotonic()
                parsed = json.loads(raw.decode("utf-8", "replace") or "{}")
                usage = (
                    parsed.get("usage")
                    if isinstance(parsed, dict) and isinstance(parsed.get("usage"), dict)
                    else {}
                )
                comp_tokens = int(usage.get("completion_tokens") or 0)
                prompt_tokens = int(usage.get("prompt_tokens") or 0)
                parsed_dict = parsed if isinstance(parsed, dict) else {}
                return {
                    "ok": True,
                    "status": int(getattr(response, "status", 200)),
                    "headers": headers,
                    "payload": parsed_dict,
                    "streamed_text": "",
                    "elapsed_ms": max(0.1, (finished - started) * 1000.0),
                    "ttft_ms": None,
                    "completion_tokens": comp_tokens,
                    "prompt_tokens": prompt_tokens,
                    "finish_reason": response_finish_reason(parsed_dict),
                }

            content_chunks: List[str] = []
            tool_accum: Dict[int, Dict[str, Any]] = {}
            ttft_ms: Optional[float] = None
            comp_tokens = 0
            prompt_tokens = 0
            chunk_count = 0
            last_model = ""
            finish_reason = "stop"
            while True:
                line_bytes = response.readline()
                if not line_bytes:
                    break
                line = line_bytes.decode("utf-8", "replace").strip()
                if not line.startswith("data:"):
                    continue
                data_part = line[5:].strip()
                if data_part == "[DONE]":
                    break
                try:
                    event = json.loads(data_part)
                except ValueError:
                    continue
                if not isinstance(event, dict):
                    continue
                if event.get("model"):
                    last_model = str(event["model"])
                usage = event.get("usage")
                if isinstance(usage, dict):
                    if isinstance(usage.get("completion_tokens"), int):
                        comp_tokens = max(comp_tokens, int(usage["completion_tokens"]))
                    if isinstance(usage.get("prompt_tokens"), int):
                        prompt_tokens = max(prompt_tokens, int(usage["prompt_tokens"]))
                choices = event.get("choices")
                if isinstance(choices, list) and choices and isinstance(choices[0], dict):
                    ch0 = choices[0]
                    if ch0.get("finish_reason"):
                        finish_reason = str(ch0["finish_reason"])
                    delta = ch0.get("delta")
                    if isinstance(delta, dict):
                        emitted = False
                        piece = delta.get("content")
                        if piece:
                            content_chunks.append(str(piece))
                            emitted = True
                        reasoning = delta.get("reasoning_content")
                        if reasoning:
                            emitted = True
                        if _assemble_streamed_tool_calls(tool_accum, delta.get("tool_calls")):
                            emitted = True
                        if emitted:
                            if ttft_ms is None:
                                ttft_ms = max(0.1, (monotonic() - started) * 1000.0)
                            chunk_count += 1
            finished = monotonic()
            joined = "".join(content_chunks)
            if comp_tokens <= 0 and chunk_count > 0:
                comp_tokens = chunk_count
            message: Dict[str, Any] = {"role": "assistant", "content": joined}
            if tool_accum:
                message["tool_calls"] = [tool_accum[idx] for idx in sorted(tool_accum)]
            return {
                "ok": True,
                "status": int(getattr(response, "status", 200)),
                "headers": headers,
                "payload": {
                    "model": last_model,
                    "choices": [{"finish_reason": finish_reason, "message": message}],
                    "usage": {
                        "prompt_tokens": prompt_tokens,
                        "completion_tokens": comp_tokens,
                    },
                },
                "streamed_text": joined,
                "elapsed_ms": max(0.1, (finished - started) * 1000.0),
                "ttft_ms": ttft_ms,
                "completion_tokens": comp_tokens,
                "prompt_tokens": prompt_tokens,
                "finish_reason": finish_reason,
            }
    except urllib.error.HTTPError as error:
        finished = monotonic()
        headers = {k.lower(): v for k, v in (error.headers.items() if error.headers else ())}
        raw = error.read()
        try:
            body = json.loads(raw.decode("utf-8", "replace") or "{}")
        except ValueError:
            body = {}
        err_obj = (
            body.get("error")
            if isinstance(body, dict) and isinstance(body.get("error"), dict)
            else {}
        )
        err_type = str(
            err_obj.get("type") or headers.get("x-fluxibri-error-type") or f"http_{error.code}"
        )
        err_code = str(err_obj.get("code") or headers.get("x-fluxibri-error-code") or "")
        err_msg = str(err_obj.get("message") or f"HTTP {error.code}")
        retry_after = headers.get("retry-after") or err_obj.get("retry_after_s") or 0
        try:
            parsed_retry = float(retry_after)
            retry_s = parsed_retry if math.isfinite(parsed_retry) and parsed_retry > 0.0 else 0.0
        except (TypeError, ValueError):
            retry_s = 0.0
        return {
            "ok": False,
            "status": int(error.code),
            "headers": headers,
            "error_type": err_type,
            "error_code": err_code,
            "error_message": err_msg,
            "loading": bool(
                err_code == "model_loading"
                or err_type == "model_loading"
                or err_obj.get("loading") is True
            ),
            "retry_after_s": retry_s,
            "finish_reason": "",
            "elapsed_ms": max(0.1, (finished - started) * 1000.0),
        }
    except (OSError, ValueError, urllib.error.URLError, http.client.HTTPException) as error:
        finished = monotonic()
        return {
            "ok": False,
            "status": 0,
            "headers": {},
            "error_type": "transport",
            "error_code": "unreachable",
            "error_message": str(error),
            "loading": False,
            "retry_after_s": 0.0,
            "finish_reason": "",
            "elapsed_ms": max(0.1, (finished - started) * 1000.0),
        }


def _post_chat_with_loading_retry(
    chat_url: str,
    payload: Dict[str, Any],
    *,
    timeout: float,
    cold_start_budget_s: float,
    opener: Optional[Any] = None,
    monotonic: Callable[[], float] = time.monotonic,
    sleeper: Callable[[float], None] = time.sleep,
    on_retry: Optional[Callable[[float, int], None]] = None,
) -> Tuple[Dict[str, Any], int, float]:
    """POST chat request, honoring ``503 model_loading`` ``Retry-After`` up to budget.

    Returns ``(last_reply, loading_retries, total_wall_ms)``.
    """
    started = monotonic()
    budget_s = max(0.0, float(cold_start_budget_s))
    deadline = started + budget_s
    loading_retries = 0
    slept_s = 0.0
    reply: Dict[str, Any] = {}

    while True:
        reply = post_chat_streaming(
            chat_url,
            payload,
            timeout=timeout,
            opener=opener,
            monotonic=monotonic,
        )
        if reply["ok"]:
            break
        is_loading = (
            int(reply.get("status") or 0) == 503 and bool(reply.get("loading"))
        )
        if not is_loading:
            break
        now = monotonic()
        remaining = min(deadline - now, budget_s - slept_s)
        if remaining <= 0.0:
            break
        raw_retry = float(reply.get("retry_after_s") or 0.0)
        requested_wait = raw_retry if raw_retry > 0.0 else 5.0
        wait_s = min(requested_wait, remaining)
        if wait_s <= 0.0:
            break
        loading_retries += 1
        if on_retry is not None:
            on_retry(wait_s, loading_retries)
        sleeper(wait_s)
        slept_s += wait_s

    total_wall_ms = round(max(0.0, (monotonic() - started) * 1000.0), 1)
    return reply, loading_retries, total_wall_ms


# ---------------------------------------------------------------------------
# Per-route and full campaign execution
# ---------------------------------------------------------------------------


def _build_task_payload(task: Mapping[str, Any], route: str, thinking: str) -> Dict[str, Any]:
    payload: Dict[str, Any] = {
        "model": route,
        "messages": json.loads(json.dumps(task["messages"])),
        "temperature": 0,
        "max_tokens": int(task.get("max_tokens") or 512),
        "stream": True,
    }
    if task.get("tools"):
        payload["tools"] = json.loads(json.dumps(task["tools"]))
    if task.get("tool_choice") is not None:
        payload["tool_choice"] = json.loads(json.dumps(task["tool_choice"]))
    return apply_thinking_mode(payload, thinking)


def _empty_category_summary(categories: Sequence[str]) -> Tuple[Dict[str, Dict[str, Any]], Dict[str, Optional[float]]]:
    scores: Dict[str, Dict[str, Any]] = {}
    rates: Dict[str, Optional[float]] = {}
    for cat in CATEGORIES:
        if cat in categories:
            scores[cat] = {"passed": 0, "total": 0, "pass_rate": 0.0, "truncated": 0}
            rates[cat] = 0.0
        else:
            rates[cat] = None
    return scores, rates


def benchmark_route(
    route: str,
    tasks: Sequence[Mapping[str, Any]],
    *,
    chat_url: str,
    channel_info: Optional[Mapping[str, Any]],
    power_snapshot: Mapping[str, Any],
    thinking: str = "default",
    concurrency: int = 1,
    timeout: float = DEFAULT_TIMEOUT_S,
    sandbox_timeout_s: float = DEFAULT_SANDBOX_TIMEOUT_S,
    cold_start_budget_s: float = DEFAULT_COLD_START_BUDGET_S,
    opener: Optional[Any] = None,
    monotonic: Callable[[], float] = time.monotonic,
    sleeper: Callable[[float], None] = time.sleep,
    log: Optional[Callable[[str], None]] = None,
) -> Dict[str, Any]:
    """Run warmup + warm benchmark tasks for one route and collect full telemetry."""
    ch_prefix = route.partition(":")[0] if ":" in route else ""
    ch_meta = dict(channel_info) if isinstance(channel_info, Mapping) else {}
    raw_running = ch_meta.get("backend_running")
    warm_before: Optional[bool] = raw_running if isinstance(raw_running, bool) else None
    family = str(ch_meta.get("family") or "")
    accelerator = str(ch_meta.get("accelerator") or "")
    size_class = str(ch_meta.get("size_class") or "")
    context_window = int(ch_meta.get("context_window") or 0)
    draw_w = float(ch_meta.get("draw_w") or 0.0)
    power_mode = str(power_snapshot.get("power_mode") or "unknown")
    p_source = str(power_snapshot.get("power_source") or "unknown")
    surplus_w = parse_surplus_header(power_snapshot.get("surplus_w"))

    active_categories = sorted({str(t["category"]) for t in tasks}, key=CATEGORIES.index)

    # 1. Dedicated warmup probe so cold-start latency never contaminates warm percentiles.
    if log:
        log(f"[{route}] warming up (warm_before={warm_before}, thinking={thinking})...")
    warmup_payload = apply_thinking_mode(
        {
            "model": route,
            "messages": [{"role": "user", "content": "Reply with OK."}],
            "temperature": 0,
            "max_tokens": 8,
            "stream": False,
        },
        thinking,
    )
    def _log_warm_retry(wait_s: float, attempt: int) -> None:
        if log:
            log(
                f"[{route}] worker loading on demand; retrying in {wait_s:g}s "
                f"(attempt {attempt})..."
            )

    warm_reply, warm_loading_retries, warmup_elapsed_ms = _post_chat_with_loading_retry(
        chat_url,
        warmup_payload,
        timeout=timeout,
        cold_start_budget_s=cold_start_budget_s,
        opener=opener,
        monotonic=monotonic,
        sleeper=sleeper,
        on_retry=_log_warm_retry,
    )
    loading_seen = warm_loading_retries > 0
    warm_hdr = parse_warm_header((warm_reply.get("headers") or {}).get("x-fluxibri-warm"))
    if warm_before is None and warm_hdr is not None:
        warm_before = warm_hdr
    was_cold = bool(warm_before is False or warm_hdr is False or loading_seen)
    cold_start_ms = warmup_elapsed_ms if was_cold else 0.0

    hdr_surplus = parse_surplus_header((warm_reply.get("headers") or {}).get("x-power-surplus-w"))
    if hdr_surplus is not None:
        surplus_w = hdr_surplus

    if not warm_reply.get("ok"):
        err_code = warm_reply.get("error_code") or warm_reply.get("error_type") or "error"
        err_msg = f"{err_code}: {warm_reply.get('error_message') or err_code}"
        cat_scores, cat_rates = _empty_category_summary(active_categories)
        return {
            "route": route,
            "channel": str((warm_reply.get("headers") or {}).get("x-fluxibri-channel") or ch_prefix),
            "served_model": "",
            "family": family,
            "accelerator": accelerator,
            "size_class": size_class,
            "context_window": context_window,
            "thinking_mode": thinking,
            "concurrency": concurrency,
            "power_mode": power_mode,
            "power_source": p_source,
            "power_tag": short_power_tag(power_mode, p_source),
            "surplus_w": surplus_w,
            "warm_before": warm_before,
            "was_cold": was_cold,
            "cold_start_ms": cold_start_ms,
            "warmup_ms": warmup_elapsed_ms,
            "ttft_ms_p50": 0.0,
            "lat_p50_ms": 0.0,
            "lat_p95_ms": 0.0,
            "decode_tok_s": 0.0,
            "draw_w": draw_w,
            "est_wh_per_req": 0.0,
            "category_scores": cat_scores,
            "category_pass_rates": cat_rates,
            "passed": 0,
            "total": len(tasks),
            "pass_rate": 0.0,
            "lcb95": 0.0,
            "truncated": 0,
            "re_wakes": 0,
            "http_errors": 1,
            "status": "error",
            "error": err_msg,
            "tasks": [],
        }

    served_channel = str((warm_reply.get("headers") or {}).get("x-fluxibri-channel") or ch_prefix)
    served_model = str(
        (warm_reply.get("headers") or {}).get("x-power-model")
        or (warm_reply.get("payload") or {}).get("model")
        or ""
    )

    # 2. Execute warm benchmark tasks (sequentially or with bounded intra-route concurrency).
    def _run_one(task: Mapping[str, Any]) -> Dict[str, Any]:
        payload = _build_task_payload(task, route, thinking)
        task_id = str(task["id"])
        max_tokens = int(payload["max_tokens"])

        def _log_task_retry(wait_s: float, attempt: int) -> None:
            if log:
                log(
                    f"[{route}] {task_id}: worker re-waking (503 model_loading); "
                    f"retrying in {wait_s:g}s (attempt {attempt})..."
                )

        reply, loading_retries, _ = _post_chat_with_loading_retry(
            chat_url,
            payload,
            timeout=timeout,
            cold_start_budget_s=cold_start_budget_s,
            opener=opener,
            monotonic=monotonic,
            sleeper=sleeper,
            on_retry=_log_task_retry,
        )
        if not reply["ok"]:
            err_detail = str(reply.get("error_code") or reply.get("error_type") or "http_error")
            return {
                "id": task_id,
                "category": str(task["category"]),
                "language": str(task.get("language") or ""),
                "family": str(task.get("family") or ""),
                "ok": False,
                "http_error": True,
                "http_status": int(reply.get("status") or 0),
                "reason": err_detail,
                "detail": err_detail,
                "truncated": False,
                "finish_reason": "",
                "max_tokens": max_tokens,
                "re_woke": False,
                "loading_retries": loading_retries,
                "elapsed_ms": round(float(reply.get("elapsed_ms") or 0.0), 1),
                "ttft_ms": None,
                "completion_tokens": 0,
                "served_channel": str((reply.get("headers") or {}).get("x-fluxibri-channel") or ""),
                "served_model": "",
                "surplus_w": parse_surplus_header((reply.get("headers") or {}).get("x-power-surplus-w")),
            }

        finish_reason = str(reply.get("finish_reason") or response_finish_reason(reply["payload"]))
        comp_tokens = int(reply.get("completion_tokens") or 0)
        truncated = is_response_truncated(
            reply["payload"],
            max_tokens=max_tokens,
            completion_tokens=comp_tokens,
            finish_reason=finish_reason,
        )
        passed, detail = verify_task(
            task,
            reply["payload"],
            streamed_text=str(reply.get("streamed_text") or ""),
            sandbox_timeout_s=sandbox_timeout_s,
            max_tokens=max_tokens,
            completion_tokens=comp_tokens,
            finish_reason=finish_reason,
        )
        return {
            "id": task_id,
            "category": str(task["category"]),
            "language": str(task.get("language") or ""),
            "family": str(task.get("family") or ""),
            "ok": bool(passed),
            "http_error": False,
            "http_status": int(reply.get("status") or 200),
            "reason": detail,
            "detail": detail,
            "truncated": bool(truncated),
            "finish_reason": finish_reason,
            "max_tokens": max_tokens,
            "re_woke": loading_retries > 0,
            "loading_retries": loading_retries,
            "elapsed_ms": round(float(reply["elapsed_ms"]), 1),
            "ttft_ms": round(float(reply["ttft_ms"]), 1) if reply.get("ttft_ms") is not None else None,
            "completion_tokens": comp_tokens,
            "served_channel": str((reply.get("headers") or {}).get("x-fluxibri-channel") or ""),
            "served_model": str(
                (reply.get("headers") or {}).get("x-power-model")
                or (reply.get("payload") or {}).get("model")
                or ""
            ),
            "surplus_w": parse_surplus_header((reply.get("headers") or {}).get("x-power-surplus-w")),
        }

    if concurrency > 1:
        with ThreadPoolExecutor(max_workers=concurrency) as pool:
            task_rows = list(pool.map(_run_one, tasks))
    else:
        task_rows = []
        for idx, task in enumerate(tasks, 1):
            row = _run_one(task)
            task_rows.append(row)
            if log:
                verdict = "PASS" if row["ok"] else f"FAIL ({row['detail']})"
                log(f"[{route}] {idx}/{len(tasks)} {row['id']}: {verdict} ({row['elapsed_ms']} ms)")

    # 3. Aggregate metrics strictly over warm task executions.
    latencies_ms: List[float] = []
    ttfts_ms: List[float] = []
    tok_rates: List[float] = []
    http_errors = 0
    truncated_count = 0
    re_wakes = 0
    cat_passed: Dict[str, int] = {cat: 0 for cat in active_categories}
    cat_total: Dict[str, int] = {cat: 0 for cat in active_categories}
    cat_truncated: Dict[str, int] = {cat: 0 for cat in active_categories}

    for row in task_rows:
        cat = row["category"]
        cat_total[cat] = cat_total.get(cat, 0) + 1
        if row["ok"]:
            cat_passed[cat] = cat_passed.get(cat, 0) + 1
        if row.get("truncated"):
            truncated_count += 1
            cat_truncated[cat] = cat_truncated.get(cat, 0) + 1
        if row.get("re_woke"):
            re_wakes += 1
        if row["http_error"]:
            http_errors += 1
            continue
        if row["served_channel"]:
            served_channel = row["served_channel"]
        if row["served_model"]:
            served_model = row["served_model"]
        if row["surplus_w"] is not None:
            surplus_w = row["surplus_w"]
        elapsed = float(row["elapsed_ms"])
        latencies_ms.append(elapsed)
        ttft = row["ttft_ms"]
        if isinstance(ttft, (int, float)) and ttft > 0:
            ttfts_ms.append(float(ttft))
        comp_tok = int(row["completion_tokens"])
        if comp_tok >= 2 and elapsed > 0:
            decode_ms = (
                max(1.0, elapsed - float(ttft))
                if isinstance(ttft, (int, float)) and elapsed > float(ttft) + 1.0
                else elapsed
            )
            tok_rates.append(comp_tok / (decode_ms / 1000.0))

    total_tasks = len(task_rows)
    total_passed = sum(1 for r in task_rows if r["ok"])
    pass_rate = round(total_passed / total_tasks, 4) if total_tasks > 0 else 0.0
    lcb95 = round(wilson_lower(total_passed, total_tasks), 4)
    ttft_p50 = round(median(ttfts_ms), 1) if ttfts_ms else 0.0
    lat_p50 = round(median(latencies_ms), 1) if latencies_ms else 0.0
    lat_p95 = round(percentile(latencies_ms, 0.95), 1) if latencies_ms else 0.0
    decode_tok_s = round(median(tok_rates), 2) if tok_rates else 0.0
    est_wh_per_req = (
        round((draw_w * (lat_p50 / 1000.0)) / 3600.0, 6)
        if (draw_w > 0.0 and lat_p50 > 0.0)
        else 0.0
    )

    category_scores: Dict[str, Dict[str, Any]] = {}
    category_pass_rates: Dict[str, Optional[float]] = {}
    for cat in CATEGORIES:
        if cat in cat_total:
            c_tot = cat_total[cat]
            c_ok = cat_passed[cat]
            c_rate = round(c_ok / c_tot, 4) if c_tot > 0 else 0.0
            category_scores[cat] = {
                "passed": c_ok,
                "total": c_tot,
                "pass_rate": c_rate,
                "truncated": cat_truncated.get(cat, 0),
            }
            category_pass_rates[cat] = c_rate
        else:
            category_pass_rates[cat] = None

    compact_tasks = [
        {
            "id": r["id"],
            "category": r["category"],
            "language": r["language"],
            "family": r["family"],
            "ok": r["ok"],
            "reason": r["reason"],
            "detail": r["detail"],
            "truncated": bool(r["truncated"]),
            "finish_reason": r["finish_reason"],
            "max_tokens": r["max_tokens"],
            "loading_retries": r["loading_retries"],
            "elapsed_ms": r["elapsed_ms"],
            "ttft_ms": r["ttft_ms"],
            "completion_tokens": r["completion_tokens"],
            "http_status": r["http_status"],
        }
        for r in task_rows
    ]

    return {
        "route": route,
        "channel": served_channel,
        "served_model": served_model,
        "family": family,
        "accelerator": accelerator,
        "size_class": size_class,
        "context_window": context_window,
        "thinking_mode": thinking,
        "concurrency": concurrency,
        "power_mode": power_mode,
        "power_source": p_source,
        "power_tag": short_power_tag(power_mode, p_source),
        "surplus_w": surplus_w,
        "warm_before": warm_before,
        "was_cold": was_cold,
        "cold_start_ms": cold_start_ms,
        "warmup_ms": warmup_elapsed_ms,
        "ttft_ms_p50": ttft_p50,
        "lat_p50_ms": lat_p50,
        "lat_p95_ms": lat_p95,
        "decode_tok_s": decode_tok_s,
        "draw_w": draw_w,
        "est_wh_per_req": est_wh_per_req,
        "category_scores": category_scores,
        "category_pass_rates": category_pass_rates,
        "passed": total_passed,
        "total": total_tasks,
        "pass_rate": pass_rate,
        "lcb95": lcb95,
        "truncated": truncated_count,
        "re_wakes": re_wakes,
        "http_errors": http_errors,
        "status": "ok" if http_errors == 0 else "partial",
        "error": "",
        "tasks": compact_tasks,
    }


def run_campaign(
    *,
    gate_url: str,
    routes_arg: str = "all",
    categories: Sequence[str] = CATEGORIES,
    thinking: str = "default",
    concurrency: int = 1,
    timeout: float = DEFAULT_TIMEOUT_S,
    sandbox_timeout_s: float = DEFAULT_SANDBOX_TIMEOUT_S,
    cold_start_budget_s: float = DEFAULT_COLD_START_BUDGET_S,
    unload_local_between: bool = False,
    tasks_path: Path = DEFAULT_TASKS_PATH,
    opener: Optional[Any] = None,
    monotonic: Callable[[], float] = time.monotonic,
    sleeper: Callable[[float], None] = time.sleep,
    unload_fn: Callable[..., Dict[str, Any]] = unload_local_channel,
    log: Optional[Callable[[str], None]] = None,
) -> Dict[str, Any]:
    """Discover routes from Powergate and execute the full sequential benchmark campaign."""
    resolved_gate = normalize_gate_url(gate_url)
    chat_url = chat_url_for_gate(resolved_gate)
    http_opener = opener if opener is not None else local_opener()
    channels_payload = fetch_channels(resolved_gate, timeout=5.0, opener=http_opener)
    routes, channels_by_name = resolve_routes(routes_arg, channels_payload)
    if not routes:
        raise ValueError("No eligible text routes discovered from Powergate /channels")

    tasks = load_tasks(tasks_path, categories=categories)
    power_snapshot = fetch_power_snapshot(resolved_gate, timeout=5.0, opener=http_opener)

    # Track local workstation ports known to be warm so two large local models never coexist.
    warm_local_ports: set[int] = set()
    for ch in channels_by_name.values():
        port = local_unload_port(ch)
        if port is not None and ch.get("backend_running") is True:
            warm_local_ports.add(port)

    unload_events: List[Dict[str, Any]] = []
    results: List[Dict[str, Any]] = []

    for idx, route in enumerate(routes):
        ch_name = route.partition(":")[0] if ":" in route else ""
        ch_info = channels_by_name.get(ch_name)
        this_local_port = local_unload_port(ch_info)
        peer_busy_error = ""

        # Before waking a local workstation worker, unload any OTHER active local worker.
        if unload_local_between and this_local_port is not None:
            for other_port in sorted(warm_local_ports):
                if other_port == this_local_port:
                    continue
                if log:
                    log(f"[safety] unloading peer local worker on loopback port {other_port}...")
                res = unload_fn(other_port, gate_url=resolved_gate, opener=http_opener)
                unload_events.append({"port": other_port, "before_route": route, **res})
                if res.get("ok"):
                    warm_local_ports.discard(other_port)
                else:
                    peer_busy_error = str(
                        res.get("detail")
                        or f"local peer worker on port {other_port} refused unload"
                    )
                    break

        if peer_busy_error:
            active_cats = sorted({str(t["category"]) for t in tasks}, key=CATEGORIES.index)
            cat_scores, cat_rates = _empty_category_summary(active_cats)
            results.append(
                {
                    "route": route,
                    "channel": ch_name,
                    "served_model": "",
                    "family": str((ch_info or {}).get("family") or ""),
                    "accelerator": str((ch_info or {}).get("accelerator") or ""),
                    "size_class": str((ch_info or {}).get("size_class") or ""),
                    "context_window": int((ch_info or {}).get("context_window") or 0),
                    "thinking_mode": thinking,
                    "concurrency": concurrency,
                    "power_mode": power_snapshot["power_mode"],
                    "power_source": power_snapshot["power_source"],
                    "power_tag": short_power_tag(
                        power_snapshot["power_mode"], power_snapshot["power_source"]
                    ),
                    "surplus_w": power_snapshot["surplus_w"],
                    "warm_before": (ch_info or {}).get("backend_running"),
                    "was_cold": False,
                    "cold_start_ms": 0.0,
                    "warmup_ms": 0.0,
                    "ttft_ms_p50": 0.0,
                    "lat_p50_ms": 0.0,
                    "lat_p95_ms": 0.0,
                    "decode_tok_s": 0.0,
                    "draw_w": float((ch_info or {}).get("draw_w") or 0.0),
                    "est_wh_per_req": 0.0,
                    "category_scores": cat_scores,
                    "category_pass_rates": cat_rates,
                    "passed": 0,
                    "total": len(tasks),
                    "pass_rate": 0.0,
                    "lcb95": 0.0,
                    "truncated": 0,
                    "re_wakes": 0,
                    "http_errors": 1,
                    "status": "refused",
                    "error": peer_busy_error,
                    "tasks": [],
                }
            )
            continue

        # Update effective warm_before if this local port was unloaded earlier in the run.
        effective_info = dict(ch_info) if isinstance(ch_info, Mapping) else {}
        if this_local_port is not None and unload_local_between:
            effective_info["backend_running"] = this_local_port in warm_local_ports

        row = benchmark_route(
            route,
            tasks,
            chat_url=chat_url,
            channel_info=effective_info,
            power_snapshot=power_snapshot,
            thinking=thinking,
            concurrency=concurrency,
            timeout=timeout,
            sandbox_timeout_s=sandbox_timeout_s,
            cold_start_budget_s=cold_start_budget_s,
            opener=http_opener,
            monotonic=monotonic,
            sleeper=sleeper,
            log=log,
        )
        results.append(row)

        if this_local_port is not None:
            warm_local_ports.add(this_local_port)
            # After completing a local route, unload before switching to a different route/port.
            if unload_local_between and idx + 1 < len(routes):
                next_ch = routes[idx + 1].partition(":")[0] if ":" in routes[idx + 1] else ""
                next_port = local_unload_port(channels_by_name.get(next_ch))
                if next_port != this_local_port:
                    if log:
                        log(f"[safety] unloading local worker on loopback port {this_local_port}...")
                    res = unload_fn(this_local_port, gate_url=resolved_gate, opener=http_opener)
                    unload_events.append({"port": this_local_port, "after_route": route, **res})
                    if res.get("ok"):
                        warm_local_ports.discard(this_local_port)

    ranked = sorted(
        results,
        key=lambda r: (
            r.get("status") in ("error", "refused"),
            -float(r.get("pass_rate") or 0.0),
            -float(r.get("lcb95") or 0.0),
            float(r.get("lat_p50_ms") or float("inf")) or float("inf"),
            float(r.get("est_wh_per_req") or float("inf")),
            str(r.get("route") or ""),
        ),
    )

    return {
        "schema": SCHEMA,
        "kind": "fleet_benchmark_campaign",
        "generated_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "gate_url": resolved_gate,
        "thinking_mode": thinking,
        "concurrency": concurrency,
        "categories": list(categories),
        "task_count": len(tasks),
        "unload_local_between": bool(unload_local_between),
        "truncated": sum(int(r.get("truncated") or 0) for r in ranked),
        "re_wakes": sum(int(r.get("re_wakes") or 0) for r in ranked),
        "power": power_snapshot,
        "unload_events": unload_events,
        "routes": ranked,
    }


# ---------------------------------------------------------------------------
# Markdown leaderboard & community benchmark CLI command generator
# ---------------------------------------------------------------------------


def _fmt_pct(value: Optional[float]) -> str:
    if value is None:
        return "—"
    return f"{float(value) * 100.0:.1f}%"


def _fmt_ms(value: float) -> str:
    if value <= 0.0:
        return "—"
    return f"{value:,.0f} ms" if value >= 1000.0 else f"{value:.1f} ms"


def _fmt_hw(row: Mapping[str, Any]) -> str:
    parts = [
        str(row.get("family") or "-"),
        str(row.get("accelerator") or "-"),
        str(row.get("size_class") or "-"),
    ]
    ctx = int(row.get("context_window") or 0)
    parts.append(f"{ctx // 1024}k" if ctx >= 1024 and ctx % 1024 == 0 else (str(ctx) if ctx > 0 else "-"))
    return " / ".join(parts)


def render_markdown_report(report: Mapping[str, Any]) -> str:
    """Render a crisp Markdown leaderboard + per-category breakdown table."""
    power = report.get("power") if isinstance(report.get("power"), Mapping) else {}
    p_mode = str(power.get("power_mode") or "unknown")
    p_src = str(power.get("power_source") or "unknown")
    surplus = parse_surplus_header(power.get("surplus_w"))
    banner = format_power_banner(p_mode, p_src, surplus)
    routes = report.get("routes") if isinstance(report.get("routes"), list) else []
    categories = [str(c) for c in (report.get("categories") or CATEGORIES)]

    lines: List[str] = [
        "# Fleet Benchmark Campaign Report",
        "",
        f"- **Generated (UTC):** `{report.get('generated_at', '')}`",
        f"- **Powergate:** `{report.get('gate_url', '')}` · **Thinking:** `{report.get('thinking_mode', 'default')}` · "
        f"**Concurrency:** `{report.get('concurrency', 1)}` · **Tasks:** `{report.get('task_count', 0)}` "
        f"({', '.join(categories)}) · **Unload Local Between:** `{bool(report.get('unload_local_between'))}`",
        f"- **Power Status:** {banner}",
        "- **Warm vs. Cold Separation:** Warmup runs first (`Cold Start` reports cold-wake wall time only when "
        "`warm_before=false` or `model_loading` occurred). `TTFT p50`, `Lat p50/p95`, and `Decode tok/s` are **warm-only**.",
        "- **Energy Estimate Note:** `Est Wh/req` is estimated from declared channel `draw_w * lat_p50_s / 3600` "
        "(not wall-plug metered energy).",
        "",
        "## Leaderboard",
        "",
        "| # | Route | Channel | Served Model | HW (`family / accel / size / ctx`) | Warm Before | Cold Start | Score | LCB95 | TTFT p50 | Lat p50 / p95 | Decode | Draw / Est Wh/req | Power | Truncated | Re-wakes | Errors |",
        "|---:|---|---|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---:|---:|---:|",
    ]

    for rank, row in enumerate(routes, 1):
        warm_before = row.get("warm_before")
        warm_label = "warm" if warm_before is True else ("cold" if warm_before is False else "unknown")
        if row.get("was_cold") and float(row.get("cold_start_ms") or 0.0) > 0.0:
            cold_label = f"{_fmt_ms(float(row['cold_start_ms']))} (cold)"
        else:
            cold_label = "warm (n/a)"
        passed = int(row.get("passed") or 0)
        total = int(row.get("total") or 0)
        score_label = f"{passed}/{total} ({_fmt_pct(row.get('pass_rate'))})"
        lat_p50 = _fmt_ms(float(row.get("lat_p50_ms") or 0.0))
        lat_p95 = _fmt_ms(float(row.get("lat_p95_ms") or 0.0))
        decode = float(row.get("decode_tok_s") or 0.0)
        decode_label = f"{decode:.1f} tok/s" if decode > 0 else "—"
        draw_w = float(row.get("draw_w") or 0.0)
        est_wh = float(row.get("est_wh_per_req") or 0.0)
        energy_label = f"{draw_w:.0f} W / {est_wh:.4f}" if draw_w > 0 else "—"
        served = str(row.get("served_model") or "—")
        channel = str(row.get("channel") or "—")
        p_tag = str(row.get("power_tag") or short_power_tag(p_mode, p_src))
        trunc_count = int(row.get("truncated") or 0)
        rewake_count = int(row.get("re_wakes") or 0)
        err_count = int(row.get("http_errors") or 0)
        lines.append(
            f"| {rank} | `{row.get('route', '')}` | `{channel}` | `{served}` | {_fmt_hw(row)} | "
            f"{warm_label} | {cold_label} | **{score_label}** | {_fmt_pct(row.get('lcb95'))} | "
            f"{_fmt_ms(float(row.get('ttft_ms_p50') or 0.0))} | {lat_p50} / {lat_p95} | "
            f"{decode_label} | {energy_label} | {p_tag} | {trunc_count} | {rewake_count} | {err_count} |"
        )

    lines.extend(
        [
            "",
            "## Per-Category Breakdown",
            "",
            "| Route | Served Model | Logic | Math | Coding | Business | Overall | LCB95 |",
            "|---|---|---:|---:|---:|---:|---:|---:|",
        ]
    )

    for row in routes:
        cat_scores = row.get("category_scores") if isinstance(row.get("category_scores"), Mapping) else {}
        cells: List[str] = []
        for cat in CATEGORIES:
            info = cat_scores.get(cat)
            if isinstance(info, Mapping) and int(info.get("total") or 0) > 0:
                cells.append(f"{int(info['passed'])}/{int(info['total'])} ({_fmt_pct(info['pass_rate'])})")
            else:
                cells.append("—")
        passed = int(row.get("passed") or 0)
        total = int(row.get("total") or 0)
        lines.append(
            f"| `{row.get('route', '')}` | `{row.get('served_model') or '—'}` | "
            f"{cells[0]} | {cells[1]} | {cells[2]} | {cells[3]} | "
            f"**{passed}/{total} ({_fmt_pct(row.get('pass_rate'))})** | {_fmt_pct(row.get('lcb95'))} |"
        )

    lines.extend(
        [
            "",
            "## Methodology",
            "",
            "- Deterministic verifiers only (zero LLM-as-judge): exact JSON/constraint checkers, `Decimal` numeric checks, "
            "isolated `python3 -I` (5 s timeout) Python/SQLite sandboxes, strict OpenAI `tool_calls` schema verification, "
            "and Fluxibri `openui` AST validation.",
            "- Compact 28-task directional suite (14 EN + 14 DE); interpret narrow score gaps alongside `LCB95` "
            "(Wilson 95% lower confidence bound) and confirm promotions with larger community suites (`--community-cmd`).",
            "- `Truncated` counts trials hitting `max_tokens` (`finish_reason == \"length\"` or `completion_tokens >= max_tokens`); "
            "`Re-wakes` counts mid-run `503 model_loading` recoveries within `--cold-start-budget`.",
        ]
    )
    return "\n".join(lines) + "\n"


def render_community_commands(gate_url: str, routes: Sequence[str]) -> str:
    """Emit ready-to-run community benchmark CLI commands pointed at Powergate ``/v1``."""
    base = normalize_gate_url(gate_url)
    v1_url = f"{base}/v1"
    chat_url = f"{v1_url}/chat/completions"
    targets = list(routes) if routes else ["<channel:model>"]

    lines: List[str] = [
        "# Community Benchmark Commands (OpenAI-Compatible Powergate Endpoint)",
        f"# Target base URL: {v1_url}",
        "# Note: External harnesses (lm_eval, evalplus, bfcl) are NOT installed by Fluxibri.",
        "# Run sequentially on memory-constrained workstations so two local workers do not coexist.",
        "",
    ]
    for route in targets:
        q_route = shlex.quote(route)
        model_args = shlex.quote(
            f"model={route},base_url={chat_url},num_concurrent=1,max_retries=1,tokenized_requests=False"
        )
        lines.extend(
            [
                f"## Route: {route}",
                "",
                "# 1. EleutherAI lm-evaluation-harness (BBH, GSM8K, IFEval, MMLU-Pro)",
                f"OPENAI_API_KEY=local lm_eval --model local-chat-completions "
                f"--model_args {model_args} "
                f"--tasks gsm8k,ifeval,bbh_cot_fewshot "
                f"--apply_chat_template --limit 50 --output_path ./eval_out/lm_eval",
                "",
                "# 2. EvalPlus (HumanEval+ and MBPP+)",
                f"OPENAI_API_KEY=local evalplus.evaluate --model {q_route} "
                f"--dataset humaneval --backend openai --base-url {shlex.quote(v1_url)} --greedy",
                f"OPENAI_API_KEY=local evalplus.evaluate --model {q_route} "
                f"--dataset mbpp --backend openai --base-url {shlex.quote(v1_url)} --greedy",
                "",
                "# 3. Berkeley Function Calling Leaderboard (BFCL)",
                f"OPENAI_API_KEY=local OPENAI_BASE_URL={shlex.quote(v1_url)} "
                f"bfcl generate --model {q_route} --test-category simple,multiple,parallel --num-threads 1",
                "",
            ]
        )
    return "\n".join(lines)


# ---------------------------------------------------------------------------
# CLI entry point
# ---------------------------------------------------------------------------


def build_arg_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument(
        "--gate",
        default=None,
        help="Powergate base URL (default: configured Powergate)",
    )
    parser.add_argument(
        "--routes",
        default="all",
        help="Comma-separated routes/channels or 'all' (discovered live from GET /channels)",
    )
    parser.add_argument(
        "--categories",
        default=",".join(CATEGORIES),
        help="Comma-separated subset of: logic,math,coding,business",
    )
    parser.add_argument(
        "--thinking",
        choices=THINKING_MODES,
        default="default",
        help="Thinking control sent in chat payloads (default|on|off)",
    )
    parser.add_argument(
        "--concurrency",
        type=int,
        default=1,
        help="Concurrent warm tasks within a single route (routes still run sequentially)",
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=DEFAULT_TIMEOUT_S,
        help="Per-request HTTP timeout in seconds",
    )
    parser.add_argument(
        "--sandbox-timeout",
        type=float,
        default=DEFAULT_SANDBOX_TIMEOUT_S,
        help="Strict isolated subprocess timeout in seconds for coding tasks (default: 5.0)",
    )
    parser.add_argument(
        "--cold-start-budget",
        type=float,
        default=DEFAULT_COLD_START_BUDGET_S,
        help="Maximum seconds to wait for 503 model_loading during warmup or mid-run re-wake",
    )
    parser.add_argument(
        "--unload-local-between",
        action="store_true",
        help="Unload local workstation workers via loopback POST /_fluxibri/unload between routes",
    )
    parser.add_argument(
        "--tasks-file",
        type=Path,
        default=DEFAULT_TASKS_PATH,
        help="Path to benchmark tasks JSON fixture",
    )
    parser.add_argument(
        "--output",
        type=Path,
        default=None,
        help="Write full JSON campaign report to this path",
    )
    parser.add_argument(
        "--markdown",
        type=Path,
        default=None,
        help="Write Markdown leaderboard report to this path",
    )
    parser.add_argument(
        "--community-cmd",
        action="store_true",
        help="Print ready-to-run lm_eval / evalplus / bfcl commands for Powergate /v1 and exit",
    )
    parser.add_argument(
        "--quiet",
        action="store_true",
        help="Suppress per-task progress messages on stderr",
    )
    return parser


def main(argv: Optional[Sequence[str]] = None) -> int:
    parser = build_arg_parser()
    args = parser.parse_args(argv)

    if args.concurrency < 1:
        parser.error("--concurrency must be >= 1")
    if args.timeout <= 0 or args.sandbox_timeout <= 0 or args.cold_start_budget <= 0:
        parser.error("--timeout, --sandbox-timeout, and --cold-start-budget must be > 0")

    raw_gate = args.gate
    if not raw_gate:
        try:
            raw_gate = default_gate_url()
        except OSError:
            raw_gate = DEFAULT_GATE_URL
    try:
        resolved_gate = normalize_gate_url(raw_gate)
    except ValueError as error:
        print(f"bench_campaign: invalid --gate URL: {error}", file=sys.stderr)
        return 2

    if args.community_cmd:
        routes: List[str] = []
        try:
            inventory = fetch_channels(resolved_gate, timeout=5.0, opener=local_opener())
            routes, _ = resolve_routes(args.routes, inventory)
        except (OSError, ValueError, urllib.error.URLError):
            if str(args.routes).strip().lower() != "all":
                routes = [r.strip() for r in str(args.routes).split(",") if r.strip()]
        print(render_community_commands(resolved_gate, routes), end="")
        return 0

    try:
        categories = parse_categories(args.categories)
    except ValueError as error:
        print(f"bench_campaign: {error}", file=sys.stderr)
        return 2

    def _log(msg: str) -> None:
        if not args.quiet:
            print(msg, file=sys.stderr, flush=True)

    try:
        report = run_campaign(
            gate_url=resolved_gate,
            routes_arg=args.routes,
            categories=categories,
            thinking=args.thinking,
            concurrency=args.concurrency,
            timeout=args.timeout,
            sandbox_timeout_s=args.sandbox_timeout,
            cold_start_budget_s=args.cold_start_budget,
            unload_local_between=args.unload_local_between,
            tasks_path=args.tasks_file,
            log=_log,
        )
    except (OSError, ValueError, urllib.error.URLError) as error:
        print(f"bench_campaign: {error}", file=sys.stderr)
        return 2
    except KeyboardInterrupt:
        return 130

    markdown = render_markdown_report(report)
    if args.output is not None:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(
            json.dumps(report, ensure_ascii=False, indent=2) + "\n",
            encoding="utf-8",
        )
    if args.markdown is not None:
        args.markdown.parent.mkdir(parents=True, exist_ok=True)
        args.markdown.write_text(markdown, encoding="utf-8")

    print(markdown, end="")
    any_ok = any(row.get("status") in ("ok", "partial") for row in report.get("routes") or ())
    return 0 if any_ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
