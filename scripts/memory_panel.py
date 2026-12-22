#!/usr/bin/env python3
"""Compare legacy and provenance-aware memory recall on synthetic local files."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import json
from pathlib import Path
from statistics import median
import sys
from tempfile import TemporaryDirectory
from time import localtime, perf_counter, strftime


ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from harness.memory import Memory, est_tokens, recall_lines, tfidf_rank, words


DAY = 86400
NOW = 1_800_000_000
CORRECTION = NOW - 2 * DAY


@dataclass(frozen=True)
class Case:
    name: str
    query: str
    required: str = ""
    forbidden: str = ""
    kind: str = ""
    facts: tuple[dict, ...] = ()
    journal: tuple[dict, ...] = ()
    archive: tuple[dict, ...] = ()
    as_of: int | None = None
    context: bool = False
    once: bool = False
    budget: int = 512


def fact(text, valid_from=NOW - 5 * DAY, valid_to=None):
    return {"text": text, "valid_from": valid_from, "valid_to": valid_to,
            "source": "household-notes.md", "evidence": {
                "kind": "note", "ref": "household-notes.md", "quote": text,
            }}


def episode(prompt, summary=None, *, ts=NOW - 60):
    return {"kind": "ask", "ts": ts, "prompt": prompt, "summary": summary or prompt}


def cases():
    archive = episode("Solarregler Kennung ARCHIV-78414", ts=NOW - 90 * DAY)
    digest = {**episode("", "Tagesdigest: Solarregler ARCHIV-78414", ts=archive["ts"]),
              "kind": "digest", "digest": True, "archive": "journal-archive.jsonl",
              "day": strftime("%Y-%m-%d", localtime(archive["ts"])), "episodes": 1}
    corrections = (fact("Westtor Zugangscode ALPHA-17", valid_to=CORRECTION),
                   fact("Westtor Zugangscode BRAVO-44", valid_from=CORRECTION))
    high_overlap = ("Thermofühler Nivelliergerät Absperrventil Durchflussmesser "
                    "Rohrzange Druckanzeige Kalibrierung Manometer Sensor "
                    "Messlehre Lastprüfung Leitung Kugelhahn Kontrollmessung "
                    "Messschieber Zuleitung Ventil Flansch Dichtung Schaltplan")
    return (
        Case("confirmed-fact", "Vitrinenkapazität", "42 Gläser", kind="fact",
             facts=(fact("Vitrinenkapazität 42 Gläser"),)),
        Case("recent-episode", "Anschlusskabel", "Werkzeugwagen", kind="episode",
             journal=(episode("Anschlusskabel liegt im Werkzeugwagen"),)),
        Case("archival-detail", "Solarregler", "ARCHIV-78414", kind="episode",
             archive=(archive,), journal=({**digest, "summary": "Tagesdigest: Besprechung"},)),
        Case("archive-digest-dedup", "Solarregler", "ARCHIV-78414", kind="episode",
             archive=(archive, archive), journal=(digest, archive), once=True),
        Case("original-user-words", "Kannst du bitte nach dem Abholschalter sehen?", "LILA-904", kind="episode",
             journal=(episode("Abholschalter PIN LILA-904", "Schlüsselweitergabe dokumentiert"),)),
        Case("no-unrelated-context", "Erkläre bitte eine partielle Sonnenfinsternis.",
             facts=(fact("Keller Schlüsseldose BLAU-11"),), context=True),
        Case("current-correction", "Westtor Zugangscode", "BRAVO-44", "ALPHA-17",
             "fact", facts=corrections),
        Case("historical-correction", "Westtor Zugangscode", "ALPHA-17", "BRAVO-44",
             "fact", facts=corrections, as_of=CORRECTION - 1),
        Case("correction-boundary", "Westtor Zugangscode", "BRAVO-44", "ALPHA-17",
             "fact", facts=corrections, as_of=CORRECTION),
        Case("historical-answer-is-not-new-evidence", "Westtor Zugangscode", "BRAVO-44", "ALPHA-17",
             "fact", facts=corrections,
             journal=(episode("Suche in meinem Gedächtnis nach dem Westtor Zugangscode.",
                              "Der damalige Westtor Zugangscode war ALPHA-17."),)),
        Case("historical-episode-cutoff", "Werkbank", "FACH-A14", "FACH-B53", "episode",
             journal=(episode("Werkbank Zeichnung FACH-A14", ts=CORRECTION - 1),
                      episode("Werkbank Zeichnung FACH-B53", ts=CORRECTION + 1)),
             as_of=CORRECTION),
        Case("skip-oversized-episode", high_overlap, "Fach S12", kind="episode", budget=64,
             journal=(episode((high_overlap + " ") * 6),
                      episode("Thermofühler liegt in Fach S12"))),
        Case("summary-is-not-a-fact", "Ersatzschlüssel", "MODELL-77", kind="episode",
             journal=(episode("Wo liegt der Ersatzschlüssel?",
                              "Der Ersatzschlüssel liegt vermutlich im Fach MODELL-77."),)),
    )


def legacy_scores(memory, query):
    facts = [row["text"] for row in memory.facts_store.live()]
    return sorted(zip(tfidf_rank(query, [words(text) for text in facts]), facts),
                  key=lambda hit: -hit[0])


def baseline(memory, case):
    """Previous production selection, rendered using the original display format."""
    k = 4
    facts = legacy_scores(memory, case.query)
    if case.context:
        lines, used = [], 0
        for _, text in facts:
            line = "- " + text
            cost = est_tokens(line)
            if used + cost <= int(case.budget * 0.4):
                lines.append(line)
                used += cost
        recalls = recall_lines(memory.journal_store.load(), case.query, k=k,
                               max_tokens=case.budget - used, now=NOW)
        sections = ["\n".join([title, *content]) for title, content in
                    (("[global context]", lines), ("[recalled episodes]", recalls)) if content]
        return "\n\n".join(sections), [], True

    lines, kinds, available = [], [], case.budget
    for score, text in facts:
        if score <= 0 or len(lines) >= k:
            break
        cost = est_tokens(text)
        if cost <= available:
            lines.append(text)
            kinds.append("fact")
            available -= cost
    if len(lines) < k and available > 0:
        recalled = recall_lines(memory.journal_store.load(), case.query, k=k - len(lines),
                                max_tokens=available, now=NOW)
        lines.extend(recalled)
        kinds.extend(["episode"] * len(recalled))
    return "\n".join(lines), kinds, True


def candidate(memory, case):
    if case.context:
        return memory.context_block(case.query, budget_tokens=case.budget, k=4, now=NOW), [], True
    matches = memory.search_evidence(case.query, k=4, max_tokens=case.budget,
                                     as_of=case.as_of, now=NOW)
    lines = [match.render() for match in matches]
    return ("\n".join(lines), [match.kind for match in matches],
            all(match.reference and match.reference in line for match, line in zip(matches, lines)))


def passes(case, result):
    text, kinds, references_present = result
    if not case.required:
        return not text
    frequency = text.count(case.required)
    return (frequency >= 1 and (not case.once or frequency == 1)
            and (not case.forbidden or case.forbidden not in text)
            and (not case.kind or set(kinds) == {case.kind}) and references_present
            and len(text.encode("utf-8")) <= case.budget * 4)


def write_fixture(path, rows):
    if rows:
        Path(path).write_text("".join(json.dumps(row, ensure_ascii=False) + "\n" for row in rows),
                              encoding="utf-8")


def run_panel(timing=0):
    results = []
    times = {"baseline": [], "candidate": []}
    byte_counts = {"baseline": 0, "candidate": 0}
    with TemporaryDirectory(prefix="fluxibri-memory-panel-") as temporary:
        for case in cases():
            root = Path(temporary) / case.name
            root.mkdir()
            memory = Memory(str(root))
            write_fixture(memory.facts_path, case.facts)
            write_fixture(memory.journal_path, case.journal)
            write_fixture(memory.archive_path, case.archive)
            row = {"case": case.name}
            for name, run in (("baseline", baseline), ("candidate", candidate)):
                outcome = run(memory, case)
                row[name] = passes(case, outcome)
                byte_counts[name] += len(outcome[0].encode("utf-8"))
                for _ in range(timing):
                    started = perf_counter()
                    run(memory, case)
                    times[name].append((perf_counter() - started) * 1000)
            results.append(row)
    report = {"cases": results,
              "baseline_passed": sum(case["baseline"] for case in results),
              "candidate_passed": sum(case["candidate"] for case in results),
              "improved": [case["case"] for case in results if case["candidate"] and not case["baseline"]],
              "regressed": [case["case"] for case in results if case["baseline"] and not case["candidate"]],
              "candidate_failures": [case["case"] for case in results if not case["candidate"]]}
    report["recall_bytes"] = byte_counts
    report["recall_tokens_estimated"] = {name: (size + 3) // 4 for name, size in byte_counts.items()}
    report["measured_energy_wh"] = None
    if timing:
        report["median_ms"] = {name: round(median(values), 3) for name, values in times.items()}
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--timing", type=int, default=0, metavar="REPEATS",
                        help="Report median local latency from extra runs per case and arm.")
    args = parser.parse_args(argv)
    if args.timing < 0:
        parser.error("--timing must be nonnegative")
    report = run_panel(args.timing)
    print(json.dumps(report, ensure_ascii=False))
    return int(bool(report["regressed"] or report["candidate_failures"]))


if __name__ == "__main__":
    raise SystemExit(main())
