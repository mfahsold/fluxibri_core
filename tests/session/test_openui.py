"""Tests for OpenUI-Lang Subset v1 parser, terminal renderer, speech stripper, and TUI/CLI wiring."""

from __future__ import annotations

import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import tempfile
import unittest
from unittest import mock

from fluxibri.openui import (
    Badge,
    BadgeRow,
    Bar,
    BarChart,
    Callout,
    Card,
    ListNode,
    MAX_AST_NODES,
    MAX_BLOCK_BYTES,
    MAX_DEPTH,
    Metric,
    MetricRow,
    Stack,
    Table,
    _display_width,
    parse_openui_block,
    render_answer_terminal,
    render_openui_terminal,
    split_openui_segments,
    strip_openui_for_speech,
)
from fluxibri import prompts, tui

REPO = Path(__file__).resolve().parents[2]
ANSI_RE = re.compile(r"\033\[[0-9;]*m")

CANONICAL_EXAMPLE = """\
root = Stack([stats, chart, tbl, note])
stats = MetricRow([
  Metric("Solar Surplus", "+1.420 W", "+18%", "ok"),
  Metric("Active Fleet", "4 / 5", "150 tok/s", "accent")
])
chart = BarChart("Throughput", [
  Bar("gpu-text", 150, 180, "tok/s", "ok"),
  Bar("t14s-cpu", 16, 180, "tok/s", "info")
])
tbl = Table(["Node", "Role", "Draw"], [["gpu-text", "Burst GPU", "180 W"], ["t14s-npu", "Edge NPU", "15 W"]])
note = Callout("Note", "High surplus allows full GPU burst.", "ok")
"""


def _load_cli_module():
    spec = importlib.util.spec_from_file_location("fluxibri_cli_bin", REPO / "bin" / "fluxibri.py")
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class OpenUISegmentSplitTest(unittest.TestCase):
    def test_plain_markdown_has_single_markdown_segment(self):
        text = "Just plain **Markdown** without widgets."
        segs = split_openui_segments(text)
        self.assertEqual(len(segs), 1)
        self.assertEqual(segs[0].kind, "markdown")
        self.assertEqual(segs[0].text, text)
        self.assertTrue(segs[0].closed)

    def test_empty_text_returns_no_segments(self):
        self.assertEqual(split_openui_segments(""), [])

    def test_mixed_markdown_and_multiple_openui_blocks(self):
        text = (
            "Intro line.\n\n"
            "```openui\n"
            'Badge("Solar", "ok")\n'
            "```\n\n"
            "Middle prose.\n\n"
            "```openui\n"
            'List(["One", "Two"])\n'
            "```\n\n"
            "Outro line."
        )
        segs = split_openui_segments(text)
        self.assertEqual([s.kind for s in segs], ["markdown", "openui", "markdown", "openui", "markdown"])
        self.assertTrue(all(s.closed for s in segs))
        self.assertEqual(segs[1].text, 'Badge("Solar", "ok")')
        self.assertEqual(segs[3].text, 'List(["One", "Two"])')
        self.assertEqual("".join(s.raw for s in segs), text)

    def test_ignores_openui_fence_nested_inside_markdown_code_block(self):
        text = (
            "Example:\n\n"
            "````markdown\n"
            "```openui\n"
            'Badge("Not real")\n'
            "```\n"
            "````\n"
        )
        segs = split_openui_segments(text)
        self.assertEqual(len(segs), 1)
        self.assertEqual(segs[0].kind, "markdown")
        self.assertEqual(segs[0].text, text)

    def test_unclosed_trailing_streaming_fence(self):
        text = 'Status:\n\n```openui\nroot = Stack([a, b])\na = Badge("Live", "ok")\nb = Call'
        segs = split_openui_segments(text)
        self.assertEqual([s.kind for s in segs], ["markdown", "openui"])
        self.assertTrue(segs[0].closed)
        self.assertFalse(segs[1].closed)
        self.assertIn('a = Badge("Live", "ok")', segs[1].text)


class OpenUIParserTest(unittest.TestCase):
    def test_canonical_example_parses_all_bindings_and_types(self):
        doc = parse_openui_block(CANONICAL_EXAMPLE)
        self.assertIsNotNone(doc)
        assert doc is not None
        self.assertFalse(doc.partial)
        self.assertIsInstance(doc.root, Stack)
        assert isinstance(doc.root, Stack)
        self.assertEqual(len(doc.root.children), 4)

        stats, chart, tbl, note = doc.root.children
        self.assertIsInstance(stats, MetricRow)
        assert isinstance(stats, MetricRow)
        self.assertEqual(stats.items[0], Metric("Solar Surplus", "+1.420 W", "+18%", "ok"))
        self.assertEqual(stats.items[1], Metric("Active Fleet", "4 / 5", "150 tok/s", "accent"))

        self.assertIsInstance(chart, BarChart)
        assert isinstance(chart, BarChart)
        self.assertEqual(chart.title, "Throughput")
        self.assertEqual(chart.items[0], Bar("gpu-text", 150.0, 180.0, "tok/s", "ok"))
        self.assertEqual(chart.items[1], Bar("t14s-cpu", 16.0, 180.0, "tok/s", "info"))

        self.assertIsInstance(tbl, Table)
        assert isinstance(tbl, Table)
        self.assertEqual(tbl.columns, ("Node", "Role", "Draw"))
        self.assertEqual(
            tbl.rows,
            (("gpu-text", "Burst GPU", "180 W"), ("t14s-npu", "Edge NPU", "15 W")),
        )

        self.assertEqual(note, Callout("Note", "High surplus allows full GPU burst.", "ok"))
        self.assertEqual(doc.node_count, 9)

    def test_all_eight_primitives_positional_and_kwargs_and_comments(self):
        block = """
        # Hash comment line
        // Slash comment line
        badges = BadgeRow([
          Badge("Solar", tone="ok"),
          Badge(text="Local", tone="info"),
          Badge("Burst", "warn"),
        ])
        items = List(["First step", "Second step", 42])
        card = Card(
          title="Fleet Summary",
          subtitle="Live reading",
          children=[
            MetricRow([
              Metric(label="Load", value=180, delta="-12 W", tone="default"),
              Metric("Errors", "0", tone="error"),
            ]),
            BarChart(title="Latency", items=[
              Bar(label="mlx", value=12.5, max=100, unit="ms", tone="accent"),
              Bar("npu", -3, unit="dB"),
            ]),
            Table(columns=["Key", "Val"], rows=[["Mode", "Solar"], ["Nodes", 4]]),
            Callout(title="Heads up", text="Battery at 88%.", tone="warn"),
            badges,
            items,
          ],
        )
        root = Stack(children=[card])
        """
        doc = parse_openui_block(block)
        self.assertIsNotNone(doc)
        assert doc is not None
        self.assertIsInstance(doc.root, Stack)
        assert isinstance(doc.root, Stack)
        card = doc.root.children[0]
        self.assertIsInstance(card, Card)
        assert isinstance(card, Card)
        self.assertEqual(card.title, "Fleet Summary")
        self.assertEqual(card.subtitle, "Live reading")
        self.assertEqual(len(card.children), 6)
        self.assertIsInstance(card.children[0], MetricRow)
        self.assertIsInstance(card.children[1], BarChart)
        self.assertIsInstance(card.children[2], Table)
        self.assertIsInstance(card.children[3], Callout)
        self.assertIsInstance(card.children[4], BadgeRow)
        self.assertIsInstance(card.children[5], ListNode)
        self.assertEqual(card.children[5], ListNode(("First step", "Second step", "42")))

    def test_root_defaults_to_last_binding_or_bare_expression(self):
        last_binding = parse_openui_block(
            'a = Badge("First", "info")\n'
            'b = Callout("Latest", "Chosen as root", "ok")\n'
        )
        self.assertIsNotNone(last_binding)
        assert last_binding is not None
        self.assertEqual(last_binding.root, Callout("Latest", "Chosen as root", "ok"))

        bare = parse_openui_block('Table(["A", "B"], [["1", "2"]])')
        self.assertIsNotNone(bare)
        assert bare is not None
        self.assertEqual(bare.root, Table(("A", "B"), (("1", "2"),)))

    def test_non_cyclic_identifier_reuse_is_allowed(self):
        block = 'ok = Badge("OK", "ok")\nroot = Stack([ok, ok])\n'
        doc = parse_openui_block(block)
        self.assertIsNotNone(doc)
        assert doc is not None
        self.assertEqual(doc.root, Stack((Badge("OK", "ok"), Badge("OK", "ok"))))
        self.assertEqual(doc.node_count, 3)

    def test_string_escapes_and_null_optional_args(self):
        block = r'Metric("Cost \"net\"", "12\u20ac", null, "accent")'
        doc = parse_openui_block(block)
        self.assertIsNotNone(doc)
        assert doc is not None
        self.assertEqual(doc.root, Metric('Cost "net"', "12€", None, "accent"))

    def test_cycle_protection_fails_closed(self):
        self.assertIsNone(parse_openui_block("root = Stack([root])"))
        self.assertIsNone(
            parse_openui_block("a = Stack([b])\nb = Stack([a])\nroot = a\n")
        )
        self.assertIsNone(
            parse_openui_block("a = Stack([b])\nb = Stack([a])\nroot = a\n", streaming=True)
        )

    def test_depth_limit_fails_closed(self):
        # Depth 6: Stack(1) -> Stack(2) -> Stack(3) -> Stack(4) -> Stack(5) -> Badge(6)
        ok_expr = 'Badge("leaf")'
        for _ in range(MAX_DEPTH - 1):
            ok_expr = f"Stack([{ok_expr}])"
        self.assertIsNotNone(parse_openui_block(ok_expr))

        # Depth 7 exceeds MAX_DEPTH (6)
        too_deep = f"Stack([{ok_expr}])"
        self.assertIsNone(parse_openui_block(too_deep))

    def test_node_limit_and_dag_bomb_fail_closed(self):
        # 1 Stack + 63 Badges = 64 nodes (exact limit passes)
        badges_63 = ", ".join(f'Badge("b{i}")' for i in range(MAX_AST_NODES - 1))
        doc = parse_openui_block(f"Stack([{badges_63}])")
        self.assertIsNotNone(doc)
        assert doc is not None
        self.assertEqual(doc.node_count, MAX_AST_NODES)

        # 1 Stack + 64 Badges = 65 nodes (exceeds limit -> None)
        badges_64 = ", ".join(f'Badge("b{i}")' for i in range(MAX_AST_NODES))
        self.assertIsNone(parse_openui_block(f"Stack([{badges_64}])"))

        # Exponential DAG bomb: only 6 bindings but expands to >64 resolved nodes
        dag_bomb = (
            'n0 = Badge("x")\n'
            "n1 = Stack([n0, n0, n0, n0])\n"
            "n2 = Stack([n1, n1, n1, n1])\n"
            "n3 = Stack([n2, n2, n2, n2])\n"
            "root = Stack([n3, n3])\n"
        )
        self.assertIsNone(parse_openui_block(dag_bomb))

    def test_block_size_limit_fails_closed(self):
        oversized = 'Callout("Big", "' + ("a" * MAX_BLOCK_BYTES) + '")'
        self.assertGreater(len(oversized.encode("utf-8")), MAX_BLOCK_BYTES)
        self.assertIsNone(parse_openui_block(oversized))

    def test_unknown_component_and_invalid_syntax_fail_closed(self):
        invalid_blocks = [
            "",
            "   \n# only comments\n// nothing here\n",
            'UnknownWidget("hello")',
            'root = Badge("ok")\nextra = EvilWidget("x")',
            'root = Stack([missing_ref])',
            'Metric("only_label")',
            'Metric("a", "b", "c", "ok", "extra")',
            'Metric(label="a", value="b", bogus="x")',
            'Metric("a", label="dup", value="b")',
            'Metric(label="a", "positional_after_kw")',
            'Bar("x", "not_a_number")',
            'Bar("x", 10, 0)',
            'Bar("x", 10, -5)',
            'BarChart("Title", [Metric("wrong", "type")])',
            'MetricRow([Badge("wrong")])',
            'Table([], [])',
            'Table(["A"], ["not_a_row_list"])',
            'Stack([])',
            'root = Stack([Badge("unclosed")',
            '123 = Badge("bad")',
            'root = Badge("bad\\xescape")',
        ]
        for block in invalid_blocks:
            with self.subTest(block=block):
                self.assertIsNone(parse_openui_block(block))

    def test_streaming_tolerates_incomplete_tail_and_forward_refs(self):
        partial_top_down = (
            "root = Stack([stats, chart, note])\n"
            'stats = MetricRow([Metric("Solar", "+1.4 W", "+10%", "ok")])\n'
            'chart = BarChart("Throughput", [\n'
            '  Bar("gpu", 150, 180, "tok/s'
        )
        # Strict mode rejects incomplete block
        self.assertIsNone(parse_openui_block(partial_top_down, streaming=False))
        # Streaming mode renders completed stats cleanly
        doc = parse_openui_block(partial_top_down, streaming=True)
        self.assertIsNotNone(doc)
        assert doc is not None
        self.assertTrue(doc.partial)
        self.assertEqual(
            doc.root,
            Stack((MetricRow((Metric("Solar", "+1.4 W", "+10%", "ok"),)),)),
        )

        # Mid-component identifier at EOF without newline
        mid_ident = (
            "root = Stack([stats, note])\n"
            'stats = MetricRow([Metric("Solar", "+1.4 W")])\n'
            "note = Call"
        )
        doc2 = parse_openui_block(mid_ident, streaming=True)
        self.assertIsNotNone(doc2)
        assert doc2 is not None
        self.assertTrue(doc2.partial)
        self.assertEqual(len(doc2.root.children), 1)  # type: ignore[union-attr]

        # Earlier hard error still fails closed even when streaming=True
        bad_stream = 'root = UnknownWidget("boom")\nstats = Metric("A", "1'
        self.assertIsNone(parse_openui_block(bad_stream, streaming=True))


class OpenUITerminalRendererTest(unittest.TestCase):
    def _assert_fits_width(self, rendered: str, width: int) -> None:
        for line in rendered.splitlines():
            self.assertLessEqual(
                _display_width(line),
                width,
                f"line exceeded width {width} (got {_display_width(line)}): {line!r}",
            )

    def test_canonical_example_renders_plain_and_color_across_narrow_and_wide(self):
        doc = parse_openui_block(CANONICAL_EXAMPLE)
        assert doc is not None
        for width in (44, 48, 78, 96):
            for color in (False, True):
                with self.subTest(width=width, color=color):
                    out = render_openui_terminal(doc, width=width, color=color)
                    self._assert_fits_width(out, width)
                    plain = ANSI_RE.sub("", out)
                    if color:
                        self.assertRegex(out, r"\033\[[0-9;]*38;5;\d+m")
                        self.assertIn("\033[0m", out)
                    else:
                        self.assertNotIn("\033[", out)
                    self.assertIn("╭", plain)
                    self.assertIn("╰", plain)
                    self.assertIn("█", plain)
                    self.assertIn("░", plain)
                    self.assertIn("┃", plain)
                    self.assertIn("Solar Surplus", plain)
                    self.assertIn("+1.420 W", plain)
                    self.assertIn("Throughput", plain)
                    self.assertIn("150 tok/s", plain)
                    self.assertIn("Burst GPU", plain)
                    self.assertIn("High surplus allows full GPU burst.", plain)

    def test_all_primitives_including_card_badge_list_and_wide_table_respect_narrow_width(self):
        block = """
        root = Card("System Snapshot", [
          BadgeRow([
            Badge("Solar OK", "ok"),
            Badge("GPU Burst", "accent"),
            Badge("Battery 92%", "info"),
            Badge("Thermal Nominal", "default"),
          ]),
          Table(
            ["Node", "Hardware", "Role", "Power", "Latency", "Status"],
            [["gpu-text", "RTX", "Burst", "180 W", "42 ms", "Ready"]]
          ),
          List([
            "Keep models local and fail closed when solar power drops.",
            "Confirm tool writes before reporting completion."
          ]),
        ], "Compact narrow viewport test")
        """
        doc = parse_openui_block(block)
        assert doc is not None
        for width in (44, 48, 96):
            with self.subTest(width=width):
                out = render_openui_terminal(doc, width=width, color=False)
                self._assert_fits_width(out, width)
                self.assertIn("System Snapshot", out)
                self.assertIn("[ Solar OK ]", out)
                self.assertIn("• Keep models local", out)
                self.assertIn("gpu-text", out)

    def test_control_chars_in_model_strings_are_sanitized(self):
        doc = parse_openui_block('Callout("Alert", "Safe \\u001b[31mtext\\u0007 here", "warn")')
        assert doc is not None
        out = render_openui_terminal(doc, width=60, color=False)
        self.assertNotIn("\x1b", out)
        self.assertNotIn("\x07", out)
        self.assertIn("Safe", out)

    def test_render_answer_terminal_preserves_prose_and_falls_back_on_invalid_block(self):
        valid_answer = (
            "Aktuell ist genug Solarstrom da.\n\n"
            "```openui\n"
            'root = Badge("Solar OK", "ok")\n'
            "```\n\n"
            "Alle Dienste laufen lokal."
        )
        rendered = render_answer_terminal(valid_answer, width=60, color=False)
        self.assertIn("Aktuell ist genug Solarstrom da.", rendered)
        self.assertIn("[ Solar OK ]", rendered)
        self.assertIn("Alle Dienste laufen lokal.", rendered)
        self.assertNotIn("```openui", rendered)

        invalid_answer = (
            "Vorwort.\n\n"
            "```openui\n"
            'root = UnknownWidget("broken")\n'
            "```\n\n"
            "Nachwort."
        )
        fallback = render_answer_terminal(invalid_answer, width=60, color=False)
        self.assertEqual(fallback, invalid_answer)


class OpenUISpeechStripperTest(unittest.TestCase):
    DSL_LEAK_TOKENS = (
        "```openui",
        "Stack(",
        "Stack([",
        "MetricRow(",
        "Metric(",
        "BarChart(",
        "Bar(",
        "Table(",
        "Callout(",
        "Badge(",
        "BadgeRow(",
        "Card(",
        "List(",
        "root =",
    )

    def _assert_no_dsl_leak(self, spoken: str) -> None:
        for token in self.DSL_LEAK_TOKENS:
            self.assertNotIn(token, spoken, f"DSL token {token!r} leaked into speech: {spoken!r}")

    def test_substantive_prose_kept_without_reading_dsl(self):
        answer = (
            "Aktuell liegen 1.420 Watt Solarüberschuss an und vier von fünf Knoten sind aktiv.\n\n"
            "```openui\n"
            + CANONICAL_EXAMPLE
            + "```"
        )
        spoken = strip_openui_for_speech(answer)
        self.assertEqual(
            spoken,
            "Aktuell liegen 1.420 Watt Solarüberschuss an und vier von fünf Knoten sind aktiv.",
        )
        self._assert_no_dsl_leak(spoken)

    def test_widget_only_answer_distills_metrics_bars_table_callout_list(self):
        answer = (
            "```openui\n"
            + CANONICAL_EXAMPLE
            + "```"
        )
        spoken = strip_openui_for_speech(answer)
        self._assert_no_dsl_leak(spoken)
        self.assertIn("Solar Surplus: +1.420 W (+18%).", spoken)
        self.assertIn("Active Fleet: 4 / 5 (150 tok/s).", spoken)
        self.assertIn("Throughput: gpu-text 150 tok/s, t14s-cpu 16 tok/s.", spoken)
        self.assertIn("gpu-text: Role Burst GPU, Draw 180 W.", spoken)
        self.assertIn("Note: High surplus allows full GPU burst.", spoken)

    def test_short_colon_intro_includes_distilled_facts(self):
        answer = (
            "Hier der Überblick:\n\n"
            "```openui\n"
            'List(["Erstens prüfen", "Zweitens starten"])\n'
            "```"
        )
        spoken = strip_openui_for_speech(answer)
        self._assert_no_dsl_leak(spoken)
        self.assertIn("Hier der Überblick:", spoken)
        self.assertIn("Erstens prüfen.", spoken)
        self.assertIn("Zweitens starten.", spoken)

    def test_malformed_and_unclosed_blocks_never_leak_dsl_tokens(self):
        malformed_only = '```openui\nroot = Stack([Metric("A", "1"\n```'
        self.assertEqual(strip_openui_for_speech(malformed_only), "")

        malformed_with_prose = (
            "Die Anlage läuft stabil und alle lokalen Dienste sind erreichbar.\n\n"
            '```openui\nroot = UnknownWidget([Metric("A", "1")])\n```'
        )
        spoken = strip_openui_for_speech(malformed_with_prose)
        self.assertEqual(
            spoken,
            "Die Anlage läuft stabil und alle lokalen Dienste sind erreichbar.",
        )
        self._assert_no_dsl_leak(spoken)

        unclosed = '```openui\nroot = Callout("Info", "Läuft lokal.", "ok")\nbroken = Metric('
        spoken_stream = strip_openui_for_speech(unclosed)
        self._assert_no_dsl_leak(spoken_stream)
        self.assertIn("Info: Läuft lokal.", spoken_stream)

    def test_plain_text_unchanged(self):
        plain = "Heute scheint die Sonne."
        self.assertEqual(strip_openui_for_speech(plain), plain)


class OpenUITuiCliPromptWiringTest(unittest.TestCase):
    def test_answer_prompt_includes_lean_openui_guidance(self):
        prompt_text = prompts.load_prompt("answer")
        self.assertIn("```openui", prompt_text)
        for name in (
            "Stack",
            "Card",
            "MetricRow",
            "Metric",
            "Table",
            "BarChart",
            "Bar",
            "Callout",
            "Badge",
            "BadgeRow",
            "List",
        ):
            self.assertIn(name, prompt_text)
        self.assertIn("Voice", prompt_text)
        # Keep the OpenUI hint lean (two lines including compact syntax example) so 8K lanes stay compact.
        hint_lines = [line for line in prompt_text.splitlines() if "openui" in line.lower() or "MetricRow" in line]
        self.assertEqual(len(hint_lines), 2)
        self.assertLess(len("\n".join(hint_lines)), 550)

    def test_tui_tasks_menu_renders_openui_and_keeps_raw_copy_text(self):
        raw_answer = (
            "Tagesvergleich:\n\n"
            "```openui\n"
            'MetricRow([Metric("Solar", "+1.420 W", "+18%", "ok")])\n'
            "```"
        )
        with tempfile.TemporaryDirectory() as tmp:
            tasks_dir = Path(tmp)
            (tasks_dir / "done").mkdir()
            (tasks_dir / "results").mkdir()
            (tasks_dir / "done" / "001.json").write_text(
                json.dumps({"prompt": "Solarvergleich"}), encoding="utf-8"
            )
            (tasks_dir / "results" / "001.json").write_text(
                json.dumps({"answer": raw_answer, "seconds": 1.2}), encoding="utf-8"
            )
            copied = []
            out = io.StringIO()
            with mock.patch("builtins.input", side_effect=["001", ""]), \
                    contextlib.redirect_stdout(out):
                tui._tasks_menu(tasks_dir, on_answer=copied.append)
            rendered = out.getvalue()
            self.assertIn("Tagesvergleich:", rendered)
            self.assertIn("╭", rendered)
            self.assertIn("+1.420 W", rendered)
            self.assertNotIn("```openui", rendered)
            # Raw answer stays intact for clipboard / downstream consumers.
            self.assertEqual(copied, [raw_answer])

    def test_cli_tasks_renders_on_tty_and_preserves_raw_on_pipe_and_json(self):
        cli = _load_cli_module()
        raw_answer = (
            "Kurzbericht.\n\n"
            "```openui\n"
            'Callout("Status", "Alles lokal.", "ok")\n'
            "```"
        )
        with tempfile.TemporaryDirectory() as tmp:
            tasks_dir = Path(tmp)
            (tasks_dir / "done").mkdir()
            (tasks_dir / "results").mkdir()
            (tasks_dir / "done" / "001.json").write_text(
                json.dumps({"prompt": "Status"}), encoding="utf-8"
            )
            (tasks_dir / "results" / "001.json").write_text(
                json.dumps({"answer": raw_answer, "seconds": 0.9}), encoding="utf-8"
            )
            with mock.patch.dict(os.environ, {"FLUXIBRI_TASKS_DIR": str(tasks_dir), "NO_COLOR": "1"}):
                # Piped (non-TTY): preserves raw ```openui block
                piped = io.StringIO()
                with contextlib.redirect_stdout(piped):
                    self.assertEqual(cli.tasks(["001"]), 0)
                self.assertIn("```openui", piped.getvalue())

                # JSON mode: preserves raw answer verbatim
                as_json = io.StringIO()
                with contextlib.redirect_stdout(as_json):
                    self.assertEqual(cli.tasks(["001", "--json"]), 0)
                self.assertEqual(json.loads(as_json.getvalue())["answer"], raw_answer)

                # Interactive TTY: renders OpenUI Callout widget
                tty_out = io.StringIO()
                with mock.patch.object(cli, "_stdout_is_tty", return_value=True), \
                        contextlib.redirect_stdout(tty_out):
                    self.assertEqual(cli.tasks(["001"]), 0)
                self.assertIn("┃ Status", tty_out.getvalue())
                self.assertIn("Alles lokal.", tty_out.getvalue())
                self.assertNotIn("```openui", tty_out.getvalue())

    def test_cli_chats_renders_openui_on_tty_and_keeps_raw_when_piped(self):
        cli = _load_cli_module()
        raw_answer = (
            "Überblick.\n\n"
            "```openui\n"
            'Badge("Fleet Ready", "ok")\n'
            "```"
        )
        history = {
            "turns": [{"user": "Status?", "assistant": raw_answer}],
            "notes": [],
        }
        fake_client = mock.Mock()
        fake_client.call.return_value = history
        with mock.patch.object(cli, "ControlClient", return_value=fake_client), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1"}):
            piped = io.StringIO()
            with contextlib.redirect_stdout(piped):
                self.assertEqual(cli.chats(["s_123456789abc"]), 0)
            self.assertIn("```openui", piped.getvalue())

            tty_out = io.StringIO()
            with mock.patch.object(cli, "_stdout_is_tty", return_value=True), \
                    contextlib.redirect_stdout(tty_out):
                self.assertEqual(cli.chats(["s_123456789abc"]), 0)
            self.assertIn("[ Fleet Ready ]", tty_out.getvalue())
            self.assertNotIn("```openui", tty_out.getvalue())

    def test_cli_chats_note_renders_openui_on_tty_and_preserves_raw_on_pipe_and_json(self):
        cli = _load_cli_module()
        raw_note = (
            "# Solar Note\n\n"
            "```openui\n"
            'Callout("Summary", "Surplus high.", "ok")\n'
            "```"
        )
        fake_client = mock.Mock()
        fake_client.call.return_value = {"text": raw_note, "truncated": False}
        with mock.patch.object(cli, "ControlClient", return_value=fake_client), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1"}):
            piped = io.StringIO()
            with contextlib.redirect_stdout(piped):
                self.assertEqual(cli.chats(["s_123456789abc", "--note", "solar.md"]), 0)
            self.assertIn("```openui", piped.getvalue())

            as_json = io.StringIO()
            with contextlib.redirect_stdout(as_json):
                self.assertEqual(cli.chats(["s_123456789abc", "--note", "solar.md", "--json"]), 0)
            self.assertEqual(json.loads(as_json.getvalue())["text"], raw_note)

            tty_out = io.StringIO()
            with mock.patch.object(cli, "_stdout_is_tty", return_value=True), \
                    contextlib.redirect_stdout(tty_out):
                self.assertEqual(cli.chats(["s_123456789abc", "--note", "solar.md"]), 0)
            self.assertIn("┃ Summary", tty_out.getvalue())
            self.assertIn("Surplus high.", tty_out.getvalue())
            self.assertNotIn("```openui", tty_out.getvalue())


class OpenUIChatViewCompletenessTest(unittest.TestCase):
    def test_read_or_open_note_renders_openui_and_copy_preserves_raw_verbatim(self):
        from fluxibri import chat_view

        raw_note = (
            "# Solar Report\n\n"
            "```openui\n"
            'MetricRow([Metric("Surplus", "+1.420 W", "+18%", "ok")])\n'
            "```\n"
        )
        with tempfile.TemporaryDirectory() as tmp:
            note = Path(tmp) / "solar-report.md"
            note.write_text(raw_note, encoding="utf-8")

            # Terminal print path renders OpenUI cleanly without raw fence
            out = io.StringIO()
            with mock.patch.dict(os.environ, {"NO_COLOR": "1"}), \
                    contextlib.redirect_stdout(out):
                chat_view.read_or_open_note(note)
            rendered = out.getvalue()
            self.assertIn("# Solar Report", rendered)
            self.assertIn("╭", rendered)
            self.assertIn("+1.420 W", rendered)
            self.assertNotIn("```openui", rendered)

            # Interactive pager path passes -FRX so ANSI color survives in less
            tty = mock.Mock(isatty=lambda: True)
            with mock.patch.object(chat_view.sys, "stdout", tty), \
                    mock.patch.dict(os.environ, {}, clear=True), \
                    mock.patch.object(chat_view.shutil, "which", return_value="/usr/bin/less"), \
                    mock.patch.object(chat_view.subprocess, "run") as run_less:
                chat_view.read_or_open_note(note)
            run_less.assert_called_once()
            self.assertEqual(run_less.call_args.args[0], ["/usr/bin/less", "-FRX"])
            self.assertIn("╭", run_less.call_args.kwargs["input"])
            self.assertNotIn("```openui", run_less.call_args.kwargs["input"])

            # --copy path preserves the raw Markdown + OpenUI block verbatim
            with mock.patch.object(chat_view, "show_copy_status") as copy:
                chat_view.read_or_open_note(note, copy=True)
            copy.assert_called_once_with(raw_note)

    def test_snapshot_preserves_raw_openui_and_show_chat_fallback_renders_openui(self):
        from fluxibri import chat_view

        raw_answer = (
            "Übersicht:\n\n"
            "```openui\n"
            'Badge("Burst Ready", "ok")\n'
            "```"
        )
        history = {
            "turns": [{"turn_id": "t1", "at": 1.0, "user": "Status?", "assistant": raw_answer}],
            "notes": [],
        }

        # Pi snapshot JSONL keeps raw Markdown + OpenUI verbatim
        with tempfile.TemporaryDirectory() as tmp:
            snapshot_path = Path(tmp) / "chat.jsonl"
            chat_view._snapshot(snapshot_path, history["turns"], history["notes"], Path(tmp))
            entries = [json.loads(line) for line in snapshot_path.read_text(encoding="utf-8").splitlines()]
        assistant_entry = next(
            e for e in entries
            if e.get("type") == "message" and e["message"]["role"] == "assistant"
        )
        self.assertEqual(assistant_entry["message"]["content"][0]["text"], raw_answer)

        # Plain terminal view renders OpenUI cleanly
        client = mock.Mock()
        client.call.return_value = history
        out_plain = io.StringIO()
        with mock.patch.dict(os.environ, {"NO_COLOR": "1"}), \
                contextlib.redirect_stdout(out_plain):
            self.assertEqual(chat_view.show_chat(client, "s_123456789abc", plain=True), 0)
        self.assertIn("[ Burst Ready ]", out_plain.getvalue())
        self.assertNotIn("```openui", out_plain.getvalue())

        # Missing Pi binary falls back cleanly to OpenUI terminal rendering
        out_fallback = io.StringIO()
        with mock.patch.dict(os.environ, {"NO_COLOR": "1"}), \
                mock.patch.object(chat_view.subprocess, "call", side_effect=FileNotFoundError), \
                contextlib.redirect_stdout(out_fallback):
            self.assertEqual(chat_view.show_chat(client, "s_123456789abc"), 0)
        self.assertIn("[ Burst Ready ]", out_fallback.getvalue())
        self.assertNotIn("```openui", out_fallback.getvalue())

    def test_rust_parity_accepts_openui_lang_single_quotes_semicolons_and_aliases(self):
        raw = (
            "Summary:\n\n"
            "```openui-lang\n"
            "root = Stack(kpis, chart, tbl, note);\n"
            "kpis = MetricRow(Metric('Devices', 13, '+2', 'ok'), Metric('Mode', 'Solar', None, 'accent'));\n"
            "chart = BarChart('Power', bars=[Bar('edge', '15', '250', 'W', 'ok')]);\n"
            "tbl = Table(headers=['Node', 'Draw'], rows=[['edge', '15 W']]);\n"
            "note = Callout('Hint', body='All local.', tone='info')\n"
            "```"
        )
        segs = split_openui_segments(raw)
        self.assertEqual([s.kind for s in segs], ["markdown", "openui"])
        doc = parse_openui_block(segs[1].text)
        self.assertIsNotNone(doc)
        assert doc is not None
        self.assertIsInstance(doc.root, Stack)
        assert isinstance(doc.root, Stack)
        self.assertEqual(len(doc.root.children), 4)
        chart = doc.root.children[1]
        self.assertIsInstance(chart, BarChart)
        assert isinstance(chart, BarChart)
        self.assertEqual(chart.items[0].value, 15.0)
        self.assertEqual(chart.items[0].max_value, 250.0)


if __name__ == "__main__":
    unittest.main()
