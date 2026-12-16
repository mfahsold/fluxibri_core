"""Private, durable 3D task and artifact records shared by local clients."""

import base64
from contextlib import contextmanager
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import stat
import subprocess
import sys
import tempfile
import time

from .tasks import write_queue_json

ID = re.compile(r"m3-[0-9a-f]{24}\Z")
REQUEST_ID = re.compile(r"[A-Za-z0-9._-]{1,128}\Z")
MAX_UPLOAD = 16 * 1024 * 1024
MAX_REFERENCE = 768 * 1024
MAX_SOURCE = 128 * 1024
MAX_PREVIEW = 2 * 1024 * 1024
MAX_MODEL = 4 * 1024 * 1024
# A multiple of three lets MCP join the base64 chunks into one resource.
CHUNK = 384 * 1024
FINISHED = frozenset({"finished", "failed", "cancelled"})
ARTIFACTS = {
    "source": ("source.py", "text/x-python", MAX_SOURCE),
    "preview": ("asset/preview.png", "image/png", MAX_PREVIEW),
    "model": ("asset/model.glb", "model/gltf-binary", MAX_MODEL),
}


def set_state(row, state):
    if row["state"] != state or "state_since" not in row:
        row["state"] = state
        row["state_since"] = time.time()


def open_regular(path):
    """Keep FIFOs, symlinks and devices out of the media and artifact APIs."""
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    handle = os.fdopen(fd, "rb")
    if not stat.S_ISREG(os.fstat(fd).st_mode):
        handle.close()
        raise ValueError("Expected a regular file.")
    return handle


def image_dimensions(data):
    if data.startswith(b"\x89PNG\r\n\x1a\n") and data[8:16] == b"\x00\x00\x00\rIHDR" and len(data) >= 33:
        return "png", int.from_bytes(data[16:20], "big"), int.from_bytes(data[20:24], "big")
    if data.startswith(b"\xff\xd8"):
        offset = 2
        while offset + 4 <= len(data) and data[offset] == 255:
            marker = data[offset + 1]
            if marker == 255:
                offset += 1
                continue
            size = int.from_bytes(data[offset + 2:offset + 4], "big")
            if size < 2 or offset + 2 + size > len(data) or marker in (0xDA, 0xD9):
                break
            if marker in (0xC0, 0xC1, 0xC2) and size >= 8:
                height = int.from_bytes(data[offset + 5:offset + 7], "big")
                width = int.from_bytes(data[offset + 7:offset + 9], "big")
                return "jpeg", width, height
            offset += 2 + size
    raise ValueError("Choose a PNG or JPEG reference image.")


def stage_image(folder, path):
    if not isinstance(path, str) or not path or "\0" in path or not Path(path).is_absolute():
        raise ValueError("Select a local reference image.")
    with open_regular(path) as handle:
        data = handle.read(MAX_UPLOAD + 1)
    if len(data) > MAX_UPLOAD:
        raise ValueError("The reference image exceeds 16 MiB.")
    format_name, width, height = image_dimensions(data)
    if not (width and height and width * height <= 48_000_000):
        raise ValueError("The reference image dimensions are unsupported.")
    if sys.platform == "darwin":
        # Decode and re-encode the staged bytes. The original path never reaches a worker.
        original = folder / ("input." + format_name)
        original.write_bytes(data)
        resized = folder / "reference.jpg"
        try:
            subprocess.run(["/usr/bin/sips", "-Z", "512", "-s", "format", "jpeg", str(original),
                            "--out", str(resized)], check=True, timeout=8, stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL)
            if resized.stat().st_size > MAX_REFERENCE:
                raise ValueError("The reference image exceeds the transfer limit.")
            return resized.name
        except (OSError, subprocess.SubprocessError) as error:
            raise ValueError("The reference image could not be prepared.") from error
        finally:
            original.unlink(missing_ok=True)
    if max(width, height) > 512 or len(data) > MAX_REFERENCE:
        raise ValueError("Use a reference image of at most 512 pixels per side.")
    reference = folder / ("reference." + format_name)
    reference.write_bytes(data)
    return reference.name


class Model3DTasks:
    def __init__(self, tasks_dir):
        self.root = Path(tasks_dir).resolve() / ".model3d"

    @contextmanager
    def lock(self):
        self.root.mkdir(parents=True, exist_ok=True, mode=0o700)
        fd = os.open(self.root, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            fcntl.flock(fd, fcntl.LOCK_EX)
            yield
        finally:
            os.close(fd)

    def directory(self, task_id):
        if not isinstance(task_id, str) or not ID.fullmatch(task_id):
            raise ValueError("Invalid 3D task ID.")
        return self.root / task_id

    def read(self, task_id):
        try:
            with open_regular(self.directory(task_id) / "task.json") as handle:
                return json.load(handle)
        except FileNotFoundError:
            raise KeyError("No such 3D task.") from None

    def write(self, row):
        write_queue_json(self.directory(row["id"]) / "task.json", row)

    def create(self, prompt, image_path=None, request_id=None, session_id=""):
        if not isinstance(prompt, str) or not 1 <= len(prompt.strip()) <= 4000:
            raise ValueError("Describe the 3D object in up to 4000 characters.")
        if request_id is not None and (not isinstance(request_id, str) or not REQUEST_ID.fullmatch(request_id)):
            raise ValueError("Invalid request ID.")
        if image_path is not None and (not isinstance(image_path, str) or not image_path):
            raise ValueError("Select a local reference image.")
        identifier = (hashlib.sha256(request_id.encode()).hexdigest()[:24]
                      if request_id else secrets.token_hex(12))
        task_id = "m3-" + identifier
        created_at = time.time()
        row = {"id": task_id, "kind": "model3d", "state": "queued", "prompt": prompt.strip(),
               "created_at": created_at, "state_since": created_at, "shared": False, "session_id": session_id}
        with self.lock():
            if self.directory(task_id).exists():
                return self.repeat(task_id, row, image_path)
        with tempfile.TemporaryDirectory(prefix=".submit-", dir=self.root) as staging:
            folder = Path(staging)
            if image_path is not None:
                row["reference"] = stage_image(folder, image_path)
            write_queue_json(folder / "task.json", row)
            with self.lock():
                if self.directory(task_id).exists():
                    return self.repeat(task_id, row, image_path)
                folder.rename(self.directory(task_id))
        return self.public(row)

    def repeat(self, task_id, proposed, image_path):
        row = self.read(task_id)
        if (row["prompt"] != proposed["prompt"] or row["session_id"] != proposed["session_id"]
                or bool(row.get("reference")) != (image_path is not None)):
            raise ValueError("Request ID belongs to another 3D submission.")
        return self.public(row)

    def entries(self):
        rows = []
        for path in self.root.glob("m3-*/task.json"):
            try:
                rows.append(self.read(path.parent.name))
            except (OSError, ValueError, KeyError):
                continue
        return sorted(rows, key=lambda row: row["created_at"])

    def artifact_info(self, row):
        task_dir = self.directory(row["id"])
        artifacts = []
        for key, (relative, mime, limit) in ARTIFACTS.items():
            if key != "source" and row["state"] != "finished":
                continue
            try:
                with open_regular(task_dir / relative) as handle:
                    size = os.fstat(handle.fileno()).st_size
            except (OSError, ValueError):
                continue
            if 0 < size <= limit:
                artifacts.append({"id": key, "name": Path(relative).name, "mime": mime, "size": size})
        return artifacts

    def public(self, row, *, shared_only=False):
        if shared_only and not row["shared"]:
            raise KeyError("No shared 3D task with that ID.")
        result = {key: row[key] for key in ("id", "kind", "state", "created_at", "state_since", "retry_at",
                                            "error", "model", "shared") if key in row}
        if not shared_only:
            result.update(prompt=row["prompt"], session_id=row["session_id"],
                          reference_attached=bool(row.get("reference")))
        result["artifacts"] = self.artifact_info(row)
        return result

    def artifact(self, task_id, artifact, offset, *, shared_only=False):
        if type(offset) is not int or offset < 0 or not isinstance(artifact, str):
            raise ValueError("Invalid artifact request.")
        self.read(task_id)
        with self.lock():
            row = self.public(self.read(task_id), shared_only=shared_only)
            info = next((item for item in row["artifacts"] if item["id"] == artifact), None)
            if info is None or offset > info["size"]:
                raise KeyError("Artifact unavailable.")
            with open_regular(self.directory(task_id) / ARTIFACTS[artifact][0]) as handle:
                handle.seek(offset)
                data = handle.read(CHUNK)
        end = offset + len(data)
        return {**info, "data": base64.b64encode(data).decode("ascii"),
                "next_offset": end if end < info["size"] else None}

    def claim(self, task_id):
        with self.lock():
            row = self.read(task_id)
            if row["state"] in FINISHED or row.get("retry_at", 0) > time.time():
                return None
            row["attempt"] = secrets.token_hex(12)
            self.write(row)
            return row

    def advance(self, task_id, attempt, state, *, error=None, retry_at=None, model=None, publish=None):
        """Persist a phase change only while its task still owns the work."""
        with self.lock():
            row = self.read(task_id)
            if row["state"] in FINISHED or row.get("attempt") != attempt:
                return False
            if publish is not None:
                publish(self.directory(task_id))
            for key, value in (("error", error), ("retry_at", retry_at), ("model", model)):
                if value is not None:
                    row[key] = value
                elif key != "model":
                    row.pop(key, None)
            set_state(row, state)
            self.write(row)
            return True

    def change(self, task_id, action, shared=None):
        with self.lock():
            row = self.read(task_id)
            if action == "share":
                if type(shared) is not bool:
                    raise ValueError("Specify whether the 3D task may be shared.")
                row["shared"] = shared
            elif action == "cancel" and row["state"] not in FINISHED:
                set_state(row, "cancelled")
                row.pop("attempt", None)
                row.pop("retry_at", None)
                row.pop("error", None)
            elif action == "retry":
                if row["state"] not in {"failed", "cancelled", "waiting_for_worker", "waiting_for_power"}:
                    raise ValueError("This 3D task is not waiting for a retry.")
                directory = self.directory(task_id)
                # A verified source survives either a render failure or cancellation.
                set_state(row, "source_ready" if (directory / "source.py").is_file() else "queued")
                row.pop("attempt", None)
                row.pop("retry_at", None)
                row.pop("error", None)
            self.write(row)
            return self.public(row)
