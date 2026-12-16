"""Advance one durable receipt extraction through the scheduler's Powergate client."""

from __future__ import annotations

from dataclasses import asdict
import json

from fluxibri.config import AUTO_TEXT_MODEL
from fluxibri.receipt_work import (Receipt, ReceiptError, STAGES, accept_receipt, compare,
                                   extraction_prompt, join_ready, new_checkpoint,
                                   release_attempt, source_version, start_attempt)
from fluxibri.tasks import receipt_checkpoint, write_queue_json
from fluxibri.ui_strings import t


def _load(path, version, sources):
    try:
        checkpoint = json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError:
        return new_checkpoint(version)
    except ValueError:
        raise ReceiptError(t("receipts.changed")) from None
    if (not isinstance(checkpoint, dict) or checkpoint.get("version") != version
            or not isinstance(checkpoint.get("stages"), list) or len(checkpoint["stages"]) != STAGES):
        raise ReceiptError(t("receipts.changed"))
    for source, row in zip(sources, checkpoint["stages"]):
        if (not isinstance(row, dict) or row.get("state") not in ("active", "pending", "accepted")
                or type(row.get("attempt")) is not int or row["attempt"] < 0
                or (row["state"] != "pending" and row["attempt"] == 0)):
            raise ReceiptError(t("receipts.changed"))
        if row["state"] == "accepted":
            Receipt.parse(json.dumps(row.get("receipt")), source)
    return checkpoint


def _amount(cents):
    return f"{cents // 100}.{cents % 100:02d}"


def _comparison(checkpoint):
    receipts = [Receipt(**stage["receipt"]) for stage in checkpoint["stages"]]
    result = compare(*receipts)
    lines = [t("receipts.total", amount=_amount(result["total_cents"]), currency=result["currency"]),
             t("receipts.first_due", due=result["first_due"], receipts=", ".join(result["first_receipts"])),
             ""]
    lines.extend(t("receipts.result_row", issuer=row.issuer, id=row.receipt_id,
                   amount=_amount(row.amount_cents), currency=row.currency, due=row.due)
                 for row in receipts)
    models = list(dict.fromkeys(row.get("model", "") for row in checkpoint["stages"] if row.get("model")))
    return {"answer": "\n".join(lines), "comparison": result, "model": ", ".join(models),
            "tier": checkpoint["stages"][-1].get("tier", ""),
            "outcome": "complete"}


def _work(tasks_dir, task_id, task):
    sources = task.get("sources")
    version = source_version(sources)
    if task.get("version") != version:
        raise ReceiptError(t("receipts.changed"))
    path = receipt_checkpoint(tasks_dir, task_id)
    return path, sources, version, _load(path, version, sources)


def recover_receipts(tasks_dir, task_id, task):
    """Rebuild a missing publication from a complete, durable checkpoint."""
    if not receipt_checkpoint(tasks_dir, task_id).exists():
        return None
    _, _, _, checkpoint = _work(tasks_dir, task_id, task)
    return _comparison(checkpoint) if join_ready(checkpoint) else None


def advance_receipts(client, tasks_dir, task_id, task):
    """Dispatch one attempt while the scheduler owns the queue lock."""
    path, sources, version, checkpoint = _work(tasks_dir, task_id, task)
    if join_ready(checkpoint):
        return _comparison(checkpoint)

    stage = next(index for index, row in enumerate(checkpoint["stages"]) if row["state"] != "accepted")
    checkpoint = start_attempt(checkpoint, stage)
    attempt = checkpoint["stages"][stage]["attempt"]
    write_queue_json(path, checkpoint)
    try:
        reply = client.chat(extraction_prompt(sources[stage]), model=AUTO_TEXT_MODEL,
                            headers={"X-Job-Class": "background", "X-Required-Tier": "large"})
        if reply.get("finish_reason") != "stop":
            raise ReceiptError(t("receipts.invalid"))
        receipt = Receipt.parse(reply.get("answer"), sources[stage])
    except (OSError, ValueError):
        write_queue_json(path, release_attempt(checkpoint, stage, attempt, version))
        raise

    accepted = accept_receipt(checkpoint, stage, attempt, version, asdict(receipt))
    if accepted is checkpoint:
        return None
    accepted["stages"][stage]["model"] = str(reply.get("model") or "")
    accepted["stages"][stage]["tier"] = str(reply.get("tier") or "")
    write_queue_json(path, accepted)
    return _comparison(accepted) if join_ready(accepted) else None
