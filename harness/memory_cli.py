"""Review local evidence before adding it to the household's durable memory."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import stat
import sys
import urllib.error

from fluxibri.api import ApiError, ControlClient
from fluxibri.chat_view import notes_dir
from fluxibri.config import default_gate_url, default_socket, default_tasks_dir, repo_root
from fluxibri.presentation import explain_power_reason, format_wait
from fluxibri.ui_strings import t
from harness.memory import Memory, default_dir, memory_date
from harness.memory_compiler import (
    MAX_SOURCE_CHARS,
    Evidence,
    commit_review,
    compile_review,
    validate_review,
)
from harness.scheduler import local_review_gate


_MAX_NOTE_BYTES = 16 * 1024
_MAX_RESULT_BYTES = 64 * 1024


def terminal_text(text):
    """Keep terminal commands and invisible formatting inert in displayed data."""
    return "".join(ch if ch.isprintable() else ascii(ch)[1:-1] for ch in str(text))


def _literal(text):
    return terminal_text(json.dumps(text, ensure_ascii=False))


def _read_named_file(root, name, suffix, limit):
    if not name or Path(name).name != name or "\\" in name or not name.endswith(suffix):
        raise ValueError(t("memory_cli.filename_suffix", suffix=suffix))
    directory = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
    try:
        fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
    finally:
        os.close(directory)
    with os.fdopen(fd, "rb") as handle:
        if not stat.S_ISREG(os.fstat(handle.fileno()).st_mode):
            raise ValueError(t("memory_cli.source_must_be_file"))
        data = handle.read(limit + 1)
    if len(data) > limit:
        raise ValueError(t("memory_cli.source_too_large"))
    return data.decode("utf-8")


def _note_evidence(name):
    if name and not name.endswith(".md"):
        name += ".md"
    text = _read_named_file(notes_dir(), name, ".md", _MAX_NOTE_BYTES)
    if len(text) > MAX_SOURCE_CHARS:
        raise ValueError(t("memory_cli.note_too_long", chars=MAX_SOURCE_CHARS))
    return [Evidence("note", name, text)]


def _session_evidence(client, session_id, turn_id):
    history = client.call("session.history", session_id=session_id)
    if (not isinstance(history, dict) or history.get("session_id") != session_id
            or not isinstance(history.get("turns"), list)):
        raise ValueError(t("memory_cli.history_missing"))
    turns = [history.get("unanswered"), *reversed(history["turns"])]
    sources = {}
    for turn in turns:
        if not isinstance(turn, dict):
            continue
        ident, user = turn.get("turn_id"), turn.get("user")
        if (isinstance(ident, str) and ident and (turn_id is None or turn_id == ident)
                and isinstance(user, str) and user.strip()):
            sources.setdefault(ident, Evidence("turn", f"{session_id}/{ident}", user))
    if not sources:
        raise ValueError(t("memory_cli.no_such_turn"))
    return list(sources.values())


def _task_proposals(root, result):
    stem = result.removesuffix(".json")
    name = stem + ".json"
    try:
        data = _read_named_file(root / "results", name, ".json", _MAX_RESULT_BYTES)
    except FileNotFoundError:
        if result.endswith(".json") or len(stem) >= 3 or not (stem.isascii() and stem.isdecimal()):
            raise
        name = stem.zfill(3) + ".json"
        data = _read_named_file(root / "results", name, ".json", _MAX_RESULT_BYTES)
    try:
        row = json.loads(data)
    except RecursionError:
        raise ValueError(t("memory_cli.result_nested")) from None
    finished_at = row.get("finished_at") if isinstance(row, dict) else None
    if (type(finished_at) not in (int, float) or not 0 < finished_at < float("inf")
            or row.get("task") != name or row.get("kind") != "reflect"
            or "memory_proposals" not in row):
        raise ValueError(t("memory_cli.result_not_finished"))
    proposals = validate_review(row["memory_proposals"])
    if any(proposal["evidence"]["kind"] != "episode" for proposal in proposals):
        raise ValueError(t("memory_cli.result_foreign_evidence"))
    return proposals


def _generate(gate, prompt):
    power = gate.power()
    decision = power.get("decision") if isinstance(power, dict) else None
    if not isinstance(decision, dict):
        raise ValueError(t("memory_cli.decision_invalid"))
    if decision.get("allowed") is not True:
        reason = explain_power_reason(str(decision.get("reason") or power.get("error") or ""))
        seconds = decision.get("retry_after_s")
        wait = format_wait(seconds) if type(seconds) in (int, float) and 0 < seconds <= 86_400 else ""
        retry = t("memory_cli.retry", wait=wait) if wait else ""
        raise ValueError(t("memory_cli.not_released", reason=reason, retry=retry))
    result = gate.chat(prompt, headers={"X-Required-Tier": "large"})
    finish = result.get("finish_reason")
    if finish == "length":
        raise ValueError(t("memory_cli.length"))
    if (finish not in (None, "stop") or not isinstance(result.get("answer"), str)
            or not result["answer"].strip()):
        raise ValueError(t("memory_cli.incomplete"))
    return result["answer"]


def _approve(memory, proposals):
    if not proposals:
        print(t("memory_cli.none"))
        return 0
    interactive = sys.stdin.isatty() and sys.stdout.isatty()
    if not interactive:
        print(t("memory_cli.not_interactive"))
    accepted = 0
    for index, proposal in enumerate(proposals, 1):
        change = proposal["change"]
        evidence = proposal["evidence"]
        replaces = proposal["replaces"]
        label = t("memory_cli.change.%s" % change)
        print(t("memory_cli.proposal", index=index, count=len(proposals), label=label))
        if replaces:
            print(t("memory_cli.existing", text=_literal(replaces["text"])))
        print(t("memory_cli.proposed", text=_literal(proposal["text"])))
        role = t("memory_cli.role." + evidence["kind"])
        print(t("memory_cli.evidence", role=role, ref=_literal(evidence["ref"])))
        print(t("memory_cli.quote", quote=_literal(evidence["quote"])))
        if not interactive:
            continue
        confirmation = "%s %d" % (t("memory_cli.replace") if replaces else
                                  t("memory_cli.save"), index)
        try:
            answer = input(t("memory_cli.confirm", what=confirmation))
        except EOFError:
            break
        except KeyboardInterrupt:
            print(t("memory_cli.stopped", count=accepted))
            return 130
        answer = answer.strip().lower()
        if answer == "q":
            break
        legacy_confirmation = f"{'ersetzen' if replaces else 'speichern'} {index}"
        if answer not in (confirmation, legacy_confirmation):
            continue
        try:
            saved = commit_review(memory, proposal)
        except ValueError as error:
            print(t("memory_cli.deferred", error=terminal_text(error)), file=sys.stderr)
            continue
        if saved:
            accepted += 1
            print(t("memory_cli.saved"))
    print(t("memory_cli.saved_total", count=accepted))
    return 0


def main(argv=None, *, client=None):
    parser = argparse.ArgumentParser(prog="fluxibri memory",
                                     description=t("memory_cli.help.command"))
    modes = parser.add_subparsers(dest="action", required=True)
    review = modes.add_parser("review", help=t("memory_cli.help.review"))
    source = review.add_mutually_exclusive_group(required=True)
    source.add_argument("--session", metavar="SID", help=t("memory_cli.help.session"))
    source.add_argument("--note", metavar="NAME", help=t("memory_cli.help.note"))
    source.add_argument("--task", metavar="ID", help=t("memory_cli.help.task"))
    review.add_argument("--turn", metavar="ID", help=t("memory_cli.help.turn"))
    review.add_argument("--socket", type=Path, default=default_socket(), help=argparse.SUPPRESS)
    review.add_argument("--tasks-dir", type=Path, default=default_tasks_dir())
    export = modes.add_parser("export", help=t("memory_cli.help.export"))
    export.add_argument("directory", type=Path)
    search = modes.add_parser("search", help=t("memory_cli.help.search"))
    search.add_argument("query")
    search.add_argument("--as-of", help=t("memory_cli.help.as_of"))
    for mode in (review, export, search):
        mode.add_argument("--memory-dir", type=Path)
    args = parser.parse_args(argv)
    if args.action == "review" and args.turn is not None and args.session is None:
        review.error(t("memory_cli.help.turn_needs_session"))
    # Resolve the shared default from the checkout, even through a symlinked launcher.
    memory_dir = args.memory_dir.expanduser() if args.memory_dir else repo_root() / Path(default_dir()).expanduser()
    mem = Memory(str(memory_dir))
    try:
        if args.action == "search":
            cutoff = memory_date(args.as_of) if args.as_of is not None else None
            hits = mem.search_evidence(args.query, as_of=cutoff)
            print("\n".join(terminal_text(hit.render()) for hit in hits) or t("memory_cli.search_empty"))
            return 0
        if args.action == "export":
            from harness.memory_okf import export_okf
            count = export_okf(mem, args.directory.expanduser())
            print(t("memory_cli.exported", count=count))
            return 0
        if args.task is not None:
            proposals = _task_proposals(args.tasks_dir.expanduser(), args.task)
        else:
            if args.session is not None:
                session_client = client if client is not None else ControlClient(args.socket.expanduser())
                evidence = _session_evidence(session_client, args.session, args.turn)
            else:
                evidence = _note_evidence(args.note)
            gate = local_review_gate(default_gate_url(), timeout=30)
            print(t("memory_cli.preparing"), flush=True)
            proposals = compile_review(mem, evidence, lambda prompt: _generate(gate, prompt))
        return _approve(mem, proposals)
    except urllib.error.HTTPError as error:
        with error:
            print(t("memory_cli.http_error", code=error.code), file=sys.stderr)
        return 1
    except (ApiError, OSError, OverflowError, ValueError) as error:
        print(t("memory_cli.failed", error=terminal_text(error)), file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print(t("memory_cli.interrupted"))
        return 130
