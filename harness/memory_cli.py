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
from fluxibri.memory_capsule import build_capsule
from fluxibri.memory_store import DEFAULT_DB_FILENAME, DEFAULT_SCOPE, MemoryStore, MemoryStoreError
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
from harness.memory_dream import consolidate_store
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


def _rpc_client(args, client=None):
    """Return a ControlClient unless an explicit standalone --memory-dir was requested."""
    if getattr(args, "memory_dir", None) is not None:
        return None
    if client is not None:
        return client
    sock = getattr(args, "socket", None) or default_socket()
    return ControlClient(Path(sock).expanduser(), timeout=10.0)


def _try_rpc(rpc, method, **params):
    """Call sessiond if reachable; return (True, result) or (False, None) on fallback."""
    if rpc is None:
        return False, None
    try:
        return True, rpc.call(method, **params)
    except ApiError as error:
        if error.code == "method_not_found":
            return False, None
        raise
    except (FileNotFoundError, ConnectionRefusedError, OSError):
        return False, None


def _open_standalone_store(memory_dir: Path) -> MemoryStore:
    return MemoryStore(memory_dir / DEFAULT_DB_FILENAME, legacy_dir=memory_dir, auto_migrate=True)


def _format_fact_row(fact: dict) -> str:
    fid = terminal_text(fact.get("fact_id") or "")
    scope = terminal_text(fact.get("scope") or DEFAULT_SCOPE)
    kind = terminal_text(fact.get("source_kind") or "")
    cat = terminal_text(fact.get("category") or "fact")
    pin = " [pinned]" if fact.get("pinned_carrier") else ""
    retired = " [retired]" if fact.get("valid_to") is not None else ""
    return f"{fid} ({scope} | {kind} | {cat}{pin}{retired}): {_literal(fact.get('text', ''))}"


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
    review.add_argument("--tasks-dir", type=Path, default=default_tasks_dir())
    export = modes.add_parser("export", help=t("memory_cli.help.export"))
    export.add_argument("directory", type=Path)
    search = modes.add_parser("search", help=t("memory_cli.help.search"))
    search.add_argument("query")
    search.add_argument("--as-of", help=t("memory_cli.help.as_of"))
    search.add_argument("--scope", default=DEFAULT_SCOPE)
    search.add_argument("--include-private", action="store_true")

    list_cmd = modes.add_parser("list", help="List stored memory facts.")
    list_cmd.add_argument("--scope", default=None)
    list_cmd.add_argument("--include-private", action="store_true")
    list_cmd.add_argument("--include-retired", action="store_true")
    list_cmd.add_argument("--category", default=None)
    list_cmd.add_argument("--limit", type=int, default=100)

    add_cmd = modes.add_parser("add", help="Add a provenanced memory fact.")
    add_cmd.add_argument("text")
    add_cmd.add_argument("--scope", default=DEFAULT_SCOPE)
    add_cmd.add_argument("--category", default="fact")
    add_cmd.add_argument("--source-kind", default="user_explicit")
    add_cmd.add_argument("--pin", action="store_true")

    pin_cmd = modes.add_parser("pin", help="Pin or unpin a fact in the Context Capsule.")
    pin_cmd.add_argument("fact_id")
    pin_cmd.add_argument("--unpin", action="store_true")

    forget_cmd = modes.add_parser("forget", help="Soft-tombstone (or hard-delete) a fact.")
    forget_cmd.add_argument("fact_id")
    forget_cmd.add_argument("--reason", default="")
    forget_cmd.add_argument("--hard-delete", action="store_true")

    undo_cmd = modes.add_parser("undo", help="Undo the latest or named reversible memory event.")
    undo_cmd.add_argument("--event-id", type=int, default=None)

    inspect_cmd = modes.add_parser("inspect", help="Inspect capsule health or fact provenance.")
    inspect_cmd.add_argument("--fact-id", default=None)
    inspect_cmd.add_argument("--scope", default=DEFAULT_SCOPE)
    inspect_cmd.add_argument("--include-private", action="store_true")
    inspect_cmd.add_argument("--json", action="store_true", dest="as_json")

    capsule_cmd = modes.add_parser("capsule", help="Print the sealed Context Capsule.")
    capsule_cmd.add_argument("--scope", default=DEFAULT_SCOPE)
    capsule_cmd.add_argument("--include-private", action="store_true")
    capsule_cmd.add_argument("--query", default="")
    capsule_cmd.add_argument("--json", action="store_true", dest="as_json")

    dream_cmd = modes.add_parser("dream", help="Run or roll back snapshot-backed memory consolidation.")
    dream_cmd.add_argument("--rollback", nargs="?", const="", default=None, metavar="SNAPSHOT_ID")
    dream_cmd.add_argument("--reason", default="")

    for mode in (review, export, search, list_cmd, add_cmd, pin_cmd,
                 forget_cmd, undo_cmd, inspect_cmd, capsule_cmd, dream_cmd):
        mode.add_argument("--memory-dir", type=Path)
        mode.add_argument("--socket", type=Path, default=default_socket(), help=argparse.SUPPRESS)

    args = parser.parse_args(argv)
    if args.action == "review" and args.turn is not None and args.session is None:
        review.error(t("memory_cli.help.turn_needs_session"))
    # Resolve the shared default from the checkout, even through a symlinked launcher.
    memory_dir = args.memory_dir.expanduser() if args.memory_dir else repo_root() / Path(default_dir()).expanduser()
    rpc = _rpc_client(args, client=client)
    try:
        if args.action == "search":
            used_rpc, res = _try_rpc(
                rpc,
                "memory.facts.search",
                query=args.query,
                scope=args.scope,
                include_private=args.include_private,
                as_of=args.as_of,
                include_episodes=True,
            )
            if used_rpc:
                hits = res.get("hits") if isinstance(res, dict) else []
                lines = [
                    f"- [{terminal_text(h.get('fact_id') or h.get('episode_id') or '')} "
                    f"scope={terminal_text(h.get('scope') or '')} "
                    f"kind={terminal_text(h.get('source_kind') or h.get('item_kind') or '')}] "
                    f"{_literal(h.get('text', ''))}"
                    for h in hits
                ]
                print("\n".join(lines) or t("memory_cli.search_empty"))
                return 0
            mem = Memory(str(memory_dir))
            cutoff = memory_date(args.as_of) if args.as_of is not None else None
            hits = mem.search_evidence(args.query, as_of=cutoff)
            print("\n".join(terminal_text(hit.render()) for hit in hits) or t("memory_cli.search_empty"))
            return 0
        if args.action == "list":
            used_rpc, res = _try_rpc(
                rpc,
                "memory.facts.list",
                scope=args.scope,
                include_private=args.include_private,
                include_retired=args.include_retired,
                category=args.category,
                limit=args.limit,
            )
            if not used_rpc:
                with _open_standalone_store(memory_dir) as store:
                    res = store.list_facts(
                        scope=args.scope,
                        include_private=args.include_private,
                        include_retired=args.include_retired,
                        category=args.category,
                        limit=args.limit,
                    )
            facts = res.get("facts") or []
            if not facts:
                print("No memory facts found.")
            else:
                for fact in facts:
                    print(_format_fact_row(fact))
                print(f"Total: {res.get('total', len(facts))} | capsule_rev={terminal_text(res.get('capsule_rev', '')[:12])}")
            return 0
        if args.action == "add":
            used_rpc, res = _try_rpc(
                rpc,
                "memory.facts.add",
                text=args.text,
                scope=args.scope,
                category=args.category,
                source_kind=args.source_kind,
                pinned_carrier=True if args.pin else None,
            )
            if not used_rpc:
                with _open_standalone_store(memory_dir) as store:
                    res = store.add_fact(
                        args.text,
                        scope=args.scope,
                        category=args.category,
                        source_kind=args.source_kind,
                        pinned_carrier=True if args.pin else None,
                    )
            fact = res["fact"]
            print(f"Saved {terminal_text(fact['fact_id'])} (event={res.get('event_id')}, rev={terminal_text(res['capsule_rev'][:12])})")
            return 0
        if args.action == "pin":
            pinned = not args.unpin
            used_rpc, res = _try_rpc(rpc, "memory.facts.pin", fact_id=args.fact_id, pinned=pinned)
            if not used_rpc:
                with _open_standalone_store(memory_dir) as store:
                    res = store.pin_fact(args.fact_id, pinned=pinned)
            state = "Pinned" if res["pinned_carrier"] else "Unpinned"
            print(f"{state} {terminal_text(res['fact_id'])} (rev={terminal_text(res['capsule_rev'][:12])})")
            return 0
        if args.action == "forget":
            used_rpc, res = _try_rpc(
                rpc,
                "memory.forget",
                fact_id=args.fact_id,
                reason=args.reason,
                hard_delete=args.hard_delete,
            )
            if not used_rpc:
                with _open_standalone_store(memory_dir) as store:
                    res = store.forget_fact(args.fact_id, reason=args.reason, hard_delete=args.hard_delete)
            mode_label = "Purged" if res.get("hard_delete") else "Forgotten"
            print(f"{mode_label} {terminal_text(res['fact_id'])} (event={res.get('event_id')}, rev={terminal_text(res['capsule_rev'][:12])})")
            return 0
        if args.action == "undo":
            used_rpc, res = _try_rpc(rpc, "memory.undo", event_id=args.event_id)
            if not used_rpc:
                with _open_standalone_store(memory_dir) as store:
                    res = store.undo(event_id=args.event_id)
            print(
                f"Undid {terminal_text(res.get('undone_action', ''))} "
                f"(event={res.get('undone_event_id')}, rev={terminal_text(res['capsule_rev'][:12])})"
            )
            return 0
        if args.action == "inspect":
            used_rpc, res = _try_rpc(
                rpc,
                "memory.inspect",
                fact_id=args.fact_id,
                scope=args.scope,
                include_private=args.include_private,
            )
            if not used_rpc:
                with _open_standalone_store(memory_dir) as store:
                    res = store.inspect(
                        fact_id=args.fact_id,
                        scope=args.scope,
                        include_private=args.include_private,
                    )
            if args.as_json:
                print(json.dumps(res, ensure_ascii=False, indent=2))
            else:
                health = res.get("index_health") or {}
                print(
                    f"capsule_rev={terminal_text(res.get('capsule_rev', '')[:12])} "
                    f"live={health.get('facts_live', 0)} pinned={health.get('facts_pinned', 0)} "
                    f"mode={terminal_text(health.get('degraded_mode', 'fts5_only'))}"
                )
                if "fact" in res:
                    print(_format_fact_row(res["fact"]))
                    print(
                        f"quote_sha256_valid={res.get('quote_sha256_valid')} "
                        f"fact_id_valid={res.get('fact_id_valid')} "
                        f"lineage={len(res.get('lineage') or [])}"
                    )
            return 0
        if args.action == "capsule":
            used_rpc, res = _try_rpc(
                rpc,
                "capsule.get",
                scope=args.scope,
                include_private=args.include_private,
                query=args.query,
            )
            if not used_rpc:
                with _open_standalone_store(memory_dir) as store:
                    res = build_capsule(
                        store,
                        scope=args.scope,
                        include_private=args.include_private,
                        query=args.query,
                    )
            if args.as_json:
                print(json.dumps(res, ensure_ascii=False, indent=2))
            else:
                print(terminal_text(res.get("carrier_text", "")))
                residual_text = ((res.get("residual") or {}).get("residual_text")) or ""
                if residual_text:
                    print("\n" + terminal_text(residual_text))
            return 0
        if args.action == "dream":
            if args.rollback is not None:
                snap_id = args.rollback or None
                used_rpc, res = _try_rpc(
                    rpc, "memory.dream.rollback", snapshot_id=snap_id, reason=args.reason
                )
                if not used_rpc:
                    with _open_standalone_store(memory_dir) as store:
                        res = store.rollback_snapshot(snapshot_id=snap_id, reason=args.reason)
                print(
                    f"Rolled back to {terminal_text(res['snapshot_id'])} "
                    f"(rev={terminal_text(res['capsule_rev'][:12])})"
                )
            else:
                used_rpc, res = _try_rpc(rpc, "memory.dream.run")
                if not used_rpc:
                    with _open_standalone_store(memory_dir) as store:
                        res = consolidate_store(store)
                print(
                    f"Dream committed={res.get('committed')} merged={res.get('facts_merged', 0)} "
                    f"archived={res.get('episodes_archived', 0)} "
                    f"snapshot={terminal_text(res.get('snapshot_id', ''))} "
                    f"rev={terminal_text(res.get('capsule_rev', '')[:12])}"
                )
            return 0
        mem = Memory(str(memory_dir))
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
    except (ApiError, MemoryStoreError, OSError, OverflowError, ValueError) as error:
        print(t("memory_cli.failed", error=terminal_text(error)), file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print(t("memory_cli.interrupted"))
        return 130
