"""Versioned local control protocol over a Unix domain socket.

Wire format: one JSON object per line. Audio uses its own binary socket.
"""

from __future__ import annotations

import json
import logging
import os
from pathlib import Path
import queue
import re
import select
import shutil
import socket
import socketserver
import stat
import struct
from typing import TYPE_CHECKING, Any, Dict, Optional

from .domain import ConversationSaveError, Failure
from .image_queue import ImageQueueError
from .memory_capsule import (
    DEFAULT_CARRIER_BUDGET_TOKENS,
    DEFAULT_RESIDUAL_BUDGET_TOKENS,
)
from .memory_store import (
    DEFAULT_SCOPE,
    DEFAULT_USER_ID,
    MemoryStoreError,
)
from .model3d import ID as MODEL3D_ID, Model3DTasks
from .receipt_work import KIND as RECEIPTS_KIND
from .tasks import (TaskActiveError, create_receipt_task, create_task,
                    task_queue_summary, task_snapshot)
from .text_runtime import AskDisconnected
from .ui_strings import t
from .version import VERSION

if TYPE_CHECKING:
    from .service import SessionService

PROTOCOL_VERSION = 1
IMAGE_WAIT_MAX = 96 * 1024 * 1024
ASK_REQUEST_ID_RE = re.compile(r"[A-Za-z0-9_.-]{1,64}")
SESSION_ID_RE = re.compile(r"s_[a-f0-9]{12}")
log = logging.getLogger("fluxibri.api")


class ApiError(Exception):
    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code
        self.message = message


class ControlServer(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    daemon_threads = True
    allow_reuse_addr = True
    # One household has several local clients at once (TUI, menu bar, voice
    # runtime, doctor, a resumed session): the socketserver default backlog of
    # 5 refused connections under an 8-thread load test.
    request_queue_size = 64

    def __init__(self, path: Path, service: SessionService):
        self.service = service
        self.socket_path = Path(path)
        self.socket_path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        super().__init__(str(path), ControlHandler)
        os.chmod(path, 0o600)


class ControlHandler(socketserver.StreamRequestHandler):
    def handle(self) -> None:
        while True:
            try:
                line = self.rfile.readline(32 * 1024 * 1024)
            except OSError:
                return
            if not line or not line.endswith(b"\n"):
                return
            request_id: Any = None
            try:
                request = json.loads(line)
                if not isinstance(request, dict):
                    raise ApiError("bad_request", "request must be an object")
                request_id = request.get("id")
                method = request.get("method")
                params = request.get("params") or {}
                if not isinstance(method, str) or not isinstance(params, dict):
                    raise ApiError("bad_request", "method and params are required")
                if method not in ("system.hello", "system.capabilities"):
                    peer_uid = self._peer_uid()
                    if peer_uid is not None and peer_uid != os.getuid():
                        raise ApiError("forbidden", "control socket requires the owning user")
                if method == "session.subscribe":
                    self._reply(request_id, {"subscribed": True})
                    self._stream(params)
                    return
                if method == "session.attach":
                    result, error = self._attach(params)
                    self._reply(request_id, result if not error else error,
                                ok=error is None)
                    if error is None:
                        self._wait_for_detach(str(params.get("session_id", "")))
                    return
                if method in ("session.ask", "session.ask_memory"):
                    result = self._ask(request_id, params, memory_only=method == "session.ask_memory")
                    self._reply(request_id, result)
                    return
                if method == "models.benchmark":
                    result = self._models_benchmark(request_id, params)
                    self._reply(request_id, result)
                    return
                result = self._dispatch(method, params)
                self._reply(request_id, result)
            except (ApiError, ImageQueueError) as error:
                self._reply(request_id, {"code": error.code, "message": str(error)}, ok=False)
            except MemoryStoreError as error:
                self._reply(request_id, {"code": error.code, "message": str(error)}, ok=False)
            except TaskActiveError as error:
                self._reply(request_id, {"code": "task_active", "message": str(error)}, ok=False)
            except ConversationSaveError as error:
                self._reply(request_id, {"code": "conversation_save_failed", "message": str(error)}, ok=False)
            except (KeyError, ValueError, TypeError) as error:
                self._reply(request_id, {"code": "bad_request", "message": str(error)}, ok=False)
            except AskDisconnected:
                log.debug("Ask client disconnected")
                return
            except Exception as error:
                log.exception("control operation failed")
                message = t("api.operation_failed")
                if isinstance(error, OSError) and isinstance(error.errno, int):
                    message += " " + os.strerror(error.errno)
                self._reply(request_id, {"code": "internal_error",
                                         "message": message}, ok=False)

    def _peer_uid(self) -> Optional[int]:
        try:
            if hasattr(socket, "SO_PEERCRED"):
                credentials = self.connection.getsockopt(
                    socket.SOL_SOCKET, socket.SO_PEERCRED, 256)
                if len(credentials) < 8:
                    raise ApiError("forbidden", "could not verify control-socket peer")
                return struct.unpack_from("ii", credentials)[1]
            if hasattr(socket, "LOCAL_PEERCRED"):
                # Darwin's LOCAL_PEERCRED is an xucred: version (uint32),
                # effective uid (uid_t), then supplementary groups. It is
                # queried at SOL_LOCAL, not SOL_SOCKET, and is not Linux's
                # pid/uid/gid SO_PEERCRED tuple.
                credentials = self.connection.getsockopt(
                    getattr(socket, "SOL_LOCAL", 0), socket.LOCAL_PEERCRED, 256)
                if len(credentials) < 8:
                    raise ApiError("forbidden", "could not verify control-socket peer")
                version = struct.unpack_from("I", credentials)[0]
                if version != 0:  # XUCRED_VERSION
                    raise ApiError("forbidden", "unsupported control-socket credentials")
                return struct.unpack_from("I", credentials, 4)[0]
        except ApiError:
            raise
        except (OSError, struct.error) as error:
            if hasattr(socket, "SO_PEERCRED") or hasattr(socket, "LOCAL_PEERCRED"):
                raise ApiError("forbidden", "could not verify control-socket peer") from error
            return None
        return None

    def _write(self, payload: dict) -> None:
        try:
            self.wfile.write(json.dumps(payload, ensure_ascii=False).encode("utf-8") + b"\n")
            self.wfile.flush()
        except (ConnectionError, OSError):
            return

    def _reply(self, request_id: Any, result: Any, ok: bool = True) -> None:
        payload = {"id": request_id, "ok": ok}
        payload["result" if ok else "error"] = result
        self._write(payload)

    def _ask(self, request_id: Any, params: Dict[str, Any], *, memory_only: bool = False) -> dict:
        question, resume = params.get("question", ""), params.get("resume", "")
        context_session = params.get("session_id", "")
        ask_request_id = params.get("request_id", "")
        if (not isinstance(resume, str) or not isinstance(question, str)
                or bool(resume) == bool(question.strip()) or len(question) > 4000
                or (resume and not re.fullmatch(r"s_[a-f0-9]{12}/[\w-]{1,64}", resume))):
            raise ApiError("bad_request", "supply a question up to 4000 characters or a work ID")
        if (not isinstance(context_session, str)
                or (context_session and (resume or not SESSION_ID_RE.fullmatch(context_session)))):
            raise ApiError("bad_request", "session_id must identify a conversation for this question")
        if (not isinstance(ask_request_id, str)
                or (ask_request_id and not ASK_REQUEST_ID_RE.fullmatch(ask_request_id))):
            raise ApiError("bad_request", "invalid request_id")
        if "memory_only" in params:
            raise ApiError("bad_request", "use session.ask_memory for a local memory question")
        if memory_only and (resume or "clarification_reply" in params):
            raise ApiError("bad_request", "session.ask_memory requires a new question")
        if "clarification_reply" in params:
            reply = params["clarification_reply"]
            if resume or not isinstance(reply, str) or not reply.strip() or len(reply) > 4000:
                raise ApiError("bad_request", "supply a non-empty clarification reply")
            question = f"{question.strip()}\n{reply.strip()}"
            if len(question) > 4000:
                raise ApiError("bad_request", "the clarified question exceeds 4000 characters")
        service = self.server.service  # type: ignore[attr-defined]
        gate_url = service.effective_config()["runtime"]["gate_url"]

        def disconnected() -> bool:
            try:
                ready, _, _ = select.select([self.connection], [], [], 0)
                return bool(ready and not self.connection.recv(1, socket.MSG_PEEK))
            except (ConnectionResetError, BrokenPipeError, OSError, ValueError):
                return True

        def progress(text: str) -> None:
            if params.get("progress") is True:
                self._write({"id": request_id, "event": "ask.output", "text": text})

        options: Dict[str, Any] = {}
        if context_session:
            options["context_session"] = context_session
        if memory_only:
            options["memory_only"] = True
        if ask_request_id:
            options["request_id"] = ask_request_id
        return service.text_runtime.ask(question.strip(), gate_url, progress=progress,
                                        disconnected=disconnected, resume=resume, **options)

    def _models_benchmark(self, request_id: Any, params: Dict[str, Any]) -> dict:
        from . import models_ctl

        unknown = sorted(set(params) - {"routes", "profile", "compare_thinking"})
        if unknown:
            raise ApiError("bad_request", "unknown models.benchmark field(s): " + ", ".join(unknown))
        routes = params.get("routes")
        if not isinstance(routes, list) or not all(isinstance(r, str) for r in routes):
            raise ApiError("bad_request", "routes must be a list of route strings")
        profile = params.get("profile", "quick")
        if not isinstance(profile, str):
            raise ApiError("bad_request", "profile must be a string")
        compare_thinking = params.get("compare_thinking", False)
        if type(compare_thinking) is not bool:
            raise ApiError("bad_request", "compare_thinking must be a boolean")

        service = self.server.service  # type: ignore[attr-defined]
        gate_url = str(service.effective_config()["runtime"].get("gate_url", ""))

        def progress(text: str, done: int, total: int) -> None:
            self._write({
                "id": request_id,
                "event": "benchmark.progress",
                "text": text,
                "done": int(done),
                "total": int(total),
            })

        try:
            return models_ctl.run_benchmark(
                routes,
                profile=profile,
                compare_thinking=compare_thinking,
                gate_url=gate_url,
                progress_cb=progress,
            )
        except models_ctl.ModelsControlError as error:
            raise ApiError(error.code, error.message) from error

    def _dispatch(self, method: str, params: Dict[str, Any]) -> Any:
        service = self.server.service  # type: ignore[attr-defined]
        if method == "system.hello":
            return {"protocol": PROTOCOL_VERSION, "service": "fluxibri-sessiond",
                    "pid": os.getpid(), "version": VERSION,
                    "capabilities": ["voice", "sessions", "profiles", "events",
                                     "diagnostics", "workspace", "system_status",
                                     "memory_capsule"]}
        if method == "system.capabilities":
            return {"voice": True, "text": False, "tasks": True,
                    "audio": True, "events": True, "text_work": True, "text_ask": True,
                    "ask_memory_only": True, "ask_cancel": True,
                    "conversations_delete": True, "tasks_delete": True,
                    "workspace": True, "workspace_summary": True, "workspace_edgeever": True,
                    "image_requests": True, "image_queue": True,
                    "photo_print": True, "receipt_tasks": True, "model3d": service.model3d_enabled,
                    "dossier_settings": True, "models_settings": True, "desktop": True,
                    "system_status": True, "memory_capsule": True}
        if method == "capsule.get" or method.startswith("memory."):
            return self._dispatch_memory(method, params, service)
        if method == "desktop.status":
            from .desktop import status as desktop_status
            profile = service.effective_config(params.get("profile"))
            return desktop_status(gate_url=str(profile["runtime"].get("gate_url", "")),
                                  config=params.get("config"))
        if method == "image.design":
            from .photo_design import PhotoDesignError, plan_photo_print

            if set(params) - {"image", "style"}:
                raise ApiError("bad_request", "Unsupported print design request field.")
            try:
                return plan_photo_print(service.effective_config()["runtime"]["gate_url"],
                                        params.get("image"), params.get("style", ""))
            except PhotoDesignError as error:
                raise ApiError(error.code, str(error)) from error
        if method == "image.render":
            from .image_runtime import render_image

            try:
                return render_image(service.effective_config()["runtime"]["gate_url"],
                                    params.get("operation"), params.get("request"))
            except OSError as error:
                raise ApiError("image_unavailable", "The local image gate is unavailable.") from error
        if method == "image.submit":
            return service.images.submit(service.effective_config()["runtime"]["gate_url"],
                                         params.get("operation"), params.get("request"))
        if method == "image.status":
            return service.images.status(params.get("id"))
        if method == "image.cancel":
            return service.images.cancel(params.get("id"))
        if method == "image.result":
            return service.images.result(params.get("id"))
        if method == "workspace.export_image":
            import base64
            from .edgeever_bridge import MAX_UPLOAD_BYTES, export_image_to_edgeever

            raw_b64 = params.get("data_base64")
            if not isinstance(raw_b64, str) or not raw_b64.strip():
                raise ApiError("bad_request", "data_base64 is required.")
            if len(raw_b64) > (MAX_UPLOAD_BYTES * 4 // 3) + 16:
                raise ApiError("bad_request", "Image exceeds EdgeEver upload size limit.")
            try:
                data = base64.b64decode(raw_b64, validate=True)
            except ValueError as error:
                raise ApiError("bad_request", "Invalid base64 image payload.") from error
            meta = export_image_to_edgeever(
                str(params.get("title") or "Fluxibri Bild"),
                data,
                mime_type=str(params.get("mime_type") or "image/png"),
                prompt=str(params.get("prompt") or ""),
                filename=str(params.get("filename") or "fluxibri-image.png"),
            )
            if meta is None:
                raise ApiError("workspace_unavailable", "EdgeEver workspace is not configured or unreachable.")
            return meta
        if method == "workspace.edgeever.status":
            if params:
                raise ApiError("bad_request", "workspace.edgeever.status does not accept parameters")
            return service.edgeever_status()
        if method == "workspace.edgeever.resolve":
            unknown = sorted(set(params) - {"memo_id", "memo", "url"})
            if unknown:
                raise ApiError("bad_request", "unknown workspace.edgeever.resolve field(s): " + ", ".join(unknown))
            if "memo_id" in params and "memo" in params and params["memo_id"] != params["memo"]:
                raise ApiError("bad_request", "conflicting memo_id and memo")
            raw_memo = params.get("memo_id") if "memo_id" in params else params.get("memo", "")
            raw_url = params.get("url", "")
            if not isinstance(raw_memo, str) or not isinstance(raw_url, str):
                raise ApiError("bad_request", "memo_id and url must be strings")
            return service.edgeever_resolve(memo_id=raw_memo, url=raw_url)
        if method == "map.scene":
            from .maps import MapError

            if params.keys() != {"places"}:
                raise ApiError("map_input", "Send one to three place names.")
            try:
                return service.map_scene(params["places"])
            except MapError as error:
                raise ApiError(error.code, str(error)) from error
        if method == "config.effective":
            profile = service.effective_config(params.get("profile"))
            if params.get("include_document_roots") is True:
                from .documents import allowed_roots
                profile["document_roots"] = allowed_roots(profile)
            return profile
        if method == "config.reload":
            service.reload_config()
            return {"reloaded": True}
        if method in ("dossier.settings", "dossier.save"):
            from .config import (ConfigError, DEFAULT_DOSSIER_CONFIG,
                                 dossier_config, save_dossier_config)

            try:
                if method == "dossier.settings":
                    cfg = dossier_config(service.effective_config())
                else:
                    updates = dict(DEFAULT_DOSSIER_CONFIG) if params.get("reset") is True else {
                        key: params[key] for key in DEFAULT_DOSSIER_CONFIG if key in params
                    }
                    unknown = sorted(set(params) - set(DEFAULT_DOSSIER_CONFIG) - {"reset"})
                    if unknown:
                        raise ConfigError("unknown dossier setting(s): " + ", ".join(unknown))
                    cfg = save_dossier_config(updates, path=service.config_path)
                    service.reload_config()
            except (ConfigError, ValueError, OSError) as error:
                raise ApiError("dossier_config_error", str(error)) from error
            from .power import live_swarm_status

            gate_url = str(service.effective_config()["runtime"].get("gate_url", ""))
            fleet = live_swarm_status(gate_url, timeout=1.0)
            pages = cfg["max_words"] // max(1, cfg["words_per_page"])
            section_text = "auto" if cfg["section_words"] == 0 else f"{cfg['section_words']} words/section"
            if cfg["parallel_workers"] == 0:
                if fleet["reachable"]:
                    workers_text = (
                        f"auto ({fleet['auto_workers']} live workers across "
                        f"{fleet['online_nodes']}/{fleet['nodes']} nodes)"
                    )
                else:
                    workers_text = "auto (live fleet)"
            else:
                workers_text = f"{cfg['parallel_workers']} workers"
            fleet_line = ""
            if fleet["reachable"]:
                routes_str = ", ".join(fleet["routes"])
                fleet_line = (
                    f"\nLive fleet: {fleet['online_nodes']}/{fleet['nodes']} text nodes, "
                    f"{fleet['resident_slots']} resident / {fleet['total_slots']} total free slots. "
                    f"Routes: {routes_str}."
                )
            summary = (
                f"Up to {cfg['max_words']:,} words (~{pages} pages) / {cfg['max_chars']:,} chars, "
                f"{cfg['max_sections']} sections ({section_text}), "
                f"mode {cfg['mode']} ({workers_text} via {cfg['swarm_model']}).{fleet_line}"
            )
            return {
                **cfg,
                "defaults": dict(DEFAULT_DOSSIER_CONFIG),
                "fleet": fleet,
                "fleet_routes": fleet["routes"],
                "summary": summary,
            }
        if method in ("network.settings", "network.save", "network.check", "network.apply"):
            from . import network

            try:
                if method == "network.settings":
                    return network.settings()
                if method == "network.save":
                    return network.save(params)
                gate_url = service.effective_config()["runtime"]["gate_url"]
                if method == "network.check":
                    return network.check(gate_url)
                return network.apply(gate_url)
            except (ValueError, OSError) as error:
                raise ApiError("network_error", str(error)) from error
        if method in (
            "models.inventory",
            "models.benchmarks.history",
            "models.routing.save_apply",
            "models.local.unload",
            "models.local.swap",
            "models.rollback",
        ):
            from . import models_ctl

            eff = service.effective_config()
            gate_url = str(eff["runtime"].get("gate_url", ""))
            cfg_path = service.config_path
            try:
                if method == "models.inventory":
                    if params:
                        raise ApiError("bad_request", "models.inventory does not accept parameters")
                    return models_ctl.collect_inventory(
                        gate_url=gate_url,
                        config_path=cfg_path,
                        effective_config=eff,
                        repo_root=service.root,
                    )
                if method == "models.benchmarks.history":
                    unknown = sorted(set(params) - {"limit", "route"})
                    if unknown:
                        raise ApiError("bad_request", "unknown models.benchmarks.history field(s): " + ", ".join(unknown))
                    return models_ctl.benchmark_history(
                        gate_url=gate_url,
                        limit=params.get("limit", 50),
                        route=str(params.get("route") or ""),
                    )
                if method == "models.routing.save_apply":
                    unknown = sorted(set(params) - {"tiers", "aliases", "channel_updates", "client_prefs", "apply"})
                    if unknown:
                        raise ApiError("bad_request", "unknown models.routing.save_apply field(s): " + ", ".join(unknown))
                    apply_flag = params.get("apply", True)
                    if type(apply_flag) is not bool:
                        raise ApiError("bad_request", "apply must be a boolean")
                    result = models_ctl.save_and_apply_routing(
                        tiers=params.get("tiers"),
                        aliases=params.get("aliases"),
                        channel_updates=params.get("channel_updates"),
                        client_prefs=params.get("client_prefs"),
                        apply=apply_flag,
                        gate_url=gate_url,
                        config_path=cfg_path,
                        repo_root=service.root,
                    )
                    if params.get("client_prefs") and cfg_path is not None:
                        service.reload_config()
                    return result
                if method == "models.local.unload":
                    unknown = sorted(set(params) - {"service", "port"})
                    if unknown:
                        raise ApiError("bad_request", "unknown models.local.unload field(s): " + ", ".join(unknown))
                    return models_ctl.unload_local_worker(
                        service=params.get("service"),
                        port=params.get("port"),
                        gate_url=gate_url,
                        config_path=cfg_path,
                        repo_root=service.root,
                    )
                if method == "models.local.swap":
                    unknown = sorted(set(params) - {
                        "service", "pack_id", "alias", "max_kv_size",
                        "update_gate_routing", "confirm",
                    })
                    if unknown:
                        raise ApiError("bad_request", "unknown models.local.swap field(s): " + ", ".join(unknown))
                    return models_ctl.swap_local_worker(
                        service=str(params.get("service") or ""),
                        pack_id=str(params.get("pack_id") or ""),
                        alias=str(params.get("alias") or ""),
                        max_kv_size=params.get("max_kv_size"),
                        update_gate_routing=bool(params.get("update_gate_routing", False)),
                        confirm=params.get("confirm") is True,
                        gate_url=gate_url,
                        config_path=cfg_path,
                        repo_root=service.root,
                    )
                unknown = sorted(set(params) - {"target", "confirm"})
                if unknown:
                    raise ApiError("bad_request", "unknown models.rollback field(s): " + ", ".join(unknown))
                return models_ctl.rollback_target(
                    target=str(params.get("target") or ""),
                    confirm=params.get("confirm") is True,
                    gate_url=gate_url,
                    config_path=cfg_path,
                    repo_root=service.root,
                )
            except models_ctl.ModelsControlError as error:
                raise ApiError(error.code, error.message) from error
        if method == "workspace.fleet":
            if params:
                raise ApiError("bad_request", "workspace.fleet does not accept parameters")
            from .fleet import collect_fleet
            profile = service.effective_config()
            return collect_fleet(gate_url=str(profile["runtime"].get("gate_url", "")),
                                 timeout=1.0, probe_session=False, passive_only=True)
        if method == "system.status":
            unknown = sorted(set(params) - {"profile"})
            if unknown:
                raise ApiError("bad_request",
                               "system.status only accepts profile")
            profile = service.effective_config(params.get("profile"))
            from .system_status import collect_system_status
            return collect_system_status(
                str(profile["runtime"].get("gate_url", "")),
                timeout=1.0,
                queue=task_queue_summary(service.tasks_dir),
                sessions=service.list_sessions(),
            )
        if method in ("status.get", "workspace.status"):
            profile = service.effective_config(params.get("profile"))
            from .power import PowerClient, workspace_power
            from .prompts import persona_display_name
            power = PowerClient(str(profile["runtime"].get("gate_url", "")))
            status = power.status()
            result = {"power": status if method == "status.get" else workspace_power(status),
                      "persona_name": persona_display_name(profile["persona"]),
                      "setup": {"pi_runner_available": shutil.which(
                          os.environ.get("FLUXIBRI_PI_BIN", "pi")) is not None}}
            if method == "status.get":
                result["sessions"] = service.list_sessions()
            else:
                result["model3d"] = service.model3d_enabled
                if service.maps_enabled:
                    result["maps"] = True
                if "recent_sessions" in params:
                    limit = params["recent_sessions"]
                    if type(limit) is not int or not 1 <= limit <= 50:
                        raise ApiError("bad_request", "recent_sessions must be between 1 and 50")
                    result["sessions"] = service.workspace_sessions(limit)
                if params.get("include_queue") is True:
                    result["queue"] = task_queue_summary(service.tasks_dir)
                if params.get("include_system") is True:
                    from .system_status import collect_system_status
                    result["system"] = collect_system_status(
                        str(profile["runtime"].get("gate_url", "")),
                        timeout=1.0, power=status,
                        queue=task_queue_summary(service.tasks_dir),
                        sessions=service.list_sessions(),
                    )
            return result
        if method == "workspace.queue":
            result = task_queue_summary(service.tasks_dir)
            image_counts = service.images.counts()
            if image_counts:
                result["images"] = image_counts
            rows = Model3DTasks(service.tasks_dir).entries()
            if rows or service.model3d_enabled:
                result["model3d"] = {state: sum(row["state"] == state for row in rows)
                                     for state in sorted({row["state"] for row in rows})}
            return result
        if method == "session.create":
            parent = params.get("context_session", "")
            if not isinstance(parent, str) or (parent and not re.fullmatch(r"s_[a-f0-9]{12}", parent)):
                raise ApiError("bad_request", "context_session must identify a conversation")
            return service.create_session(kind=str(params.get("kind", "voice")),
                                          profile=params.get("profile"),
                                          overrides=params.get("overrides") or {},
                                          **({"context_session": parent} if parent else {}))
        if method == "session.start":
            return service.start(str(params["session_id"]))
        if method == "session.renew":
            return service.renew(str(params["session_id"]))
        if method == "session.activity":
            return service.set_activity(str(params["session_id"]), str(params["activity"]))
        if method == "session.tts_voice":
            return service.set_voice_output(str(params["session_id"]), str(params["tier"]))
        if method == "session.transcript":
            memory_only = params.get("memory_only", False)
            if not isinstance(memory_only, bool):
                raise ApiError("bad_request", "memory_only must be a boolean")
            fields = {"memory_only": True} if memory_only else {}
            return service.update_transcript(str(params["session_id"]),
                                             str(params.get("transcript", "")),
                                             str(params.get("turn", "")), **fields)
        if method == "session.answer":
            document = params.get("document", "")
            if not isinstance(document, str):
                raise ApiError("bad_request", "document must be a path string")
            private_context = params.get("private_context", False)
            if not isinstance(private_context, bool):
                raise ApiError("bad_request", "private_context must be a boolean")
            fields = {"sources": params["sources"]} if "sources" in params else {}
            if "document_version" in params:
                fields["document_version"] = params["document_version"]
            if private_context:
                fields["private_context"] = True
            return service.update_answer(str(params["session_id"]),
                                         str(params.get("answer", "")),
                                         str(params.get("turn", "")), document=document, **fields)
        if method == "session.turn_failed":
            failure = params.get("failure")
            if not isinstance(failure, dict):
                raise ApiError("bad_request", "turn failure must be an object")
            return {"recorded": service.fail_turn(
                str(params["session_id"]), str(params["turn"]),
                Failure.from_public(failure), str(params.get("work_id", "")))}
        if method == "session.end":
            return service.end(str(params["session_id"]))
        if method == "session.get":
            return service.get(str(params["session_id"]))
        if method == "session.history":
            return service.history(str(params["session_id"]))
        if method == "session.context":
            return service.context(str(params["session_id"]),
                                   inherited_only=params.get("inherited_only") is True)
        if method == "session.recent":
            return {"sessions": service.recent_conversations()}
        if method == "session.note":
            return service.read_session_note(str(params["session_id"]), str(params["file"]))
        if method == "session.work_checkpoint":
            work = service.update_work_checkpoint(str(params["session_id"]),
                                                  str(params.get("turn", "")),
                                                  params.get("checkpoint"))
            return {"work": work}
        if method == "session.work_recall":
            return service.recall_work(str(params["session_id"]), str(params.get("turn", "")),
                                       str(params.get("topic") or ""), params.get("candidate_ids"))
        if method == "session.work_release":
            service.release_work(str(params["session_id"]), str(params.get("turn", "")))
            return {}
        if method == "session.list":
            return {"sessions": service.list_sessions()}
        if method == "session.ask.cancel":
            unknown = sorted(set(params) - {"session_id", "request_id"})
            if unknown:
                raise ApiError("bad_request", "unknown session.ask.cancel field(s): " + ", ".join(unknown))
            sid = params.get("session_id", "")
            req = params.get("request_id", "")
            if not isinstance(sid, str) or (sid and not SESSION_ID_RE.fullmatch(sid)):
                raise ApiError("bad_request", "invalid session_id")
            if not isinstance(req, str) or (req and not ASK_REQUEST_ID_RE.fullmatch(req)):
                raise ApiError("bad_request", "invalid request_id")
            return service.cancel_ask(session_id=sid, request_id=req)
        if method in ("conversations.delete", "session.delete"):
            from .service import SessionActiveError

            unknown = sorted(set(params) - {"session_id", "id"})
            if unknown:
                raise ApiError("bad_request", "unknown conversation delete field(s): " + ", ".join(unknown))
            sid = params.get("session_id") if "session_id" in params else params.get("id")
            if "session_id" in params and "id" in params and params["session_id"] != params["id"]:
                raise ApiError("bad_request", "conflicting session_id and id")
            if not isinstance(sid, str) or not SESSION_ID_RE.fullmatch(sid):
                raise ApiError("bad_request", "invalid session_id")
            try:
                return service.delete_conversation(sid)
            except SessionActiveError as error:
                raise ApiError("session_active", str(error)) from error
        if method in ("tasks.delete", "task.delete"):
            unknown = sorted(set(params) - {"id"})
            if unknown:
                raise ApiError("bad_request", "unknown tasks.delete field(s): " + ", ".join(unknown))
            task_id = params.get("id")
            if not isinstance(task_id, str) or not task_id.strip():
                raise ApiError("bad_request", "task id is required")
            return service.delete_task(task_id)
        if method == "task.list":
            return task_snapshot(service.tasks_dir, model3d_enabled=service.model3d_enabled)
        if method == "task.get":
            task_id = params.get("id")
            if not isinstance(task_id, str) or not re.fullmatch(r"[\w-]{1,80}(?:\.json)?", task_id):
                raise ApiError("bad_request", "invalid task ID")
            if MODEL3D_ID.fullmatch(task_id) and params.get("shared_only") is True:
                designs = Model3DTasks(service.tasks_dir)
                return designs.public(designs.read(task_id), shared_only=True)
            if params.get("shared_only") is True:
                raise ApiError("task_not_found", "No shared 3D task with that ID.")
            return task_snapshot(service.tasks_dir, task_id)
        if method in {"task.cancel", "task.retry", "task.share"}:
            return Model3DTasks(service.tasks_dir).change(params.get("id"), method[5:], params.get("shared"))
        if method == "task.artifact":
            return Model3DTasks(service.tasks_dir).artifact(params.get("id"), params.get("artifact"),
                         params.get("offset", 0), shared_only=params.get("shared_only") is True)
        if method == "task.create":
            kind = params.get("kind", "text")
            if kind == RECEIPTS_KIND:
                try:
                    path = create_receipt_task(params.get("paths"), tasks_dir=service.tasks_dir)
                except OSError as error:
                    raise ApiError("task_unavailable", "The receipt task could not be saved.") from error
                return {"id": path.stem, "kind": kind, "state": "pending"}
            prompt = params.get("prompt")
            if not isinstance(prompt, str) or not 1 <= len(prompt.strip()) <= 4000:
                raise ApiError("bad_request", "task prompt must contain 1 to 4000 characters")
            if kind == "model3d":
                if not service.model3d_enabled:
                    raise ApiError("model3d_unavailable", "The 3D worker has not been configured.")
                session_id = params.get("session_id", "")
                if not isinstance(session_id, str) or (session_id and not re.fullmatch(r"s_[a-f0-9]{12}", session_id)):
                    raise ApiError("bad_request", "Invalid 3D conversation ID.")
                if session_id:
                    service.get(session_id)
                try:
                    return Model3DTasks(service.tasks_dir).create(prompt, params.get("image_path"),
                                                                 params.get("request_id"), session_id)
                except OSError as error:
                    raise ApiError("model3d_input", "The 3D request or its reference could not be saved.") from error
            if kind != "text":
                raise ApiError("bad_request", "Unknown task kind.")
            path = create_task(prompt, tasks_dir=service.tasks_dir, tier=params.get("tier", "small"))
            return {"id": path.stem, "state": "pending"}
        if method == "diagnostics.run":
            result = {**self._dispatch("status.get", {}), "version": VERSION}
            from .desktop import status as desktop_status
            gate_url = service.effective_config(params.get("profile"))["runtime"]["gate_url"]
            result["desktop"] = desktop_status(gate_url=str(gate_url),
                                               include_power=False)
            if params.get("include_document_roots") is True:
                from .documents import allowed_roots
                result["document_roots"] = allowed_roots(service.effective_config())
            return result
        raise ApiError("method_not_found", "unknown method %s" % method)

    def _dispatch_memory(self, method: str, params: Dict[str, Any], service: "SessionService") -> Any:
        def _require_fields(allowed: set[str]) -> None:
            unknown = sorted(set(params) - allowed)
            if unknown:
                raise ApiError("bad_request", f"unknown {method} field(s): " + ", ".join(unknown))

        def _bool(key: str, default: bool) -> bool:
            if key not in params or params[key] is None:
                return default
            val = params[key]
            if type(val) is not bool:
                raise ApiError("bad_request", f"{key} must be a boolean")
            return val

        def _opt_bool(key: str) -> Optional[bool]:
            if key not in params or params[key] is None:
                return None
            val = params[key]
            if type(val) is not bool:
                raise ApiError("bad_request", f"{key} must be a boolean")
            return val

        def _int(key: str, default: int, *, low: int = 0, high: int = 10000) -> int:
            if key not in params or params[key] is None:
                return default
            val = params[key]
            if type(val) is not int or not low <= val <= high:
                raise ApiError("bad_request", f"{key} must be an integer between {low} and {high}")
            return val

        def _str(key: str, default: str = "") -> str:
            if key not in params or params[key] is None:
                return default
            val = params[key]
            if not isinstance(val, str):
                raise ApiError("bad_request", f"{key} must be a string")
            return val

        def _opt_str(key: str) -> Optional[str]:
            if key not in params or params[key] is None:
                return None
            val = params[key]
            if not isinstance(val, str):
                raise ApiError("bad_request", f"{key} must be a string")
            return val

        if method == "capsule.get":
            _require_fields({
                "user_id", "scope", "include_private", "project_id", "query",
                "carrier_budget_tokens", "residual_budget_tokens", "as_of",
                "include_episodes", "residual_k",
            })
            return service.capsule_get(
                user_id=_str("user_id", DEFAULT_USER_ID),
                scope=_str("scope", DEFAULT_SCOPE),
                include_private=_bool("include_private", False),
                project_id=_str("project_id", ""),
                query=_str("query", ""),
                carrier_budget_tokens=_int("carrier_budget_tokens", DEFAULT_CARRIER_BUDGET_TOKENS, low=0, high=8192),
                residual_budget_tokens=_int("residual_budget_tokens", DEFAULT_RESIDUAL_BUDGET_TOKENS, low=0, high=8192),
                as_of=params.get("as_of"),
                include_episodes=_bool("include_episodes", False),
                residual_k=_int("residual_k", 6, low=0, high=50),
            )
        if method == "memory.facts.list":
            _require_fields({
                "user_id", "scope", "include_retired", "include_private",
                "category", "limit", "offset", "as_of",
            })
            return service.memory_facts_list(
                user_id=_str("user_id", DEFAULT_USER_ID),
                scope=_opt_str("scope"),
                include_retired=_bool("include_retired", False),
                include_private=_opt_bool("include_private"),
                category=_opt_str("category"),
                limit=_int("limit", 100, low=0, high=500),
                offset=_int("offset", 0, low=0, high=100000),
                as_of=params.get("as_of"),
            )
        if method == "memory.facts.add":
            _require_fields({
                "text", "user_id", "scope", "category", "source_kind", "trust",
                "confidence", "source_ref", "source_sha256", "evidence_span",
                "pinned_carrier", "actor", "supersede_fact_ids", "allow_heuristic_supersede",
            })
            text = params.get("text")
            if not isinstance(text, str):
                raise ApiError("bad_request", "text is required and must be a string")
            confidence = params.get("confidence")
            if confidence is not None and (isinstance(confidence, bool) or not isinstance(confidence, (int, float))):
                raise ApiError("bad_request", "confidence must be a number in [0.0, 1.0]")
            evidence_span = params.get("evidence_span")
            if evidence_span is not None and not isinstance(evidence_span, dict):
                raise ApiError("bad_request", "evidence_span must be an object")
            sup_ids = params.get("supersede_fact_ids")
            if sup_ids is not None and (
                not isinstance(sup_ids, list) or not all(isinstance(x, str) for x in sup_ids)
            ):
                raise ApiError("bad_request", "supersede_fact_ids must be a list of strings")
            return service.memory_facts_add(
                text=text,
                user_id=_str("user_id", DEFAULT_USER_ID),
                scope=_str("scope", DEFAULT_SCOPE),
                category=_str("category", "fact"),
                source_kind=_str("source_kind", "user_explicit"),
                trust=_opt_str("trust"),
                confidence=float(confidence) if confidence is not None else None,
                source_ref=_str("source_ref", ""),
                source_sha256=_opt_str("source_sha256"),
                evidence_span=evidence_span,
                pinned_carrier=_opt_bool("pinned_carrier"),
                actor=_str("actor", "user"),
                supersede_fact_ids=sup_ids,
                allow_heuristic_supersede=_bool("allow_heuristic_supersede", True),
            )
        if method == "memory.facts.search":
            _require_fields({
                "query", "user_id", "scope", "include_private", "project_id",
                "k", "max_tokens", "as_of", "include_episodes", "exclude_fact_ids",
            })
            query = params.get("query")
            if not isinstance(query, str):
                raise ApiError("bad_request", "query is required and must be a string")
            max_tokens = params.get("max_tokens")
            if max_tokens is not None and (type(max_tokens) is not int or not 0 <= max_tokens <= 32768):
                raise ApiError("bad_request", "max_tokens must be an integer between 0 and 32768")
            excl = params.get("exclude_fact_ids")
            if excl is not None and (
                not isinstance(excl, list) or not all(isinstance(x, str) for x in excl)
            ):
                raise ApiError("bad_request", "exclude_fact_ids must be a list of strings")
            return service.memory_facts_search(
                query=query,
                user_id=_str("user_id", DEFAULT_USER_ID),
                scope=_str("scope", DEFAULT_SCOPE),
                include_private=_bool("include_private", False),
                project_id=_str("project_id", ""),
                k=_int("k", 6, low=0, high=100),
                max_tokens=max_tokens,
                as_of=params.get("as_of"),
                include_episodes=_bool("include_episodes", False),
                exclude_fact_ids=tuple(excl or ()),
            )
        if method == "memory.facts.pin":
            _require_fields({"fact_id", "pinned", "actor"})
            fact_id = _str("fact_id")
            if not fact_id:
                raise ApiError("bad_request", "fact_id is required")
            return service.memory_facts_pin(
                fact_id=fact_id,
                pinned=_bool("pinned", True),
                actor=_str("actor", "user"),
            )
        if method == "memory.forget":
            _require_fields({"fact_id", "reason", "hard_delete", "actor"})
            fact_id = _str("fact_id")
            if not fact_id:
                raise ApiError("bad_request", "fact_id is required")
            return service.memory_forget(
                fact_id=fact_id,
                reason=_str("reason", ""),
                hard_delete=_bool("hard_delete", False),
                actor=_str("actor", "user"),
            )
        if method == "memory.undo":
            _require_fields({"event_id", "actor"})
            event_id = params.get("event_id")
            if event_id is not None and (type(event_id) is not int or event_id <= 0):
                raise ApiError("bad_request", "event_id must be a positive integer")
            return service.memory_undo(
                event_id=event_id,
                actor=_str("actor", "user"),
            )
        if method == "memory.inspect":
            _require_fields({"fact_id", "user_id", "scope", "include_private", "capsule_rev", "event_limit"})
            return service.memory_inspect(
                fact_id=_opt_str("fact_id"),
                user_id=_str("user_id", DEFAULT_USER_ID),
                scope=_str("scope", DEFAULT_SCOPE),
                include_private=_bool("include_private", False),
                capsule_rev=_opt_str("capsule_rev"),
                event_limit=_int("event_limit", 50, low=0, high=500),
            )
        if method == "memory.dream.run":
            _require_fields({"keep_days", "actor", "label"})
            return service.memory_dream_run(
                keep_days=_int("keep_days", 30, low=0, high=3650),
                actor=_str("actor", "dream"),
                label=_str("label", "dream"),
            )
        if method == "memory.dream.rollback":
            _require_fields({"snapshot_id", "actor", "reason"})
            return service.memory_dream_rollback(
                snapshot_id=_opt_str("snapshot_id"),
                actor=_str("actor", "dream"),
                reason=_str("reason", ""),
            )
        raise ApiError("method_not_found", "unknown method %s" % method)

    def _attach(self, params: Dict[str, Any]):
        service = self.server.service  # type: ignore[attr-defined]
        session_id = str(params.get("session_id", ""))
        try:
            service.attach(session_id)
            return {"attached": True}, None
        except (KeyError, ValueError) as error:
            return None, {"code": "attach_failed", "message": str(error)}

    def _wait_for_detach(self, session_id: str) -> None:
        service = self.server.service  # type: ignore[attr-defined]
        try:
            while self.rfile.read(1):
                pass
        except (ConnectionError, OSError):
            pass
        finally:
            try:
                service.detach(session_id)
            except KeyError:
                pass
            except OSError:
                log.exception("could not finalize detached session %s", session_id)

    def _stream(self, params: Dict[str, Any]) -> None:
        service = self.server.service  # type: ignore[attr-defined]
        token, stream = service.events.subscribe()
        session_id = params.get("session_id")
        include_memory = params.get("include_memory") is True
        try:
            while True:
                try:
                    event = stream.get(timeout=0.5)
                except queue.Empty:
                    readable, _, _ = select.select([self.connection], [], [], 0)
                    if readable and not self.connection.recv(1, socket.MSG_PEEK):
                        return
                    continue
                if session_id and not (include_memory and event.get("event") == "memory.changed") \
                        and event["data"].get("id") != session_id \
                        and event["data"].get("session_id") != session_id:
                    continue
                self.wfile.write(json.dumps(event, ensure_ascii=False).encode("utf-8") + b"\n")
                self.wfile.flush()
        except (ConnectionError, OSError, BrokenPipeError):
            pass
        finally:
            service.events.unsubscribe(token)


class ControlClient:
    """Small synchronous client used by CLI, TUI and tests."""

    def __init__(self, path: Path, timeout: float = 5.0):
        self.path = Path(path)
        self.timeout = timeout

    def call(self, method: str, **params: Any) -> Any:
        request = {"id": 1, "method": method, "params": params}
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
            client.settimeout(self.timeout)
            client.connect(str(self.path))
            client.sendall(json.dumps(request).encode("utf-8") + b"\n")
            limit = IMAGE_WAIT_MAX if method in {"image.render", "image.result"} else 8 * 1024 * 1024
            with client.makefile("rb") as stream:
                while True:
                    data = stream.readline(limit)
                    if not data.endswith(b"\n"):
                        raise ConnectionError("incomplete reply from the session service")
                    response = json.loads(data)
                    if not isinstance(response, dict) or response.get("id") != request["id"]:
                        break
                    if (method in ("session.ask", "session.ask_memory")
                            and response.get("event") == "ask.output"):
                        continue
                    if method == "models.benchmark" and response.get("event") == "benchmark.progress":
                        continue
                    if response.get("ok") is True and "result" in response:
                        return response["result"]
                    error = response.get("error")
                    if (response.get("ok") is False and isinstance(error, dict)
                            and isinstance(error.get("message"), str)):
                        raise ApiError(error.get("code", "request_failed"), error["message"])
                    break
        raise ConnectionError("invalid reply from the session service")

    def workspace_status(self, *, recent_sessions=None, include_queue=False,
                         include_system=False, profile=None):
        options = {"profile": profile} if profile is not None else {}
        try:
            recent = {"recent_sessions": recent_sessions} if recent_sessions is not None else {}
            return self.call("workspace.status", include_queue=include_queue,
                             include_system=include_system, **recent, **options)
        except ApiError as error:
            if error.code != "method_not_found":
                raise
        from .power import workspace_power
        status = self.call("status.get", **options)
        status["power"] = workspace_power(status["power"])
        if recent_sessions is None:
            status.pop("sessions", None)
        return status

    def system_status(self, *, profile=None):
        options = {"profile": profile} if profile is not None else {}
        return self.call("system.status", **options)

    def attach(self, session_id: str):
        return _AttachedSession(self.path, session_id, self.timeout)

    def subscribe(self, session_id: Optional[str] = None):
        client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        client.settimeout(self.timeout)
        client.connect(str(self.path))
        request = {"id": 1, "method": "session.subscribe",
                   "params": {"session_id": session_id} if session_id else {}}
        client.sendall(json.dumps(request).encode("utf-8") + b"\n")
        stream = client.makefile("rb")
        ack = json.loads(stream.readline())
        if not ack.get("ok"):
            stream.close()
            client.close()
            raise ConnectionError("subscription failed")
        client.settimeout(None)
        try:
            for line in stream:
                yield json.loads(line)
        finally:
            stream.close()
            client.close()


class _AttachedSession:
    def __init__(self, path: Path, session_id: str, timeout: float):
        self.path = Path(path)
        self.session_id = session_id
        self.timeout = timeout
        self.socket = None

    def __enter__(self):
        client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        client.settimeout(self.timeout)
        client.connect(str(self.path))
        request = {"id": 1, "method": "session.attach",
                   "params": {"session_id": self.session_id}}
        client.sendall(json.dumps(request).encode("utf-8") + b"\n")
        stream = client.makefile("rb")
        try:
            response = json.loads(stream.readline())
        finally:
            stream.close()
        if not response.get("ok"):
            client.close()
            error = response.get("error") or {}
            raise ApiError(error.get("code", "attach_failed"),
                           error.get("message", "session attach failed"))
        client.settimeout(None)
        self.socket = client
        return self

    def __exit__(self, exc_type, exc_value, traceback):
        if self.socket is not None:
            self.socket.close()
            self.socket = None


def _unlink_socket(path: Path, expected: os.stat_result) -> None:
    try:
        current = path.lstat()
        if stat.S_ISSOCK(current.st_mode) and os.path.samestat(current, expected):
            path.unlink()
    except FileNotFoundError:
        pass


def serve(path: Path, service: SessionService) -> None:
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    try:
        existing = path.lstat()
    except FileNotFoundError:
        pass
    else:
        if not stat.S_ISSOCK(existing.st_mode) or existing.st_uid != os.getuid():
            raise RuntimeError("session socket path is occupied: %s" % path)
        try:
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as probe:
                probe.connect(str(path))
        except ConnectionRefusedError:
            _unlink_socket(path, existing)
        except FileNotFoundError:
            pass
        else:
            raise RuntimeError("session service already listens on %s" % path)
    server = ControlServer(path, service)
    owned = None
    try:
        owned = path.lstat()
        server.serve_forever(poll_interval=0.2)
    finally:
        server.server_close()
        if owned is not None:
            _unlink_socket(path, owned)
        service.shutdown()
