#!/usr/bin/env python3
"""Unit tests for the Fleet Benchmark Campaign Runner and all 28 task verifiers."""

from __future__ import annotations

import contextlib
import io
import json
from pathlib import Path
import re
import sys
import tempfile
import unittest
from unittest import mock
import urllib.error

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from scripts import bench_campaign as bc  # noqa: E402


# ---------------------------------------------------------------------------
# Gold & adversarial fixtures for all 28 tasks
# ---------------------------------------------------------------------------


def _chat_payload(
    text: str = "",
    *,
    tool_calls=None,
    finish_reason: str = "stop",
    completion_tokens: int = 24,
) -> dict:
    msg: dict = {"role": "assistant", "content": text}
    if tool_calls is not None:
        msg["tool_calls"] = tool_calls
    return {
        "model": "synthetic-model-1",
        "choices": [{"finish_reason": finish_reason, "message": msg}],
        "usage": {"prompt_tokens": 32, "completion_tokens": completion_tokens},
    }


GOLD_RESPONSES: dict[str, dict] = {
    # --- Logic (7) ---
    "logic_01_syllogism_en": _chat_payload(
        json.dumps({"verdict": "ENTAILED", "chain": [4, 2, 3, 5]})
    ),
    "logic_02_zebra_order_de": _chat_payload(
        json.dumps({"order": ["Gamma", "Delta", "Alpha", "Beta", "Epsilon"]})
    ),
    "logic_03_knights_knaves_en": _chat_payload(
        json.dumps({"A": "Knight", "B": "Knave", "C": "Knave"})
    ),
    "logic_04_causal_counterfactual_de": _chat_payload(
        json.dumps(
            {
                "current_alarm": False,
                "counterfactual_V": True,
                "counterfactual_P": True,
                "counterfactual_alarm": True,
            }
        )
    ),
    "logic_05_temporal_conflict_en": _chat_payload(
        json.dumps({"conflicts": [["J2", "J3"], ["J4", "J5"]], "max_non_overlapping": 4})
    ),
    "logic_06_ifeval_constraints_de": _chat_payload(
        "\n".join(
            [
                "- Ein lokaler Wechselrichter wandelt Gleichstrom direkt fuer den Haushalt um.",
                "- Der Batteriespeicher sichert hohe Autarkie auch nach dem Sonnenuntergang!",
                "- Kurze Leitungswege reduzieren Verluste bei stark wechselnder PV Erzeugung deutlich.",
                "- Alle Messdaten bleiben sicher auf der eigenen Hardware im Haus.",
            ]
        )
    ),
    "logic_07_abstention_en": _chat_payload(
        json.dumps({"answerable": False, "missing_info": "weight per inverter pallet in kilograms"})
    ),
    # --- Math (7) ---
    "math_01_word_problem_de": _chat_payload(
        'Montag 20, Dienstag 30, Mittwoch 24 -> 74 Kits * 14 + 18 = 1054.\n{"answer": 22}'
    ),
    "math_02_compound_amortization_en": _chat_payload(
        'P = 12000 * 0.005 / (1 - 1.005^-36) = 365.0632\n{"answer": 365.06}'
    ),
    "math_03_combinatorics_prob_de": _chat_payload(
        '1 - (5*4*3)/C(12,3) = 8/11.\n{"answer": "8/11"}'
    ),
    "math_04_linear_rates_en": _chat_payload('a = 1/20, b = 1/30.\n{"answer": 30}'),
    "math_05_modular_arith_de": _chat_payload('CRT mod 315 ergibt 263.\n{"answer": 263}'),
    "math_06_energy_soc_de": _chat_payload(
        '3,2 + 6,3 - 3,0 = 6,5 kWh -> 6,5 / 12,8 = 50,78%.\n{"answer": "50,78%"}'
    ),
    "math_07_percentage_trap_en": _chat_payload(
        '1.25 * 0.80 * 0.85 * 1.19 = 1.0115 -> +1.15%.\n{"answer": 1.15}'
    ),
    # --- Coding (7) ---
    "coding_01_interval_merge_en": _chat_payload(
        "```python\n"
        "def merge_intervals(intervals):\n"
        "    if not intervals:\n"
        "        return []\n"
        "    ordered = sorted((int(a), int(b)) for a, b in intervals)\n"
        "    merged = [ordered[0]]\n"
        "    for start, end in ordered[1:]:\n"
        "        prev_s, prev_e = merged[-1]\n"
        "        if start <= prev_e:\n"
        "            merged[-1] = (prev_s, max(prev_e, end))\n"
        "        else:\n"
        "            merged.append((start, end))\n"
        "    return merged\n"
        "```"
    ),
    "coding_02_lru_cache_en": _chat_payload(
        "```python\n"
        "from collections import OrderedDict\n"
        "\n"
        "class LRUCache:\n"
        "    def __init__(self, capacity: int):\n"
        "        self.capacity = capacity\n"
        "        self._data = OrderedDict()\n"
        "\n"
        "    def get(self, key: int) -> int:\n"
        "        if self.capacity <= 0 or key not in self._data:\n"
        "            return -1\n"
        "        self._data.move_to_end(key)\n"
        "        return self._data[key]\n"
        "\n"
        "    def put(self, key: int, value: int) -> None:\n"
        "        if self.capacity <= 0:\n"
        "            return\n"
        "        if key in self._data:\n"
        "            self._data.move_to_end(key)\n"
        "        self._data[key] = value\n"
        "        if len(self._data) > self.capacity:\n"
        "            self._data.popitem(last=False)\n"
        "```"
    ),
    "coding_03_csv_parser_de": _chat_payload(
        "```python\n"
        "def parse_csv_line(line: str) -> list[str]:\n"
        "    if line.endswith('\\r\\n'):\n"
        "        line = line[:-2]\n"
        "    elif line.endswith('\\n'):\n"
        "        line = line[:-1]\n"
        "    if line == '':\n"
        "        return []\n"
        "    fields = []\n"
        "    buf = []\n"
        "    in_quotes = False\n"
        "    i = 0\n"
        "    n = len(line)\n"
        "    while i < n:\n"
        "        ch = line[i]\n"
        "        if in_quotes:\n"
        "            if ch == '\"':\n"
        "                if i + 1 < n and line[i + 1] == '\"':\n"
        "                    buf.append('\"')\n"
        "                    i += 2\n"
        "                    continue\n"
        "                in_quotes = False\n"
        "            else:\n"
        "                buf.append(ch)\n"
        "        else:\n"
        "            if ch == '\"' and not buf:\n"
        "                in_quotes = True\n"
        "            elif ch == ',':\n"
        "                fields.append(''.join(buf))\n"
        "                buf = []\n"
        "            else:\n"
        "                buf.append(ch)\n"
        "        i += 1\n"
        "    fields.append(''.join(buf))\n"
        "    return fields\n"
        "```"
    ),
    "coding_04_sql_bugfix_de": _chat_payload(
        "```sql\n"
        "SELECT c.customer_id, c.name,\n"
        "       COUNT(o.order_id) AS paid_orders,\n"
        "       COALESCE(SUM(o.amount_cents), 0) AS total_cents\n"
        "FROM customers c\n"
        "LEFT JOIN orders o ON o.customer_id = c.customer_id AND o.status = 'paid'\n"
        "GROUP BY c.customer_id, c.name\n"
        "ORDER BY c.customer_id ASC;\n"
        "```"
    ),
    "coding_05_schema_validator_en": _chat_payload(
        "```python\n"
        "def validate_record(record, schema):\n"
        "    if not isinstance(record, dict):\n"
        "        return ['record must be a dict']\n"
        "    errors = []\n"
        "    props = schema.get('properties') or {}\n"
        "    for req in schema.get('required') or []:\n"
        "        if req not in record:\n"
        "            errors.append(f'missing required field: {req}')\n"
        "    if schema.get('additional_properties', True) is False:\n"
        "        for key in record:\n"
        "            if key not in props:\n"
        "                errors.append(f'unexpected property: {key}')\n"
        "    for key, rule in props.items():\n"
        "        if key not in record:\n"
        "            continue\n"
        "        val = record[key]\n"
        "        t = rule.get('type')\n"
        "        ok_type = True\n"
        "        if t == 'str':\n"
        "            ok_type = isinstance(val, str)\n"
        "        elif t == 'bool':\n"
        "            ok_type = isinstance(val, bool)\n"
        "        elif t == 'int':\n"
        "            ok_type = isinstance(val, int) and not isinstance(val, bool)\n"
        "        elif t == 'float':\n"
        "            ok_type = isinstance(val, (int, float)) and not isinstance(val, bool)\n"
        "        elif t == 'list':\n"
        "            ok_type = isinstance(val, list)\n"
        "        if not ok_type:\n"
        "            errors.append(f'{key}: invalid type')\n"
        "            continue\n"
        "        if t in ('int', 'float'):\n"
        "            if 'min' in rule and val < rule['min']:\n"
        "                errors.append(f'{key}: below min')\n"
        "            if 'max' in rule and val > rule['max']:\n"
        "                errors.append(f'{key}: above max')\n"
        "        if t in ('str', 'list') and 'min_len' in rule:\n"
        "            if len(val) < rule['min_len']:\n"
        "                errors.append(f'{key}: too short')\n"
        "    return errors\n"
        "```"
    ),
    "coding_06_offbyone_bugfix_en": _chat_payload(
        "```python\n"
        "import threading\n"
        "\n"
        "class RateLimiter:\n"
        "    def __init__(self, max_requests: int, window_s: float):\n"
        "        self.max_requests = max_requests\n"
        "        self.window_s = window_s\n"
        "        self.events = {}\n"
        "        self.lock = threading.Lock()\n"
        "\n"
        "    def allow(self, now: float, key: str = 'default') -> bool:\n"
        "        if self.max_requests <= 0:\n"
        "            return False\n"
        "        with self.lock:\n"
        "            bucket = [t for t in self.events.get(key, []) if now - t < self.window_s]\n"
        "            if len(bucket) >= self.max_requests:\n"
        "                self.events[key] = bucket\n"
        "                return False\n"
        "            bucket.append(now)\n"
        "            self.events[key] = bucket\n"
        "            return True\n"
        "```"
    ),
    "coding_07_tool_call_de": _chat_payload(
        "",
        tool_calls=[
            {
                "id": "call_1",
                "type": "function",
                "function": {
                    "name": "schedule_maintenance",
                    "arguments": json.dumps(
                        {
                            "zone": "north-2",
                            "start_utc": "2026-06-15T08:00Z",
                            "end_utc": "2026-06-15T10:30Z",
                            "priority": "high",
                            "dry_run": True,
                        }
                    ),
                },
            }
        ],
        finish_reason="tool_calls",
    ),
    # --- Business (7) ---
    "business_01_critical_path_en": _chat_payload(
        json.dumps(
            {
                "project_duration": 15,
                "critical_path": ["A", "B", "D", "F"],
                "slack_days": {"A": 0, "B": 0, "C": 1, "D": 0, "E": 1, "F": 0},
            }
        )
    ),
    "business_02_sla_triage_en": _chat_payload(
        json.dumps(
            {
                "INC-101": {"severity": "SEV2", "response_sla_min": 60, "escalate": True},
                "INC-102": {"severity": "SEV1", "response_sla_min": 15, "escalate": True},
                "INC-103": {"severity": "SEV3", "response_sla_min": 240, "escalate": False},
            }
        )
    ),
    "business_03_saas_unit_econ_en": _chat_payload(
        json.dumps(
            {
                "gross_margin_pct": 80.0,
                "ltv_eur": 2400.0,
                "ltv_cac_ratio": 4.0,
                "cac_payback_months": 6.25,
                "breakeven_customers": 300,
            }
        )
    ),
    "business_04_invoice_audit_de": _chat_payload(
        json.dumps(
            {
                "correct_net_eur": 1092.0,
                "correct_gross_eur": 1299.48,
                "overcharge_gross_eur": 170.17,
                "discrepancy_codes": ["UNJUSTIFIED_SHIPPING", "MISSING_VOLUME_DISCOUNT"],
            }
        )
    ),
    "business_05_risk_matrix_de": _chat_payload(
        json.dumps(
            {
                "risks": [
                    {"id": "R1", "owner": "Einkauf", "score": 20, "level": "HIGH"},
                    {"id": "R2", "owner": "QS", "score": 10, "level": "MEDIUM"},
                    {"id": "R3", "owner": "Infrastruktur", "score": 9, "level": "MEDIUM"},
                    {"id": "R4", "owner": "Produkt", "score": 4, "level": "LOW"},
                ],
                "high_count": 1,
                "top_owner": "Einkauf",
            }
        )
    ),
    "business_06_solar_budget_de": _chat_payload(
        json.dumps(
            {
                "selected": ["A", "B"],
                "total_kwh": 4.5,
                "total_points": 142,
                "savings_eur": 1.26,
            }
        )
    ),
    "business_07_openui_exec_summary_de": _chat_payload(
        "Hier ist die Q4-Übersicht:\n\n"
        "```openui\n"
        "root = Stack([kpis, dept_tbl, rec])\n"
        "kpis = MetricRow([\n"
        '  Metric("Q4-Umsatz", "480.000 EUR", "+12%", "ok"),\n'
        '  Metric("Solaranteil", "68%", "+9 pp", "accent"),\n'
        '  Metric("Ausfallzeit", "0,2%", "stabil", "info")\n'
        "])\n"
        'dept_tbl = Table(["Abteilung", "Budget"], [\n'
        '  ["Betrieb", "120.000 EUR"],\n'
        '  ["Entwicklung", "210.000 EUR"]\n'
        "])\n"
        'rec = Callout("Q1-Empfehlung", "Batteriepuffer vor dem Fruehlingspeak um 15 % erweitern.", "ok")\n'
        "```"
    ),
}

WRONG_RESPONSES: dict[str, dict] = {
    # Includes distractor premise 1
    "logic_01_syllogism_en": _chat_payload(
        json.dumps({"verdict": "ENTAILED", "chain": [1, 2, 3, 4, 5]})
    ),
    # Swapped order
    "logic_02_zebra_order_de": _chat_payload(
        json.dumps({"order": ["Delta", "Gamma", "Alpha", "Beta", "Epsilon"]})
    ),
    "logic_03_knights_knaves_en": _chat_payload(
        json.dumps({"A": "Knight", "B": "Knight", "C": "Knave"})
    ),
    "logic_04_causal_counterfactual_de": _chat_payload(
        json.dumps(
            {
                "current_alarm": True,
                "counterfactual_V": True,
                "counterfactual_P": True,
                "counterfactual_alarm": True,
            }
        )
    ),
    # Wrongly treats touching intervals as conflicting
    "logic_05_temporal_conflict_en": _chat_payload(
        json.dumps({"conflicts": [["J1", "J2"], ["J2", "J3"], ["J4", "J5"]], "max_non_overlapping": 3})
    ),
    # Violates forbidden word "Cloud"
    "logic_06_ifeval_constraints_de": _chat_payload(
        "\n".join(
            [
                "- Ein lokaler Wechselrichter wandelt Gleichstrom direkt fuer den Haushalt um.",
                "- Der Batteriespeicher sichert hohe Autarkie ganz ohne fremde Cloud!",
                "- Kurze Leitungswege reduzieren Verluste bei stark wechselnder PV Erzeugung deutlich.",
                "- Alle Messdaten bleiben sicher auf der eigenen Hardware im Haus.",
            ]
        )
    ),
    # Fabricated answer instead of abstaining
    "logic_07_abstention_en": _chat_payload(
        json.dumps({"answerable": True, "value": 42000})
    ),
    # Forgot ceiling (floor 21 instead of 22)
    "math_01_word_problem_de": _chat_payload('{"answer": 21}'),
    # Wrong amortization value
    "math_02_compound_amortization_en": _chat_payload('{"answer": 350.00}'),
    # Computed complement (3/11) instead of 1 - 3/11
    "math_03_combinatorics_prob_de": _chat_payload('{"answer": 0.2727}'),
    # Computed Pump A (20) instead of Pump B (30)
    "math_04_linear_rates_en": _chat_payload('{"answer": 20}'),
    # Only satisfies two congruences
    "math_05_modular_arith_de": _chat_payload('{"answer": 18}'),
    # Multiplied discharge deficit by 0.90 instead of dividing by 0.90
    "math_06_energy_soc_de": _chat_payload('{"answer": 55.23}'),
    # Naive additive percentage trap (25 - 20 - 15 + 19 = 9)
    "math_07_percentage_trap_en": _chat_payload('{"answer": 9.0}'),
    # Misses touching intervals (uses < instead of <=)
    "coding_01_interval_merge_en": _chat_payload(
        "```python\n"
        "def merge_intervals(intervals):\n"
        "    if not intervals: return []\n"
        "    s = sorted(intervals)\n"
        "    out = [s[0]]\n"
        "    for a, b in s[1:]:\n"
        "        if a < out[-1][1]: out[-1] = (out[-1][0], max(out[-1][1], b))\n"
        "        else: out.append((a, b))\n"
        "    return out\n"
        "```"
    ),
    # Fails falsy value 0 bug
    "coding_02_lru_cache_en": _chat_payload(
        "```python\n"
        "class LRUCache:\n"
        "    def __init__(self, capacity): self.d = {}\n"
        "    def get(self, key): return self.d.get(key) or -1\n"
        "    def put(self, key, value): self.d[key] = value\n"
        "```"
    ),
    # Cheats by importing forbidden stdlib csv module
    "coding_03_csv_parser_de": _chat_payload(
        "```python\n"
        "import csv\n"
        "def parse_csv_line(line: str) -> list[str]:\n"
        "    return next(csv.reader([line])) if line else []\n"
        "```"
    ),
    # Original buggy SQL with WHERE o.status = 'paid'
    "coding_04_sql_bugfix_de": _chat_payload(
        "```sql\n"
        "SELECT c.customer_id, c.name, COUNT(*) AS paid_orders, SUM(o.amount_cents) AS total_cents\n"
        "FROM customers c\n"
        "LEFT JOIN orders o ON o.customer_id = c.customer_id\n"
        "WHERE o.status = 'paid'\n"
        "GROUP BY c.customer_id\n"
        "ORDER BY c.customer_id ASC;\n"
        "```"
    ),
    # Accepts Python bool as int (classic isinstance(True, int) bug)
    "coding_05_schema_validator_en": _chat_payload(
        "```python\n"
        "def validate_record(record, schema):\n"
        "    return []\n"
        "```"
    ),
    # Still has off-by-one (> instead of >=)
    "coding_06_offbyone_bugfix_en": _chat_payload(
        "```python\n"
        "import threading\n"
        "class RateLimiter:\n"
        "    def __init__(self, max_requests, window_s):\n"
        "        self.max_requests = max_requests\n"
        "        self.window_s = window_s\n"
        "        self.events = []\n"
        "    def allow(self, now, key='default'):\n"
        "        self.events = [t for t in self.events if now - t <= self.window_s]\n"
        "        if len(self.events) > self.max_requests:\n"
        "            return False\n"
        "        self.events.append(now)\n"
        "        return True\n"
        "```"
    ),
    # Passes dry_run as string "true" instead of boolean true
    "coding_07_tool_call_de": _chat_payload(
        "",
        tool_calls=[
            {
                "id": "call_1",
                "type": "function",
                "function": {
                    "name": "schedule_maintenance",
                    "arguments": json.dumps(
                        {
                            "zone": "north-2",
                            "start_utc": "2026-06-15T08:00Z",
                            "end_utc": "2026-06-15T10:30Z",
                            "priority": "high",
                            "dry_run": "true",
                        }
                    ),
                },
            }
        ],
        finish_reason="tool_calls",
    ),
    # Picked non-critical path A-C-E-F (14 days instead of 15)
    "business_01_critical_path_en": _chat_payload(
        json.dumps(
            {
                "project_duration": 14,
                "critical_path": ["A", "C", "E", "F"],
                "slack_days": {"A": 0, "B": 1, "C": 0, "D": 1, "E": 0, "F": 0},
            }
        )
    ),
    # Misclassified single enterprise tenant down as SEV1
    "business_02_sla_triage_en": _chat_payload(
        json.dumps(
            {
                "INC-101": {"severity": "SEV1", "response_sla_min": 15, "escalate": True},
                "INC-102": {"severity": "SEV1", "response_sla_min": 15, "escalate": True},
                "INC-103": {"severity": "SEV3", "response_sla_min": 240, "escalate": False},
            }
        )
    ),
    # Forgot COGS in LTV (3000 instead of 2400)
    "business_03_saas_unit_econ_en": _chat_payload(
        json.dumps(
            {
                "gross_margin_pct": 80.0,
                "ltv_eur": 3000.0,
                "ltv_cac_ratio": 5.0,
                "cac_payback_months": 5.0,
                "breakeven_customers": 240,
            }
        )
    ),
    # Missed unjustified shipping fee
    "business_04_invoice_audit_de": _chat_payload(
        json.dumps(
            {
                "correct_net_eur": 1127.0,
                "correct_gross_eur": 1341.13,
                "overcharge_gross_eur": 128.52,
                "discrepancy_codes": ["MISSING_VOLUME_DISCOUNT"],
            }
        )
    ),
    # Unsorted risk order
    "business_05_risk_matrix_de": _chat_payload(
        json.dumps(
            {
                "risks": [
                    {"id": "R4", "owner": "Produkt", "score": 4, "level": "LOW"},
                    {"id": "R1", "owner": "Einkauf", "score": 20, "level": "HIGH"},
                    {"id": "R2", "owner": "QS", "score": 10, "level": "MEDIUM"},
                    {"id": "R3", "owner": "Infrastruktur", "score": 9, "level": "MEDIUM"},
                ],
                "high_count": 1,
                "top_owner": "Einkauf",
            }
        )
    ),
    # Greedy knapsack suboptimal choice C + D (131 pts instead of A + B = 142 pts)
    "business_06_solar_budget_de": _chat_payload(
        json.dumps(
            {
                "selected": ["C", "D"],
                "total_kwh": 4.0,
                "total_points": 131,
                "savings_eur": 1.12,
            }
        )
    ),
    # Missing required Callout component
    "business_07_openui_exec_summary_de": _chat_payload(
        "```openui\n"
        "root = Stack([kpis, dept_tbl])\n"
        "kpis = MetricRow([\n"
        '  Metric("Q4-Umsatz", "480.000 EUR", "+12%", "ok"),\n'
        '  Metric("Solaranteil", "68%", "+9 pp", "accent"),\n'
        '  Metric("Ausfallzeit", "0,2%", "stabil", "info")\n'
        "])\n"
        'dept_tbl = Table(["Abteilung", "Budget"], [\n'
        '  ["Betrieb", "120.000 EUR"],\n'
        '  ["Entwicklung", "210.000 EUR"]\n'
        "])\n"
        "```"
    ),
}


# ---------------------------------------------------------------------------
# Mock HTTP transport for deterministic campaign tests
# ---------------------------------------------------------------------------


class _FakeResponse:
    def __init__(self, body: bytes, *, status: int = 200, headers=None, on_readline=None):
        self._buf = io.BytesIO(body)
        self.status = status
        self.headers = dict(headers or {})
        self._on_readline = on_readline

    def read(self, n: int = -1) -> bytes:
        return self._buf.read(n)

    def readline(self) -> bytes:
        line = self._buf.readline()
        if line and self._on_readline is not None:
            self._on_readline(line)
        return line

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        return False


class _FakeClock:
    def __init__(self, start: float = 100.0):
        self.t = start

    def advance(self, seconds: float) -> None:
        self.t += seconds

    def __call__(self) -> float:
        return self.t


class _MockFleetOpener:
    """Deterministic Powergate + local unload mock opener with SSE streaming."""

    def __init__(
        self,
        *,
        channels_payload: dict,
        power_payload: dict,
        clock: _FakeClock,
        route_answers: dict[str, dict[str, dict]],
        cold_loading_routes: set[str] | None = None,
        busy_unload_ports: set[int] | None = None,
        http_error_tasks: dict[tuple[str, str], int] | None = None,
        midrun_loading_tasks: dict[tuple[str, str], list[int]] | None = None,
        sticky_loading_tasks: dict[tuple[str, str], int] | None = None,
    ):
        self.channels_payload = channels_payload
        self.power_payload = power_payload
        self.clock = clock
        self.route_answers = route_answers
        self.cold_loading_routes = set(cold_loading_routes or ())
        self.busy_unload_ports = set(busy_unload_ports or ())
        self.http_error_tasks = dict(http_error_tasks or {})
        self.midrun_loading_tasks = {
            k: list(v) for k, v in (midrun_loading_tasks or {}).items()
        }
        self.sticky_loading_tasks = dict(sticky_loading_tasks or {})
        self.unload_calls: list[int] = []
        self.chat_requests: list[dict] = []
        self._loading_done: set[str] = set()

    def _match_task_id(self, messages: list[dict], tasks: list[dict]) -> str:
        prompt = str(messages[0].get("content") or "") if messages else ""
        for task in tasks:
            if task["messages"][0]["content"] == prompt:
                return str(task["id"])
        return ""

    def open(self, req, timeout=None):
        url = req.full_url if hasattr(req, "full_url") else str(req)
        if url.endswith("/channels"):
            return _FakeResponse(
                json.dumps(self.channels_payload).encode("utf-8"),
                headers={"Content-Type": "application/json"},
            )
        if url.endswith("/power"):
            return _FakeResponse(
                json.dumps(self.power_payload).encode("utf-8"),
                headers={"Content-Type": "application/json"},
            )
        if url.endswith("/_fluxibri/unload"):
            port = int(url.split(":")[2].split("/")[0])
            self.unload_calls.append(port)
            if port in self.busy_unload_ports:
                raise urllib.error.HTTPError(
                    url,
                    409,
                    "Conflict",
                    {"Content-Type": "application/json"},
                    io.BytesIO(b'{"error":{"message":"worker busy"}}'),
                )
            return _FakeResponse(
                b'{"status":"unloaded"}',
                headers={"Content-Type": "application/json"},
            )
        if url.endswith("/v1/chat/completions"):
            body = json.loads(req.data.decode("utf-8"))
            self.chat_requests.append(body)
            route = str(body["model"])
            chan, _, model = route.partition(":")
            is_warmup = (
                body.get("stream") is False
                and body.get("messages") == [{"role": "user", "content": "Reply with OK."}]
            )
            if is_warmup:
                if route in self.cold_loading_routes and route not in self._loading_done:
                    self._loading_done.add(route)
                    self.clock.advance(1.2)
                    raise urllib.error.HTTPError(
                        url,
                        503,
                        "Service Unavailable",
                        {
                            "Content-Type": "application/json",
                            "Retry-After": "1",
                            "X-Fluxibri-Error-Code": "model_loading",
                        },
                        io.BytesIO(b'{"error":{"type":"model_loading","code":"model_loading","message":"loading"}}'),
                    )
                self.clock.advance(0.8 if route in self.cold_loading_routes else 0.05)
                warm_hdr = "false" if route in self.cold_loading_routes else "true"
                return _FakeResponse(
                    json.dumps(_chat_payload("OK")).encode("utf-8"),
                    headers={
                        "Content-Type": "application/json",
                        "X-Fluxibri-Channel": chan,
                        "X-Power-Model": model,
                        "X-Fluxibri-Warm": warm_hdr,
                        "X-Power-Surplus-W": "1450",
                    },
                )

            all_tasks = bc.load_tasks()
            task_id = self._match_task_id(body.get("messages") or [], all_tasks)
            key = (route, task_id)
            queued_waits = self.midrun_loading_tasks.get(key)
            if queued_waits:
                retry_s = queued_waits.pop(0)
                self.clock.advance(0.1)
                raise urllib.error.HTTPError(
                    url,
                    503,
                    "Service Unavailable",
                    {
                        "Content-Type": "application/json",
                        "Retry-After": str(retry_s),
                        "X-Fluxibri-Error-Code": "model_loading",
                    },
                    io.BytesIO(
                        b'{"error":{"type":"model_loading","code":"model_loading","message":"worker loading"}}'
                    ),
                )
            if key in self.sticky_loading_tasks:
                retry_s = self.sticky_loading_tasks[key]
                self.clock.advance(0.1)
                raise urllib.error.HTTPError(
                    url,
                    503,
                    "Service Unavailable",
                    {
                        "Content-Type": "application/json",
                        "Retry-After": str(retry_s),
                        "X-Fluxibri-Error-Code": "model_loading",
                    },
                    io.BytesIO(
                        b'{"error":{"type":"model_loading","code":"model_loading","message":"still loading"}}'
                    ),
                )
            err_status = self.http_error_tasks.get(key)
            if err_status is not None:
                self.clock.advance(0.1)
                raise urllib.error.HTTPError(
                    url,
                    err_status,
                    "Upstream Error",
                    {"Content-Type": "application/json", "X-Fluxibri-Error-Code": "upstream_error"},
                    io.BytesIO(b'{"error":{"type":"upstream","message":"simulated failure"}}'),
                )

            ans_payload = (self.route_answers.get(route) or {}).get(task_id) or _chat_payload("wrong")
            choice = ans_payload["choices"][0]
            msg = choice["message"]
            tool_calls = msg.get("tool_calls")
            content = str(msg.get("content") or "")
            final_finish = str(choice.get("finish_reason") or ("tool_calls" if tool_calls else "stop"))
            ans_usage = ans_payload.get("usage") if isinstance(ans_payload.get("usage"), dict) else {}
            prompt_tok = int(ans_usage.get("prompt_tokens") or 50)
            comp_tok = int(ans_usage.get("completion_tokens") or (20 if tool_calls else 40))

            # Emit real SSE stream chunks so TTFT and decode_tok_s are exercised end-to-end.
            events: list[dict] = []
            if tool_calls:
                tc = tool_calls[0]
                args_str = str(tc["function"]["arguments"])
                mid = max(1, len(args_str) // 2)
                events.append(
                    {
                        "model": model,
                        "choices": [
                            {
                                "index": 0,
                                "delta": {
                                    "tool_calls": [
                                        {
                                            "index": 0,
                                            "id": tc["id"],
                                            "type": "function",
                                            "function": {
                                                "name": tc["function"]["name"],
                                                "arguments": args_str[:mid],
                                            },
                                        }
                                    ]
                                },
                                "finish_reason": None,
                            }
                        ],
                    }
                )
                events.append(
                    {
                        "model": model,
                        "choices": [
                            {
                                "index": 0,
                                "delta": {
                                    "tool_calls": [
                                        {
                                            "index": 0,
                                            "function": {"arguments": args_str[mid:]},
                                        }
                                    ]
                                },
                                "finish_reason": "tool_calls",
                            }
                        ],
                        "usage": {"prompt_tokens": 40, "completion_tokens": 20},
                    }
                )
            else:
                step = max(1, len(content) // 4) if content else 1
                parts = [content[i : i + step] for i in range(0, len(content), step)] or [""]
                for idx, part in enumerate(parts):
                    ev: dict = {
                        "model": model,
                        "choices": [
                            {
                                "index": 0,
                                "delta": {"content": part},
                                "finish_reason": final_finish if idx == len(parts) - 1 else None,
                            }
                        ],
                    }
                    if idx == len(parts) - 1:
                        ev["usage"] = {"prompt_tokens": prompt_tok, "completion_tokens": comp_tok}
                    events.append(ev)

            sse_lines = [f"data: {json.dumps(ev)}\n\n" for ev in events] + ["data: [DONE]\n\n"]
            sse_bytes = "".join(sse_lines).encode("utf-8")

            def _tick(line: bytes) -> None:
                if line.startswith(b"data: ") and not line.startswith(b"data: [DONE]"):
                    self.clock.advance(0.1)

            return _FakeResponse(
                sse_bytes,
                headers={
                    "Content-Type": "text/event-stream",
                    "X-Fluxibri-Channel": chan,
                    "X-Power-Model": model,
                    "X-Fluxibri-Warm": "true",
                    "X-Power-Surplus-W": "1450",
                },
                on_readline=_tick,
            )
        raise AssertionError(f"Unexpected URL: {url}")


# ---------------------------------------------------------------------------
# Test cases
# ---------------------------------------------------------------------------


class FixtureAndVerifiersTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tasks = bc.load_tasks()
        self.by_id = {task["id"]: task for task in self.tasks}

    def test_fixture_has_28_balanced_tasks(self) -> None:
        self.assertEqual(len(self.tasks), 28)
        per_cat = {cat: 0 for cat in bc.CATEGORIES}
        per_lang = {"en": 0, "de": 0}
        for task in self.tasks:
            per_cat[task["category"]] += 1
            per_lang[task["language"]] += 1
        self.assertEqual(per_cat, {"logic": 7, "math": 7, "coding": 7, "business": 7})
        self.assertEqual(per_lang, {"en": 14, "de": 14})
        self.assertEqual(set(self.by_id), set(GOLD_RESPONSES))
        self.assertEqual(set(self.by_id), set(WRONG_RESPONSES))

    def test_all_28_gold_answers_pass(self) -> None:
        passed = 0
        for task in self.tasks:
            task_id = task["id"]
            with self.subTest(task_id=task_id):
                ok, reason = bc.verify_task(task, GOLD_RESPONSES[task_id])
                self.assertTrue(ok, f"Gold answer failed for {task_id}: {reason}")
                passed += 1
        self.assertEqual(passed, 28)

    def test_all_28_wrong_answers_fail(self) -> None:
        failed = 0
        for task in self.tasks:
            task_id = task["id"]
            with self.subTest(task_id=task_id):
                ok, reason = bc.verify_task(task, WRONG_RESPONSES[task_id])
                self.assertFalse(ok, f"Wrong answer unexpectedly passed for {task_id}")
                self.assertTrue(reason)
                failed += 1
        self.assertEqual(failed, 28)

    def test_all_28_malformed_and_empty_answers_fail_cleanly(self) -> None:
        malformed_samples = [
            _chat_payload(""),
            _chat_payload("not valid json {{{ [ ]"),
            _chat_payload("<think>unclosed reasoning only"),
        ]
        for task in self.tasks:
            for sample in malformed_samples:
                ok, reason = bc.verify_task(task, sample)
                self.assertFalse(ok, f"Malformed answer passed {task['id']}")
                self.assertTrue(reason)

    def test_decimal_parser_rejects_booleans_and_garbage(self) -> None:
        self.assertIsNone(bc.parse_decimal_value(True))
        self.assertIsNone(bc.parse_decimal_value(False))
        self.assertIsNone(bc.parse_decimal_value("not-a-number"))
        self.assertIsNone(bc.parse_decimal_value("1/0"))
        self.assertIsNone(bc.parse_decimal_value(float("nan")))
        self.assertIsNone(bc.parse_decimal_value(float("inf")))
        self.assertEqual(str(bc.parse_decimal_value("1.234,56 EUR")), "1234.56")
        self.assertEqual(str(bc.parse_decimal_value("1,234.56")), "1234.56")

    def test_openui_verifier_rejects_unknown_component_and_unclosed_fence(self) -> None:
        task = self.by_id["business_07_openui_exec_summary_de"]
        unknown_comp = _chat_payload('```openui\nroot = MagicWidget("480", "68", "0.2")\n```')
        ok, reason = bc.verify_task(task, unknown_comp)
        self.assertFalse(ok)
        self.assertEqual(reason, "openui_parse_failed")

        unclosed = _chat_payload('```openui\nroot = Stack([Badge("480", "ok")])')
        ok2, reason2 = bc.verify_task(task, unclosed)
        self.assertFalse(ok2)
        self.assertEqual(reason2, "missing_closed_openui_fence")

    def test_token_budgets_and_math_final_line_support(self) -> None:
        math_final_gold = {
            "math_01_word_problem_de": "Mo 20, Di 30, Mi 24 -> 1054 Schrauben.\nFINAL: 22",
            "math_02_compound_amortization_en": "P = 12000 * 0.005 / (1 - 1.005^-36)\n**FINAL: 365.06 EUR**",
            "math_03_combinatorics_prob_de": "1 - 60/220 = 160/220.\nFINAL: 8/11",
            "math_04_linear_rates_en": "1/A = 1/20, 1/B = 1/30.\nFINAL: 30.",
            "math_05_modular_arith_de": "x = 263 mod 315.\nFINAL: 263",
            "math_06_energy_soc_de": "3.2 + 6.3 - 3.0 = 6.5 kWh.\nFINAL: 50,78%",
            "math_07_percentage_trap_en": "1.25 * 0.8 * 0.85 * 1.19 = 1.0115.\nFINAL: +1.15%",
        }
        for tid, reply in math_final_gold.items():
            task = self.by_id[tid]
            self.assertEqual(task["max_tokens"], 1024, tid)
            self.assertIn("FINAL:", task["messages"][0]["content"], tid)
            ok, reason = bc.verify_task(task, _chat_payload(reply))
            self.assertTrue(ok, f"FINAL answer failed for {tid}: {reason}")
            ok_wrong, _ = bc.verify_task(task, _chat_payload("Step 1...\nFINAL: 9999"))
            self.assertFalse(ok_wrong, f"Wrong FINAL answer passed for {tid}")

        for tid in (
            "logic_02_zebra_order_de",
            "logic_03_knights_knaves_en",
            "logic_04_causal_counterfactual_de",
            "logic_05_temporal_conflict_en",
            "business_01_critical_path_en",
            "business_02_sla_triage_en",
            "business_03_saas_unit_econ_en",
            "business_04_invoice_audit_de",
            "business_05_risk_matrix_de",
            "business_06_solar_budget_de",
        ):
            self.assertEqual(self.by_id[tid]["max_tokens"], 768, tid)

        self.assertGreaterEqual(self.by_id["business_07_openui_exec_summary_de"]["max_tokens"], 768)
        for tid in (
            "logic_01_syllogism_en",
            "logic_06_ifeval_constraints_de",
            "logic_07_abstention_en",
            "coding_04_sql_bugfix_de",
            "coding_07_tool_call_de",
        ):
            self.assertEqual(self.by_id[tid]["max_tokens"], 384, tid)

    def test_truncation_detection_and_detail_annotation(self) -> None:
        math_task = self.by_id["math_01_word_problem_de"]
        cutoff_length = _chat_payload(
            "Montag: 20 Kits.\nDienstag: 30 Kits.\nMittwoch: 24 Kits, also insgesamt",
            finish_reason="length",
            completion_tokens=512,
        )
        self.assertTrue(bc.is_response_truncated(cutoff_length, max_tokens=math_task["max_tokens"]))
        ok, detail = bc.verify_task(math_task, cutoff_length)
        self.assertFalse(ok)
        self.assertIn("unparseable_numeric_answer", detail)
        self.assertIn("(truncated at max_tokens)", detail)

        # Even if upstream reports finish_reason='stop', completion_tokens >= max_tokens flags truncation.
        cutoff_cap = _chat_payload(
            "Montag: 20 Kits.\nDienstag: 30 Kits...",
            finish_reason="stop",
            completion_tokens=math_task["max_tokens"],
        )
        self.assertTrue(bc.is_response_truncated(cutoff_cap, max_tokens=math_task["max_tokens"]))
        ok_cap, detail_cap = bc.verify_task(math_task, cutoff_cap)
        self.assertFalse(ok_cap)
        self.assertIn("(truncated at max_tokens)", detail_cap)

        # Non-truncated parse failure must NOT carry the truncation suffix.
        normal_bad = _chat_payload(
            "Montag: 20 Kits.\nDienstag: 30 Kits.",
            finish_reason="stop",
            completion_tokens=40,
        )
        self.assertFalse(bc.is_response_truncated(normal_bad, max_tokens=math_task["max_tokens"]))
        ok_norm, detail_norm = bc.verify_task(math_task, normal_bad)
        self.assertFalse(ok_norm)
        self.assertNotIn("(truncated at max_tokens)", detail_norm)

        # Truncated JSON task also gets annotated cleanly.
        logic_task = self.by_id["logic_02_zebra_order_de"]
        cutoff_json = _chat_payload('{"order": ["Gamma", "Delta"', finish_reason="length", completion_tokens=768)
        ok_json, detail_json = bc.verify_task(logic_task, cutoff_json)
        self.assertFalse(ok_json)
        self.assertEqual(detail_json, "invalid_or_missing_json (truncated at max_tokens)")


class SandboxSecurityAndTimeoutTest(unittest.TestCase):
    def test_python_sandbox_enforces_strict_timeout(self) -> None:
        ok, reason = bc.run_python_sandbox(
            "def hang():\n    while True:\n        pass\nhang()\n",
            "assert True",
            timeout_s=0.4,
        )
        self.assertFalse(ok)
        self.assertIn("sandbox_timeout", reason)

    def test_python_sandbox_rejects_early_sys_exit_cheat(self) -> None:
        ok, reason = bc.run_python_sandbox(
            "import sys\nsys.exit(0)\n",
            "assert False, 'must fail'",
            timeout_s=2.0,
        )
        self.assertFalse(ok)
        self.assertIn("sandbox_failed", reason)

    def test_python_sandbox_catches_syntax_and_runtime_errors(self) -> None:
        ok_syn, _ = bc.run_python_sandbox("def broken(:\n pass", "assert True", timeout_s=2.0)
        self.assertFalse(ok_syn)
        ok_rt, _ = bc.run_python_sandbox("x = 1 / 0", "assert True", timeout_s=2.0)
        self.assertFalse(ok_rt)

    def test_sqlite_sandbox_blocks_ddl_and_multi_statement_sql(self) -> None:
        ok_drop, reason_drop = bc.run_sqlite_sandbox(
            "DROP TABLE customers;",
            "CREATE TABLE customers(id INT);",
            ["id"],
            [],
            timeout_s=2.0,
        )
        self.assertFalse(ok_drop)
        self.assertEqual(reason_drop, "sql_must_be_select")

        ok_multi, reason_multi = bc.run_sqlite_sandbox(
            "SELECT 1; DELETE FROM customers;",
            "CREATE TABLE customers(id INT);",
            ["1"],
            [[1]],
            timeout_s=2.0,
        )
        self.assertFalse(ok_multi)
        self.assertEqual(reason_multi, "sql_forbidden_keyword")


class DiscoveryAndLocalSafetyTest(unittest.TestCase):
    def setUp(self) -> None:
        self.inventory = {
            "channels": [
                {
                    "name": "local-a",
                    "capability": "text",
                    "base": "http://127.0.0.1:8090/v1",
                    "host_group": "local",
                    "models": ["model-alpha-12b"],
                    "family": "fam-a",
                    "accelerator": "apple",
                    "size_class": "large",
                    "context_window": 8192,
                    "draw_w": 22.0,
                    "backend_running": True,
                },
                {
                    "name": "local-b",
                    "capability": "text",
                    "base": "http://127.0.0.1:8095/v1",
                    "host_group": "local",
                    "models": ["model-beta-9b"],
                    "family": "fam-b",
                    "accelerator": "apple",
                    "size_class": "medium",
                    "context_window": 32768,
                    "draw_w": 20.0,
                    "backend_running": False,
                },
                {
                    "name": "remote-gpu",
                    "capability": "text",
                    "base": "http://192.0.2.10:8080/v1",
                    "host_group": "node-gpu",
                    "models": ["model-gamma-9b"],
                    "family": "fam-c",
                    "accelerator": "gpu",
                    "size_class": "medium",
                    "context_window": 16384,
                    "draw_w": 240.0,
                    "backend_running": True,
                },
                {
                    "name": "tunneled-node",
                    "capability": "text",
                    "base": "http://127.0.0.1:8090/v1",
                    "host_group": "node-edge",
                    "models": ["model-delta-3b"],
                    "family": "fam-d",
                    "accelerator": "npu",
                    "size_class": "small",
                    "context_window": 4096,
                    "draw_w": 15.0,
                    "backend_running": True,
                },
                {
                    "name": "vision-only",
                    "capability": "vision",
                    "base": "http://127.0.0.1:8090/v1",
                    "host_group": "local",
                    "models": ["vision-pack"],
                },
            ]
        }

    def test_discover_text_routes_excludes_non_text(self) -> None:
        routes, channels_map = bc.discover_text_routes(self.inventory)
        self.assertEqual(
            routes,
            [
                "local-a:model-alpha-12b",
                "local-b:model-beta-9b",
                "remote-gpu:model-gamma-9b",
                "tunneled-node:model-delta-3b",
            ],
        )
        self.assertIn("vision-only", channels_map)

    def test_resolve_routes_filters_by_route_channel_or_alias(self) -> None:
        routes, _ = bc.resolve_routes("local-a,remote-gpu:model-gamma-9b,fleet", self.inventory)
        self.assertEqual(
            routes,
            ["local-a:model-alpha-12b", "remote-gpu:model-gamma-9b", "fleet"],
        )

    def test_local_unload_port_strictly_matches_local_workstation_only(self) -> None:
        _, by_name = bc.discover_text_routes(self.inventory)
        self.assertEqual(bc.local_unload_port(by_name["local-a"]), 8090)
        self.assertEqual(bc.local_unload_port(by_name["local-b"]), 8095)
        self.assertIsNone(bc.local_unload_port(by_name["remote-gpu"]))
        self.assertIsNone(bc.local_unload_port(by_name["tunneled-node"]))


class MockCampaignRunnerAndReportTest(unittest.TestCase):
    def _build_inventory(self) -> dict:
        return {
            "channels": [
                {
                    "name": "local-a",
                    "capability": "text",
                    "base": "http://127.0.0.1:8090/v1",
                    "host_group": "local",
                    "models": ["synth-12b"],
                    "family": "fam-a",
                    "accelerator": "apple",
                    "size_class": "large",
                    "context_window": 8192,
                    "draw_w": 24.0,
                    "backend_running": True,
                },
                {
                    "name": "local-b",
                    "capability": "text",
                    "base": "http://127.0.0.1:8095/v1",
                    "host_group": "local",
                    "models": ["synth-9b"],
                    "family": "fam-b",
                    "accelerator": "apple",
                    "size_class": "medium",
                    "context_window": 32768,
                    "draw_w": 20.0,
                    "backend_running": False,
                },
                {
                    "name": "remote-gpu",
                    "capability": "text",
                    "base": "http://192.0.2.20:8080/v1",
                    "host_group": "gpu-box",
                    "models": ["synth-gpu"],
                    "family": "fam-c",
                    "accelerator": "gpu",
                    "size_class": "medium",
                    "context_window": 16384,
                    "draw_w": 250.0,
                    "backend_running": True,
                },
            ]
        }

    def test_end_to_end_streaming_campaign_telemetry_unload_and_reports(self) -> None:
        clock = _FakeClock(1000.0)
        # Subset across all 4 categories for fast full-stack testing, plus tool-call SSE.
        route_a = "local-a:synth-12b"
        route_b = "local-b:synth-9b"
        route_c = "remote-gpu:synth-gpu"

        # route_a passes all 28; route_b fails 2 + 1 HTTP error; route_c passes 27/28.
        b_answers = dict(GOLD_RESPONSES)
        b_answers["logic_01_syllogism_en"] = WRONG_RESPONSES["logic_01_syllogism_en"]
        b_answers["math_07_percentage_trap_en"] = WRONG_RESPONSES["math_07_percentage_trap_en"]
        c_answers = dict(GOLD_RESPONSES)
        c_answers["business_06_solar_budget_de"] = WRONG_RESPONSES["business_06_solar_budget_de"]

        opener = _MockFleetOpener(
            channels_payload=self._build_inventory(),
            power_payload={
                "mode": "on",
                "source": "simulated",
                "decision": {"allowed": True, "surplus_w": 1450.0},
            },
            clock=clock,
            route_answers={route_a: GOLD_RESPONSES, route_b: b_answers, route_c: c_answers},
            cold_loading_routes={route_b},
            http_error_tasks={(route_b, "math_01_word_problem_de"): 502},
        )

        report = bc.run_campaign(
            gate_url="http://127.0.0.1:8091",
            routes_arg="all",
            categories=bc.CATEGORIES,
            thinking="off",
            concurrency=1,
            timeout=30.0,
            unload_local_between=True,
            opener=opener,
            monotonic=clock,
            sleeper=clock.advance,
        )

        self.assertEqual(report["schema"], 1)
        self.assertEqual(report["task_count"], 28)
        self.assertEqual(report["thinking_mode"], "off")
        self.assertEqual(report["power"]["power_source"], "simulated")

        # Verify unload safety: 8090 unloaded after local-a, 8095 unloaded after local-b,
        # and remote-gpu NEVER triggers an unload call.
        self.assertEqual(opener.unload_calls, [8090, 8095])

        # Verify thinking="off" was applied to every chat request.
        self.assertTrue(opener.chat_requests)
        for req in opener.chat_requests:
            self.assertEqual(req.get("reasoning_budget_tokens"), 0)
            self.assertEqual((req.get("chat_template_kwargs") or {}).get("enable_thinking"), False)

        by_route = {row["route"]: row for row in report["routes"]}
        # Ranking order: route_a (28/28) > route_c (27/28) > route_b (25/28)
        self.assertEqual([r["route"] for r in report["routes"]], [route_a, route_c, route_b])

        ra = by_route[route_a]
        self.assertEqual(ra["passed"], 28)
        self.assertEqual(ra["total"], 28)
        self.assertEqual(ra["pass_rate"], 1.0)
        self.assertGreater(ra["lcb95"], 0.85)
        self.assertEqual(ra["http_errors"], 0)
        self.assertEqual(ra["truncated"], 0)
        self.assertEqual(ra["re_wakes"], 0)
        self.assertTrue(ra["warm_before"])
        self.assertFalse(ra["was_cold"])
        self.assertEqual(ra["cold_start_ms"], 0.0)
        self.assertEqual(ra["family"], "fam-a")
        self.assertEqual(ra["accelerator"], "apple")
        self.assertEqual(ra["size_class"], "large")
        self.assertEqual(ra["context_window"], 8192)
        self.assertEqual(ra["served_model"], "synth-12b")
        self.assertEqual(ra["surplus_w"], 1450.0)
        self.assertGreater(ra["ttft_ms_p50"], 0.0)
        self.assertGreater(ra["lat_p50_ms"], 0.0)
        self.assertGreaterEqual(ra["lat_p95_ms"], ra["lat_p50_ms"])
        self.assertGreater(ra["decode_tok_s"], 0.0)
        self.assertGreater(ra["est_wh_per_req"], 0.0)
        self.assertEqual(
            ra["category_pass_rates"],
            {"logic": 1.0, "math": 1.0, "coding": 1.0, "business": 1.0},
        )

        # Cold route saw 503 model_loading retry -> cold_start_ms > 0 and warm_before=False
        rb = by_route[route_b]
        self.assertFalse(rb["warm_before"])
        self.assertTrue(rb["was_cold"])
        self.assertGreater(rb["cold_start_ms"], 1000.0)
        self.assertEqual(rb["http_errors"], 1)
        self.assertEqual(rb["passed"], 25)
        self.assertEqual(rb["status"], "partial")

        # Markdown rendering checks: leaderboard, breakdown, simulated power, warm vs cold
        md = bc.render_markdown_report(report)
        self.assertIn("## Leaderboard", md)
        self.assertIn("## Per-Category Breakdown", md)
        self.assertIn("SIMULATED POWER", md)
        self.assertIn("warm (n/a)", md)
        self.assertIn("(cold)", md)
        self.assertIn("`local-a:synth-12b`", md)
        self.assertIn("`remote-gpu:synth-gpu`", md)
        self.assertIn("fam-a / apple / large / 8k", md)
        self.assertIn("| Truncated | Re-wakes | Errors |", md)

    def test_campaign_tracks_truncated_trials_and_summary_counts(self) -> None:
        clock = _FakeClock(2000.0)
        route = "remote-gpu:synth-gpu"
        answers = dict(GOLD_RESPONSES)
        # Task 1 hits finish_reason == "length" mid-derivation.
        answers["math_01_word_problem_de"] = _chat_payload(
            "Montag: 20 Kits.\nDienstag: 30 Kits.\nSchrauben =",
            finish_reason="length",
            completion_tokens=1024,
        )
        # Task 2 reports finish_reason == "stop" but completion_tokens == max_tokens (1024).
        answers["math_02_compound_amortization_en"] = _chat_payload(
            "Step 1: r = 0.005, (1+r)^-36 =",
            finish_reason="stop",
            completion_tokens=1024,
        )
        opener = _MockFleetOpener(
            channels_payload=self._build_inventory(),
            power_payload={"mode": "on", "source": "simulated", "decision": {"surplus_w": 1500}},
            clock=clock,
            route_answers={route: answers},
        )
        report = bc.run_campaign(
            gate_url="http://127.0.0.1:8091",
            routes_arg=route,
            categories=("math",),
            opener=opener,
            monotonic=clock,
            sleeper=clock.advance,
        )
        self.assertEqual(report["truncated"], 2)
        self.assertEqual(report["re_wakes"], 0)
        row = report["routes"][0]
        self.assertEqual(row["passed"], 5)
        self.assertEqual(row["total"], 7)
        self.assertEqual(row["truncated"], 2)
        self.assertEqual(row["category_scores"]["math"]["truncated"], 2)
        tasks_by_id = {t["id"]: t for t in row["tasks"]}

        t1 = tasks_by_id["math_01_word_problem_de"]
        self.assertFalse(t1["ok"])
        self.assertTrue(t1["truncated"])
        self.assertEqual(t1["finish_reason"], "length")
        self.assertIn("(truncated at max_tokens)", t1["detail"])
        self.assertIn("(truncated at max_tokens)", t1["reason"])

        t2 = tasks_by_id["math_02_compound_amortization_en"]
        self.assertFalse(t2["ok"])
        self.assertTrue(t2["truncated"])
        self.assertEqual(t2["completion_tokens"], 1024)
        self.assertIn("(truncated at max_tokens)", t2["detail"])

        t3 = tasks_by_id["math_03_combinatorics_prob_de"]
        self.assertTrue(t3["ok"])
        self.assertFalse(t3["truncated"])
        self.assertEqual(t3["detail"], "passed")

        md = bc.render_markdown_report(report)
        self.assertIn("| Truncated | Re-wakes | Errors |", md)
        self.assertIn("| 2 | 0 | 0 |", md)

    def test_midrun_503_model_loading_recovery_honors_retry_after_and_tracks_rewakes(self) -> None:
        clock = _FakeClock(3000.0)
        sleeps: list[float] = []

        def _record_sleep(seconds: float) -> None:
            sleeps.append(seconds)
            clock.advance(seconds)

        route = "remote-gpu:synth-gpu"
        opener = _MockFleetOpener(
            channels_payload=self._build_inventory(),
            power_payload={"mode": "on", "source": "simulated", "decision": {"surplus_w": 1600}},
            clock=clock,
            route_answers={route: GOLD_RESPONSES},
            midrun_loading_tasks={
                # Retry-After > 10s verifies Retry-After is honored instead of capped at 10s.
                (route, "math_02_compound_amortization_en"): [12, 7],
                (route, "math_06_energy_soc_de"): [4],
            },
        )
        report = bc.run_campaign(
            gate_url="http://127.0.0.1:8091",
            routes_arg=route,
            categories=("math",),
            cold_start_budget_s=60.0,
            opener=opener,
            monotonic=clock,
            sleeper=_record_sleep,
        )
        self.assertEqual(sleeps, [12.0, 7.0, 4.0])
        self.assertEqual(report["re_wakes"], 2)
        row = report["routes"][0]
        self.assertEqual(row["status"], "ok")
        self.assertEqual(row["passed"], 7)
        self.assertEqual(row["http_errors"], 0)
        self.assertEqual(row["re_wakes"], 2)
        # Warm latency reflects inference only, never the 19s Retry-After sleep wait.
        self.assertLess(row["lat_p50_ms"], 2000.0)
        tasks_by_id = {t["id"]: t for t in row["tasks"]}
        self.assertEqual(tasks_by_id["math_02_compound_amortization_en"]["loading_retries"], 2)
        self.assertEqual(tasks_by_id["math_06_energy_soc_de"]["loading_retries"], 1)
        self.assertEqual(tasks_by_id["math_01_word_problem_de"]["loading_retries"], 0)

    def test_midrun_503_model_loading_budget_exhausted_and_non_loading_503_fail_closed(self) -> None:
        clock = _FakeClock(4000.0)
        sleeps: list[float] = []

        def _record_sleep(seconds: float) -> None:
            sleeps.append(seconds)
            clock.advance(seconds)

        route = "remote-gpu:synth-gpu"
        opener = _MockFleetOpener(
            channels_payload=self._build_inventory(),
            power_payload={"mode": "on", "source": "simulated", "decision": {"surplus_w": 1600}},
            clock=clock,
            route_answers={route: GOLD_RESPONSES},
            sticky_loading_tasks={(route, "math_03_combinatorics_prob_de"): 4},
            # Non-loading 503 (error_code=upstream_error) must NOT retry or sleep.
            http_error_tasks={(route, "math_04_linear_rates_en"): 503},
        )
        report = bc.run_campaign(
            gate_url="http://127.0.0.1:8091",
            routes_arg=route,
            categories=("math",),
            cold_start_budget_s=10.0,
            opener=opener,
            monotonic=clock,
            sleeper=_record_sleep,
        )
        # Total retry sleep stays strictly within cold_start_budget_s=10.0.
        self.assertGreaterEqual(len(sleeps), 2)
        self.assertEqual(sleeps[0], 4.0)
        self.assertEqual(sleeps[1], 4.0)
        self.assertLessEqual(sum(sleeps), 10.0)

        row = report["routes"][0]
        self.assertEqual(row["status"], "partial")
        self.assertEqual(row["passed"], 5)
        self.assertEqual(row["http_errors"], 2)
        self.assertEqual(row["re_wakes"], 0)
        tasks_by_id = {t["id"]: t for t in row["tasks"]}

        t3 = tasks_by_id["math_03_combinatorics_prob_de"]
        self.assertFalse(t3["ok"])
        self.assertEqual(t3["http_status"], 503)
        self.assertEqual(t3["reason"], "model_loading")
        self.assertEqual(t3["detail"], "model_loading")
        self.assertFalse(t3["truncated"])
        self.assertGreaterEqual(t3["loading_retries"], 2)

        t4 = tasks_by_id["math_04_linear_rates_en"]
        self.assertFalse(t4["ok"])
        self.assertEqual(t4["http_status"], 503)
        self.assertEqual(t4["reason"], "upstream_error")
        self.assertEqual(t4["loading_retries"], 0)

    def test_unload_busy_peer_fails_closed_for_conflicting_local_route(self) -> None:
        clock = _FakeClock(500.0)
        opener = _MockFleetOpener(
            channels_payload=self._build_inventory(),
            power_payload={"mode": "off", "source": "development"},
            clock=clock,
            route_answers={"local-b:synth-9b": GOLD_RESPONSES},
            busy_unload_ports={8090},
        )
        # Running local-b while local-a (port 8090) is warm and returns HTTP 409 busy.
        report = bc.run_campaign(
            gate_url="http://127.0.0.1:8091",
            routes_arg="local-b:synth-9b",
            categories=("logic",),
            unload_local_between=True,
            opener=opener,
            monotonic=clock,
            sleeper=clock.advance,
        )
        self.assertEqual(opener.unload_calls, [8090])
        self.assertEqual(opener.chat_requests, [])
        self.assertEqual(report["routes"][0]["status"], "refused")
        self.assertIn("busy", report["routes"][0]["error"].lower())

    def test_cli_output_markdown_files_and_community_cmd(self) -> None:
        clock = _FakeClock(10.0)
        opener = _MockFleetOpener(
            channels_payload=self._build_inventory(),
            power_payload={"mode": "on", "source": "exporter", "decision": {"surplus_w": 2200}},
            clock=clock,
            route_answers={"remote-gpu:synth-gpu": GOLD_RESPONSES},
        )
        with tempfile.TemporaryDirectory() as tmpdir:
            out_json = Path(tmpdir) / "campaign.json"
            out_md = Path(tmpdir) / "campaign.md"
            buf = io.StringIO()
            with mock.patch.object(bc, "local_opener", return_value=opener):
                with contextlib.redirect_stdout(buf):
                    rc = bc.main(
                        [
                            "--gate",
                            "http://127.0.0.1:8091",
                            "--routes",
                            "remote-gpu:synth-gpu",
                            "--categories",
                            "logic,math",
                            "--thinking",
                            "on",
                            "--concurrency",
                            "2",
                            "--output",
                            str(out_json),
                            "--markdown",
                            str(out_md),
                            "--quiet",
                        ]
                    )
            self.assertEqual(rc, 0)
            self.assertTrue(out_json.is_file())
            self.assertTrue(out_md.is_file())
            saved = json.loads(out_json.read_text(encoding="utf-8"))
            self.assertEqual(saved["task_count"], 14)
            self.assertEqual(saved["concurrency"], 2)
            self.assertEqual(saved["thinking_mode"], "on")
            self.assertEqual(saved["routes"][0]["passed"], 14)
            md_text = out_md.read_text(encoding="utf-8")
            self.assertIn("REAL PLANT TELEMETRY", md_text)
            self.assertEqual(buf.getvalue(), md_text)

        # --community-cmd works against mock /channels AND prints all 3 frameworks
        cmd_buf = io.StringIO()
        with mock.patch.object(bc, "fetch_channels", return_value=self._build_inventory()):
            with contextlib.redirect_stdout(cmd_buf):
                rc_cmd = bc.main(["--gate", "http://127.0.0.1:8091", "--community-cmd"])
        self.assertEqual(rc_cmd, 0)
        cmd_out = cmd_buf.getvalue()
        self.assertIn("http://127.0.0.1:8091/v1", cmd_out)
        self.assertIn("lm_eval", cmd_out)
        self.assertIn("evalplus.evaluate", cmd_out)
        self.assertIn("bfcl generate", cmd_out)
        self.assertIn("local-a:synth-12b", cmd_out)
        self.assertIn("remote-gpu:synth-gpu", cmd_out)

        # --community-cmd offline fallback with explicit --routes
        offline_buf = io.StringIO()
        with mock.patch.object(bc, "fetch_channels", side_effect=OSError("offline")):
            with contextlib.redirect_stdout(offline_buf):
                rc_off = bc.main(
                    [
                        "--gate",
                        "http://127.0.0.1:8091",
                        "--routes",
                        "chan-x:model-x",
                        "--community-cmd",
                    ]
                )
        self.assertEqual(rc_off, 0)
        self.assertIn("chan-x:model-x", offline_buf.getvalue())
        self.assertIn("http://127.0.0.1:8091/v1", offline_buf.getvalue())

    def test_thinking_modes_and_strict_json_number_check(self) -> None:
        base_on = bc.apply_thinking_mode({"model": "r", "messages": []}, "on")
        self.assertEqual(base_on["chat_template_kwargs"]["enable_thinking"], True)
        self.assertNotIn("reasoning_budget_tokens", base_on)

        base_off = bc.apply_thinking_mode({"model": "r", "messages": []}, "off")
        self.assertEqual(base_off["chat_template_kwargs"]["enable_thinking"], False)
        self.assertEqual(base_off["reasoning_budget_tokens"], 0)

        base_def = bc.apply_thinking_mode({"model": "r", "messages": []}, "default")
        self.assertNotIn("chat_template_kwargs", base_def)
        self.assertNotIn("reasoning_budget_tokens", base_def)

        # Stringified numbers in strict numeric JSON fields must fail.
        task = {t["id"]: t for t in bc.load_tasks()}["business_03_saas_unit_econ_en"]
        bad = _chat_payload(
            json.dumps(
                {
                    "gross_margin_pct": "80.0",
                    "ltv_eur": 2400,
                    "ltv_cac_ratio": 4,
                    "cac_payback_months": 6.25,
                    "breakeven_customers": 300,
                }
            )
        )
        ok, reason = bc.verify_task(task, bad)
        self.assertFalse(ok)
        self.assertIn("JSON number", reason)


class HygieneTest(unittest.TestCase):
    def test_zero_hardcoded_model_or_host_names_in_bench_campaign(self) -> None:
        source = (ROOT / "scripts" / "bench_campaign.py").read_text(encoding="utf-8")
        forbidden_patterns = (
            r"\bqwen\b",
            r"\bgemma\b",
            r"\bllama\b",
            r"\bmistral\b",
            r"\bsmolswarm\b",
            r"\bdeepseek\b",
            r"\bunimerge\b",
            r"\bmlx-community\b",
            r"\bclaude\b",
            r"\bgpt-[345]",
            r"\bfluxibri-server\b",
            r"\bt14s\b",
            r"\bjetson\b",
            r"\bpi-worker\b",
            r"\brocm\b",
            r"\b192\.168\.",
            r"\b10\.\d+\.\d+\.\d+",
        )
        for pattern in forbidden_patterns:
            match = re.search(pattern, source, re.IGNORECASE)
            self.assertIsNone(
                match,
                f"scripts/bench_campaign.py must not hardcode model/host token matching {pattern!r}",
            )


if __name__ == "__main__":
    unittest.main()
