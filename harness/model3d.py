"""Run one durable 3D task through Powergate and an optional isolated renderer."""

import ast
import base64
import binascii
import fcntl
import ipaddress
import json
import os
from pathlib import Path
import re
import shutil
import signal
import socket
import struct
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

from fluxibri.config import DEFAULT_MODEL3D_INFERENCE_TIMEOUT_S, DEFAULT_MODEL3D_MAX_TOKENS
from fluxibri.model3d import (FINISHED, MAX_MODEL, MAX_PREVIEW, MAX_REFERENCE, MAX_SOURCE,
                              Model3DTasks, image_dimensions, open_regular)
from fluxibri.pipeline import Pipeline, Step
from fluxibri.tasks import write_queue_json
from fluxibri.ui_strings import t

HEADER = {"task": "generate", "lang": "sand3d", "version": "1.x.x", "form": "parts", "joints": False}
SYSTEM_PROMPT = "You are a Sandflow 3D model."
RENDER_TIMEOUT = 180
POLL_INTERVAL = 5
MAX_RENDER_REPLY = 10 * 1024 * 1024


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def gate_base(url):
    parsed = urllib.parse.urlsplit(url)
    if (parsed.scheme not in {"http", "https"} or parsed.hostname not in {"localhost", "127.0.0.1", "::1"}
            or parsed.username or parsed.query or parsed.fragment or parsed.path not in {"", "/", "/v1", "/v1/"}):
        raise ValueError("3D work requires a local Powergate.")
    base = url.rstrip("/")
    return base[:-3] if base.endswith("/v1") else base


def render_endpoint(url):
    parsed = urllib.parse.urlsplit(url.strip())
    host = (parsed.hostname or "").lower()
    try:
        ip = ipaddress.ip_address(host)
        private = ip.is_loopback or ip.is_private or ip.is_link_local
    except ValueError:
        private = host == "localhost" or host.endswith((".local", ".lan", ".home", ".home.arpa", ".internal"))
    if (parsed.scheme not in {"http", "https"} or not private
            or parsed.username is not None or parsed.password is not None
            or parsed.query or parsed.fragment):
        raise ValueError("3D render worker must be a private HTTP(S) URL.")
    path = parsed.path.rstrip("/")
    if path not in {"", "/v1/renders"}:
        raise ValueError("3D render worker URL must be an origin or /v1/renders.")
    origin = urllib.parse.urlunsplit((parsed.scheme, parsed.netloc, "", "", ""))
    return origin + "/v1/renders"


def local_http():
    return urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def route_message(error):
    if error in ("power", "power_budget", "power_busy"):
        return "waiting_for_power", t("model3d.detail." + error)
    if error == "model_loading":
        return "waiting_for_worker", t("model3d.detail.model_loading")
    if error in ("capacity", "busy", "context_unavailable"):
        return "waiting_for_worker", t("model3d.detail.capacity")
    return "waiting_for_worker", t("model3d.detail.unreachable")


def _retry_delay(retry_header, default=15):
    retry = (retry_header or "").strip()
    if retry.isdecimal() and len(retry) <= 8:
        return min(7200, max(1, int(retry)))
    return default


def inference(url, model, max_tokens, prompt, reference, timeout_s=DEFAULT_MODEL3D_INFERENCE_TIMEOUT_S):
    base = gate_base(url)
    channel, _, alias = model.partition(":")
    content = json.dumps(HEADER, separators=(",", ":")) + "\n\n" + prompt
    if reference:
        with open_regular(reference) as source:
            data = source.read(MAX_REFERENCE + 1)
        if len(data) > MAX_REFERENCE:
            raise ValueError("Reference image exceeds the worker limit.")
        format_name, _, _ = image_dimensions(data)
        image = f"data:image/{format_name};base64," + base64.b64encode(data).decode("ascii")
        content = [{"type": "text", "text": content}, {"type": "image_url", "image_url": {"url": image}}]
    body = {"model": model, "messages": [{"role": "system", "content": SYSTEM_PROMPT},
                                        {"role": "user", "content": content}],
            "stream": True, "temperature": 0, "max_tokens": max_tokens,
            "chat_template_kwargs": {"enable_thinking": False}}
    request = urllib.request.Request(base + "/v1/chat/completions", data=json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json", "X-Job-Class": "background",
                                              "X-Fluxibri-Task": "model3d"})
    client = local_http()
    try:
        response = client.open(request, timeout=timeout_s)
    except urllib.error.HTTPError as error:
        with error:
            try:
                category = json.loads(error.read(4096)).get("error", {}).get("type")
            except (ValueError, AttributeError):
                category = None
            retry = error.headers.get("Retry-After", "")
        if error.code not in {429, 502, 503, 504}:
            raise ValueError("Powergate rejected the configured 3D request.") from None
        state, message = route_message(category)
        return {"state": state, "error": message,
                "retry_at": time.time() + _retry_delay(retry)}
    except urllib.error.URLError as error:
        if isinstance(error.reason, (TimeoutError, socket.timeout)):
            raise TimeoutError from None
        return {"state": "waiting_for_worker", "error": "The local 3D gate is unavailable.",
                "retry_at": time.time() + 15}

    parts = []
    received = 0
    model_confirmed = False
    complete = False
    reason = ""
    with response:
        if response.headers.get("X-Fluxibri-Channel") != channel:
            raise ValueError("Powergate did not select the configured 3D worker.")
        while line := response.readline(MAX_SOURCE + 1):
            if len(line) > MAX_SOURCE:
                raise ValueError("The 3D worker returned an oversized event.")
            if line.startswith(b"event: error"):
                break
            if not line.startswith(b"data: "):
                continue
            payload = line[6:].strip()
            if payload == b"[DONE]":
                complete = True
                break
            frame = json.loads(payload)
            served = frame.get("model")
            if served:
                if served != alias:
                    raise ValueError("The 3D worker served an unexpected model.")
                model_confirmed = True
            for choice in frame.get("choices", []):
                reason = choice.get("finish_reason") or reason
                text = choice.get("delta", {}).get("content") or ""
                if text:
                    received += len(text.encode("utf-8"))
                    if received > MAX_SOURCE:
                        raise ValueError("The 3D source exceeds its size limit.")
                    parts.append(text)
    if not model_confirmed:
        raise ValueError(t("model3d.detail.unconfirmed"))
    if complete and reason == "length":
        raise ValueError(t("model3d.detail.token_limit"))
    if not complete or reason != "stop":
        raise ValueError(t("model3d.detail.incomplete"))
    return {"source": sand3d_source("".join(parts)), "model": model}


def render_http(renderer_url, source_path, output_dir, timeout_s=RENDER_TIMEOUT):
    endpoint = render_endpoint(renderer_url)
    with open_regular(source_path) as handle:
        source_bytes = handle.read(MAX_SOURCE + 1)
    if not source_bytes or len(source_bytes) > MAX_SOURCE:
        raise ValueError("Sand3D source is missing or oversized.")
    body = json.dumps({"source": source_bytes.decode("utf-8")}).encode("utf-8")
    request = urllib.request.Request(
        endpoint,
        data=body,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    client = local_http()
    try:
        response = client.open(request, timeout=timeout_s)
    except urllib.error.HTTPError as error:
        with error:
            try:
                category = json.loads(error.read(4096)).get("error", {}).get("type")
            except (ValueError, AttributeError):
                category = None
            retry = error.headers.get("Retry-After", "")
        if error.code in {429, 503}:
            _, message = route_message(category or ("capacity" if error.code == 429 else None))
            return {"state": "waiting_for_worker", "error": message,
                    "retry_at": time.time() + _retry_delay(retry)}
        if error.code == 504:
            raise TimeoutError("The 3D stage exceeded its time limit.") from None
        raise ValueError("The isolated renderer failed. The Sand3D source is available for retry.") from None
    except urllib.error.URLError as error:
        if isinstance(error.reason, (TimeoutError, socket.timeout)):
            raise TimeoutError("The 3D stage exceeded its time limit.") from None
        return {"state": "waiting_for_worker",
                "error": "The 3D render worker is unavailable.",
                "retry_at": time.time() + 15}

    with response:
        raw = response.read(MAX_RENDER_REPLY + 1)
        if len(raw) > MAX_RENDER_REPLY:
            raise ValueError("The 3D renderer returned an oversized response.")
    payload = json.loads(raw)
    artifacts = payload.get("artifacts") if isinstance(payload, dict) else None
    if not isinstance(artifacts, dict):
        raise ValueError("The renderer did not return verified 3D artifacts.")
    glb_b64 = artifacts.get("glb_b64")
    png_b64 = artifacts.get("png_b64")
    if not isinstance(glb_b64, str) or not isinstance(png_b64, str):
        raise ValueError("The renderer must return one GLB and one PNG preview.")
    try:
        glb = base64.b64decode(glb_b64, validate=True)
        png = base64.b64decode(png_b64, validate=True)
    except (ValueError, binascii.Error) as error:
        raise ValueError("The renderer returned invalid base64 artifacts.") from error
    if not 20 <= len(glb) <= MAX_MODEL or not 33 <= len(png) <= MAX_PREVIEW:
        raise ValueError("The renderer returned out-of-range artifact sizes.")
    output = Path(output_dir)
    if not output.is_dir() or output.is_symlink() or any(output.iterdir()):
        raise ValueError("The renderer needs an empty private output directory.")
    for name, data in (("model.glb", glb), ("preview.png", png)):
        path = output / name
        with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "wb") as handle:
            handle.write(data)
    check_render(output)
    return {"ok": True, "model": payload.get("model", "")}


def sand3d_source(text):
    text = text.strip()
    fenced = re.fullmatch(r"```(?:python|py)?\s+(.+?)\n```", text, re.S)
    if fenced:
        text = fenced[1].strip()
    try:
        parsed = ast.parse(text)
    except (SyntaxError, ValueError, RecursionError):
        raise ValueError("The 3D model returned invalid Python source.") from None
    if not any((isinstance(node, ast.ImportFrom) and (node.module or "").split(".")[0] == "sand3d")
               or (isinstance(node, ast.Import) and any(name.name.split(".")[0] == "sand3d" for name in node.names))
               for node in parsed.body):
        raise ValueError("The 3D model did not return a Sand3D program.")
    return text + "\n"


def check_render(folder):
    if {path.name for path in folder.iterdir()} != {"model.glb", "preview.png"}:
        raise ValueError("The renderer must return one GLB and one PNG preview.")
    with open_regular(folder / "model.glb") as model:
        length = os.fstat(model.fileno()).st_size
        if not 20 <= length <= MAX_MODEL:
            raise ValueError("The GLB export has an invalid size.")
        magic, version, reported, chunk, identifier = struct.unpack("<4sIII4s", model.read(20))
        if (magic, version, reported, identifier) != (b"glTF", 2, length, b"JSON") or not 0 < chunk <= min(length - 20, 2 * 1024 * 1024):
            raise ValueError("The renderer did not return a valid local GLB container.")
        document = json.loads(model.read(chunk))
    if (document.get("asset", {}).get("version") != "2.0" or not document.get("meshes")
            or any("uri" in item for kind in ("buffers", "images") for item in document.get(kind, []))):
        raise ValueError("The GLB must contain geometry and its own resources.")
    with open_regular(folder / "preview.png") as preview:
        if not 33 <= os.fstat(preview.fileno()).st_size <= MAX_PREVIEW:
            raise ValueError("The PNG preview has an invalid size.")
        format_name, width, height = image_dimensions(preview.read(33))
        if format_name != "png" or not (0 < width <= 2048 and 0 < height <= 2048):
            raise ValueError("The PNG preview has invalid dimensions.")


def stop_child(child):
    if child.poll() is not None:
        return
    try:
        os.killpg(child.pid, signal.SIGTERM)
        child.wait(timeout=5)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(child.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        child.wait()
    except ProcessLookupError:
        child.wait()


def build_model3d_pipeline(runner):
    """Build the named 3D task pipeline: source -> render -> validate -> publish."""

    def step_source(ctx):
        if not runner.finish_source(ctx["task"], ctx["folder"], ctx["staging"]):
            ctx["stopped"] = True
        return ctx

    def step_render(ctx):
        output = runner.finish_render(ctx["task"], ctx["folder"], ctx["staging"])
        if output is None:
            ctx["stopped"] = True
        else:
            ctx["output"] = output
        return ctx

    def step_validate(ctx):
        check_render(ctx["output"])
        return ctx

    def step_publish(ctx):
        task = ctx["task"]
        output = ctx["output"]
        published_asset = []

        def _move(directory):
            target = directory / "asset"
            output.rename(target)
            published_asset.append(target)

        runner.tasks.advance(task["id"], task["attempt"], "finished", publish=_move)
        if published_asset:
            try:
                from fluxibri.edgeever_bridge import export_model3d_to_edgeever
                export_model3d_to_edgeever(task, published_asset[0])
            except Exception:
                pass
        return ctx

    return Pipeline("model3d", [
        Step("source", step_source,
             when=lambda ctx: not ctx.get("stopped") and not (ctx["folder"] / "source.py").is_file()),
        Step("render", step_render, when=lambda ctx: not ctx.get("stopped")),
        Step("validate", step_validate, when=lambda ctx: not ctx.get("stopped")),
        Step("publish", step_publish, when=lambda ctx: not ctx.get("stopped")),
    ])


class Model3DRunner:
    def __init__(self, tasks_dir, url, config):
        self.tasks = Model3DTasks(tasks_dir)
        self.url = url
        self.model = config["model"]
        self.max_tokens = config.get("max_tokens", DEFAULT_MODEL3D_MAX_TOKENS)
        self.inference_timeout_s = config.get("inference_timeout_s", DEFAULT_MODEL3D_INFERENCE_TIMEOUT_S)
        self.renderer = config.get("renderer", [])
        self.renderer_url = config.get("renderer_url", "")
        self.gate = gate_base(url)
        self.pipeline = build_model3d_pipeline(self)

    @property
    def has_renderer(self):
        return bool(self.renderer or self.renderer_url)

    def render_grant(self, task):
        try:
            with local_http().open(self.gate + "/power?class=background", timeout=4) as response:
                decision = json.loads(response.read(65536))["decision"]
            if decision["allowed"] is True:
                return True
            delay = decision.get("retry_after_s")
            delay = min(7200, delay) if type(delay) is int and delay > 0 else 15
            self.tasks.advance(task["id"], task["attempt"], "waiting_for_power",
                               error="The source is ready. Waiting for energy to export it.",
                               retry_at=time.time() + delay)
        except (OSError, ValueError, TypeError, KeyError):
            self.tasks.advance(task["id"], task["attempt"], "waiting_for_worker",
                               error="The source is ready. Waiting for the local Powergate.",
                               retry_at=time.time() + 15)
        return False

    def run_child(self, args, task, directory, timeout):
        with directory.joinpath("worker.log").open("wb") as log:
            child = subprocess.Popen(args, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT,
                                     start_new_session=True)
            try:
                deadline = time.monotonic() + timeout
                while child.poll() is None:
                    if self.tasks.read(task["id"]).get("attempt") != task["attempt"]:
                        return None
                    if time.monotonic() >= deadline:
                        raise TimeoutError("The 3D stage exceeded its time limit.")
                    time.sleep(.15)
                return child.returncode
            finally:
                stop_child(child)

    def finish_source(self, task, folder, staging):
        task_id, attempt = task["id"], task["attempt"]
        if not self.tasks.advance(task_id, attempt, "generating"):
            return False
        args_file = staging / "request.json"
        write_queue_json(args_file, {"url": self.url, "model": self.model, "max_tokens": self.max_tokens,
                                    "timeout_s": self.inference_timeout_s, "prompt": task["prompt"],
                                    "reference": str(folder / task["reference"])
                                    if task.get("reference") else None})
        reply = staging / "reply.json"
        try:
            code = self.run_child([sys.executable, "-m", "harness.model3d", str(args_file), str(reply)],
                                  task, staging, self.inference_timeout_s)
        except TimeoutError:
            raise ValueError(t("model3d.detail.generation_timeout")) from None
        if code is None:
            return False
        if code or not reply.is_file():
            raise ValueError("The 3D inference process could not finish.")
        result = json.loads(reply.read_text(encoding="utf-8"))
        if "source" not in result:
            self.tasks.advance(task_id, attempt, result.get("state", "failed"), error=result.get("error"),
                               retry_at=result.get("retry_at"))
            return False
        source = staging / "source.py"
        source.write_text(result["source"], encoding="utf-8")
        return self.tasks.advance(task_id, attempt, "source_ready", model=result["model"],
                                  publish=lambda directory: source.rename(directory / "source.py"))

    def finish_render(self, task, folder, staging):
        task_id, attempt = task["id"], task["attempt"]
        if not self.has_renderer:
            self.tasks.advance(task_id, attempt, "source_ready",
                               error="Sand3D source is ready. Configure the isolated renderer to export a model.")
            return None
        if not self.render_grant(task):
            return None
        if not self.tasks.advance(task_id, attempt, "rendering"):
            return None
        output = staging / "output"
        output.mkdir(mode=0o700)
        if self.renderer_url:
            args_file = staging / "render_request.json"
            reply = staging / "render_reply.json"
            write_queue_json(args_file, {
                "renderer_url": self.renderer_url,
                "source_path": str(folder / "source.py"),
                "output_dir": str(output),
                "timeout_s": RENDER_TIMEOUT,
            })
            code = self.run_child(
                [sys.executable, "-m", "harness.model3d", "--render-http", str(args_file), str(reply)],
                task, staging, RENDER_TIMEOUT,
            )
            if code is None:
                return None
            if code or not reply.is_file():
                raise ValueError("The isolated renderer failed. The Sand3D source is available for retry.")
            result = json.loads(reply.read_text(encoding="utf-8"))
            if not result.get("ok"):
                self.tasks.advance(task_id, attempt, result.get("state", "failed"),
                                   error=result.get("error"), retry_at=result.get("retry_at"))
                return None
            return output
        code = self.run_child([*self.renderer, str(folder / "source.py"), str(output)], task, staging,
                              RENDER_TIMEOUT)
        if code is None:
            return None
        if code != 0:
            raise ValueError("The isolated renderer failed. The Sand3D source is available for retry.")
        return output

    def perform(self, task):
        task_id, attempt = task["id"], task["attempt"]
        folder = self.tasks.directory(task_id)
        for old in folder.glob(".work-*"):
            if old.is_dir() and not old.is_symlink():
                shutil.rmtree(old)
        try:
            # Directory promotion is the commit point. Reconcile a crash between promotion and the status write.
            if (folder / "asset").is_dir():
                check_render(folder / "asset")
                self.tasks.advance(task_id, attempt, "finished")
                return
            with tempfile.TemporaryDirectory(prefix=".work-", dir=folder) as temp:
                staging = Path(temp)
                self.pipeline.run({"task": task, "folder": folder, "staging": staging})
        except (OSError, ValueError, TypeError, RecursionError, struct.error) as error:
            message = str(error) if isinstance(error, (ValueError, TimeoutError)) else "The 3D stage could not finish."
            self.tasks.advance(task_id, attempt, "failed", error=message)

    def run_one(self, publish):
        tasks = self.tasks
        if not tasks.root.exists():
            return False
        with (tasks.root / "scheduler.lock").open("ab") as lock:
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                return False
            for row in tasks.entries():
                if row["state"] == "source_ready" and row.get("error") and not self.has_renderer:
                    continue
                if (task := tasks.claim(row["id"])) is not None:
                    publish("running", task_id=task["id"])
                    self.perform(task)
                    return True
        return False


def main(argv):
    if argv and argv[0] == "--render-http":
        request, reply = map(Path, argv[1:3])
        try:
            result = render_http(**json.loads(request.read_text(encoding="utf-8")))
        except (TimeoutError, socket.timeout):
            result = {"state": "failed", "error": "The 3D stage exceeded its time limit."}
        except (ValueError, OSError, TypeError, AttributeError, RecursionError, struct.error) as error:
            result = {"state": "failed", "error": str(error) if isinstance(error, ValueError)
                      else "The isolated renderer failed. The Sand3D source is available for retry."}
        write_queue_json(reply, result)
        return
    request, reply = map(Path, argv)
    try:
        result = inference(**json.loads(request.read_text(encoding="utf-8")))
    except (TimeoutError, socket.timeout):
        result = {"state": "failed", "error": t("model3d.detail.generation_timeout")}
    except (ValueError, OSError, TypeError, AttributeError, RecursionError) as error:
        result = {"state": "failed", "error": str(error) if isinstance(error, ValueError)
                  else "The 3D model stream failed."}
    write_queue_json(reply, result)


if __name__ == "__main__":
    main(sys.argv[1:])
