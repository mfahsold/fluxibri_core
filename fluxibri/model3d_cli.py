"""Local terminal adapters for the shared 3D task API."""

import argparse
import base64
import json
import os
from pathlib import Path
import tempfile
from uuid import uuid4

from .api import ApiError, ControlClient
from .config import default_socket
from .terminal import read_text, saved_text
from .ui_strings import t


def submit(client, prompt, reference=None, request_id=None, session_id=None):
    payload = {"kind": "model3d", "prompt": prompt, "request_id": request_id or uuid4().hex}
    if reference:
        payload["image_path"] = str(Path(reference).expanduser().absolute())
    if session_id:
        payload["session_id"] = session_id
    return client.call("task.create", **payload)


def export(client, task_id, artifact, output):
    target = Path(output).expanduser()
    offset = 0
    staging = None
    try:
        with tempfile.NamedTemporaryFile(prefix=".fluxibri-export-", dir=target.parent, delete=False) as handle:
            staging = Path(handle.name)
            while True:
                chunk = client.call("task.artifact", id=task_id, artifact=artifact, offset=offset)
                data = base64.b64decode(chunk["data"], validate=True)
                end = offset + len(data)
                next_offset = chunk.get("next_offset")
                if next_offset is None and end != chunk["size"] or next_offset is not None and (
                    next_offset != end or end <= offset or end >= chunk["size"]
                ):
                    raise ValueError(t("model3d.invalid_artifact"))
                handle.write(data)
                if next_offset is None:
                    break
                offset = next_offset
            handle.flush()
            os.fsync(handle.fileno())
        os.link(staging, target)
    finally:
        if staging:
            staging.unlink(missing_ok=True)
    return {"id": task_id, "artifact": artifact, "output": str(target), "size": end}


def show(row):
    print(t("model3d.task", id=row["id"], state=t("model3d.state." + row["state"])))
    if row.get("error"):
        print(saved_text(row["error"]))
    if row.get("retry_at"):
        from datetime import datetime
        retry = datetime.fromtimestamp(row["retry_at"]).astimezone().strftime("%H:%M:%S")
        print(t("model3d.retry_at", time=retry))
    if row.get("artifacts"):
        names = ", ".join(item["name"] for item in row["artifacts"])
        print(t("model3d.artifacts", names=names))


def main(argv):
    parser = argparse.ArgumentParser(prog="fluxibri 3d", description=t("model3d.help"))
    parser.add_argument("--socket", type=Path, default=default_socket())
    parser.add_argument("--json", action="store_true", help=t("model3d.json"))
    commands = parser.add_subparsers(dest="action", required=True)
    create = commands.add_parser("create", help=t("model3d.create_help"))
    create.add_argument("prompt")
    create.add_argument("--reference", type=Path)
    create.add_argument("--request-id")
    commands.add_parser("list", help=t("model3d.list_help"))
    for name in ("status", "cancel", "retry", "share", "unshare", "export"):
        command = commands.add_parser(name, help=t("model3d." + name + "_help"))
        command.add_argument("id")
        if name == "export":
            command.add_argument("artifact", choices=("model", "preview", "source"))
            command.add_argument("output", type=Path)
    options = parser.parse_args(argv)
    client = ControlClient(options.socket.expanduser(), timeout=20)
    try:
        action = options.action
        if action == "create":
            result = submit(client, options.prompt, options.reference, options.request_id)
        elif action == "list":
            result = client.call("task.list").get("model3d", [])
        elif action == "export":
            result = export(client, options.id, options.artifact, options.output)
        elif action in {"share", "unshare"}:
            result = client.call("task.share", id=options.id, shared=action == "share")
        else:
            method = "task.get" if action == "status" else "task." + action
            result = client.call(method, id=options.id)
    except (ApiError, OSError, ConnectionError, ValueError) as error:
        parser.exit(1, str(error) + "\n")
    if options.json:
        print(json.dumps(result, ensure_ascii=False))
    elif action == "list":
        for row in result:
            show(row)
        if not result:
            print(t("model3d.empty"))
    elif action == "export":
        print(t("model3d.exported", path=result["output"]))
    else:
        show(result)
    return 0


def menu(client, session_id=""):
    rows = client.call("task.list").get("model3d", [])[:10]
    for index, row in enumerate(rows, 1):
        print(f"[{index}] ", end="")
        show(row)
    choice = read_text(t("model3d.menu")).strip().lower()
    if choice == "n":
        prompt = read_text(t("model3d.prompt")).strip()
        if not prompt:
            return 0
        reference = read_text(t("model3d.reference")).strip()
        show(submit(client, prompt, reference, session_id=session_id))
        return 0
    if not choice.isdigit() or len(choice) > 2 or not 1 <= int(choice) <= len(rows):
        return 0
    task_id = rows[int(choice) - 1]["id"]
    row = client.call("task.get", id=task_id)
    show(row)
    choice = read_text(t("model3d.actions")).strip().lower()
    if choice in {"r", "c", "s"}:
        action = {"r": "retry", "c": "cancel", "s": "share"}[choice]
        if choice == "s":
            row = client.call("task.share", id=task_id, shared=not row["shared"])
        else:
            row = client.call("task." + action, id=task_id)
        show(row)
    elif choice == "e" and row.get("artifacts"):
        artifact = read_text(t("model3d.artifact")).strip().lower()
        output = read_text(t("model3d.destination")).strip()
        if artifact and output:
            result = export(client, task_id, artifact, output)
            print(t("model3d.exported", path=result["output"]))
    return 0
