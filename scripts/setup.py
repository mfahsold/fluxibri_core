#!/usr/bin/env python3
"""Install, check and operate the per-user workstation side of Fluxibri.

The channel model worker is prepared by workers/unsloth-text/start.sh; this
script installs the Powergate, session service, optional local worker
LaunchAgents, scheduler and client links. Each step is idempotent, and every
action is printed before it runs, so --dry-run is an honest preview.

    python3 scripts/setup.py --check-install  # Python, profile and tool check
    python3 scripts/setup.py --install-gate   # gate, plant, session service
    python3 scripts/setup.py --uninstall-gate # remove core agents and app link
    python3 scripts/setup.py --dev-on|--dev-off|--dev-status

The legacy Bonsai model installer was retired; the worker source stays for
manual compatibility, but no active setup target installs it.
The Jetson is installed by systemd units instead; see deploy/hosts/jetson/README.md.
"""

from __future__ import annotations

import argparse
import ipaddress
import json
import os
import platform
import plistlib
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from xml.parsers.expat import ExpatError
from xml.sax.saxutils import escape


REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.config import (ConfigError, SESSIOND_LABEL, chat_url_for_gate, default_config,
                             default_path, default_socket, load)
from fluxibri import gate_config

GATE_LABEL = "com.fluxibri.powergate"
PLANT_LABEL = "com.fluxibri.plant-sim"
PLIST_DIR = Path.home() / "Library/LaunchAgents"
GATE_PLIST = PLIST_DIR / (GATE_LABEL + ".plist")
PLANT_PLIST = PLIST_DIR / (PLANT_LABEL + ".plist")
GATE_LOG = Path.home() / "Library/Logs/powergate.log"
PLANT_LOG = Path.home() / "Library/Logs/plant-sim.log"
GATE_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.powergate.plist.template"
GATE_BINARY = REPO / "build/cargo.noindex/release/fluxibri-gate"
ON_DEMAND_BINARY = REPO / "build/cargo.noindex/release/fluxibri-on-demand"
RUST_GATE_MANIFEST = REPO / "rust-gate/Cargo.toml"
ON_DEMAND_RUST_MANIFEST = REPO / "workers/on-demand-rust/Cargo.toml"
CONTROL_RUST_MANIFEST = REPO / "clients/control/Cargo.toml"
PLANT_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.plant-sim.plist.template"
VISION_LABEL = "com.fluxibri.vision"
VISION_PLIST = PLIST_DIR / (VISION_LABEL + ".plist")
VISION_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.vision.plist.template"
ON_DEMAND_PROXY = REPO / "workers/on_demand.py"
ON_DEMAND_IDLE_SECONDS = 900
VISION_PORT = 8090   # unified MLX worker (Gemma 4 12B text+vision); template and probe share it
VISION_BACKEND_PORT = 8290  # loopback backend behind the on-demand proxy
VISION_ROOT = REPO / "workers/unsloth-text"
VISION_PYTHON = VISION_ROOT / ".venv/bin/python"
VISION_SERVER = VISION_ROOT / "server.py"
VISION_LOG = Path.home() / "Library/Logs/vision.log"
SESSIOND_PLIST = PLIST_DIR / (SESSIOND_LABEL + ".plist")
SESSIOND_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.sessiond.plist.template"
SESSIOND_LOG = Path.home() / "Library/Logs/fluxibri-sessiond.log"
IMAGE_LABEL = "com.fluxibri.image"
IMAGE_PLIST = PLIST_DIR / (IMAGE_LABEL + ".plist")
IMAGE_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.image.plist.template"
IMAGE_SCRIPT = REPO / "deploy/hosts/workstation/start-image.sh"
IMAGE_LOG = Path.home() / "Library/Logs/fluxibri-image.log"
PIXELART_LABEL = "com.fluxibri.pixelart"
PIXELART_PLIST = PLIST_DIR / (PIXELART_LABEL + ".plist")
PIXELART_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.pixelart.plist.template"
PIXELART_LOG = Path.home() / "Library/Logs/fluxibri-pixelart.log"
PIXELART_PORT = 8096
PIXELART_BACKEND_PORT = 8296
CODE_LABEL = "com.fluxibri.code"
CODE_PLIST = PLIST_DIR / (CODE_LABEL + ".plist")
CODE_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.code.plist.template"
CODE_LOG = Path.home() / "Library/Logs/fluxibri-code.log"
CODE_PORT = 8095
CODE_BACKEND_PORT = 8295
CODE_MODEL = REPO / "models/smolswarm-9b/SmolSwarm-9B-Mixed-Q4_K_XL.gguf"
LEGACY_CODE_LABEL = "com.fluxibri.smolswarm"
LEGACY_CODE_PLIST = PLIST_DIR / (LEGACY_CODE_LABEL + ".plist")
IMAGE_PORT = 8094
UNSLOTH_LABEL = "com.fluxibri.unsloth"
UNSLOTH_PLIST = PLIST_DIR / (UNSLOTH_LABEL + ".plist")
UNSLOTH_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.unsloth.plist.template"
UNSLOTH_LOG = Path.home() / "Library/Logs/fluxibri-unsloth.log"
UNSLOTH_ROOT = REPO / "workers/unsloth-text"
UNSLOTH_PYTHON = UNSLOTH_ROOT / ".venv/bin/python"
UNSLOTH_PORT = 8099
UNSLOTH_BACKEND_PORT = 8299
UNSLOTH_MODEL_DEFAULT = "mlx-community/gemma-4-12B-it-4bit"
SESSIOND_SOCKET = default_socket(previous_install=True).absolute()
SESSIOND_CONFIG = default_path(previous_install=True).absolute()
SCHEDULER_LABEL = "com.fluxibri.scheduler"
SCHEDULER_PLIST = PLIST_DIR / (SCHEDULER_LABEL + ".plist")
SCHEDULER_TEMPLATE = REPO / "deploy/hosts/workstation/com.fluxibri.scheduler.plist.template"
SCHEDULER_LOG = Path.home() / "Library/Logs/fluxibri-scheduler.log"
VISION_MODEL_DEFAULT = "mlx-community/gemma-4-12B-it-4bit"
VISION_KV_DEFAULT = 8192
VISION_PREFILL_DEFAULT = 512
GATE_ENV_DIR = Path.home() / ".fluxibri"
GATE_ENV = GATE_ENV_DIR / "powergate.env"
GATE_ENV_EXAMPLE = REPO / "deploy/hosts/workstation/powergate.local.env.example"
DEV_MODE_MARKER = GATE_ENV_DIR / "development-mode.json"
DEV_ENV_BACKUP = GATE_ENV_DIR / "powergate.env.before-development"
DEV_MINUTES = 120
BIN_DIR = Path.home() / ".local/bin"
BIN_LINK = BIN_DIR / "fluxibri"
MENUBAR_APP = Path.home() / "Applications" / "Fluxibri.app"
PLANT_PORT_DEFAULT = 9123
DEMO_START_HOUR = "12"
DEMO_START_SOC = "85"
# Python's HTTPServer can spend about 35 seconds resolving the local hostname
# before listening on a clean macOS VM (actions/runner-images#14409).
HTTP_STARTUP_TIMEOUT_S = 60
MIN_PYTHON = (3, 9)


def run(command, dry=False, check=True):
    print("$ " + " ".join(str(part) for part in command))
    if dry:
        return subprocess.CompletedProcess(command, 0, "", "")
    return subprocess.run(command, check=check, text=True)


def loaded(label):
    if not shutil.which("launchctl"):
        return False
    result = subprocess.run(["launchctl", "print", "%s/%d/%s" % ("gui", os.getuid(), label)],
                            capture_output=True, text=True)
    return result.returncode == 0


def _atomic_write_private(path: Path, text: str, *, mode: int = 0o600) -> None:
    path = Path(path)
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{path.name}.", suffix=".tmp", dir=str(path.parent))
    tmp_path = Path(tmp_name)
    try:
        os.fchmod(fd, mode)
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            fd = -1
            handle.write(text)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(tmp_path, path)
    except Exception:
        if fd >= 0:
            os.close(fd)
        tmp_path.unlink(missing_ok=True)
        raise


def gate_env_ready():
    """The household env file: created once from the example, then only the
    household edits it. If a real exporter exists the user points
    ENERGY_ENDPOINT there and uninstalls the demo plant."""
    if GATE_ENV.exists():
        # The env contains operator settings and may contain a bypass secret.
        GATE_ENV.chmod(0o600)
        return True
    # A fresh install is a local appliance, not a reference deployment:
    # use the loopback-only public example. Network-specific channels stay
    # operator configuration and are never copied into a fresh install.
    try:
        contents = GATE_ENV_EXAMPLE.read_text(encoding="utf-8")
        GATE_ENV_DIR.mkdir(mode=0o700, parents=True, exist_ok=True)
        fd = os.open(GATE_ENV, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        try:
            with os.fdopen(fd, "w", encoding="utf-8") as file:
                fd = -1
                file.write(contents)
        finally:
            if fd >= 0:
                os.close(fd)
    except (OSError, UnicodeError) as error:
        print("Could not create %s: %s" % (GATE_ENV, error), file=sys.stderr)
        return False
    return True


def workstation_gate_settings():
    path = GATE_ENV if GATE_ENV.exists() else GATE_ENV_EXAMPLE
    try:
        # The LaunchAgent reads this file. Installer shell overrides are not
        # inherited by a job started by launchd.
        settings = gate_config.load(gate_config.read_env_file(str(path)), network_path=path.with_name("network.json"))
        if urllib.parse.urlsplit(settings.endpoint).port == 0:
            raise ValueError("ENERGY_ENDPOINT must use a nonzero port")
        return settings
    except (OSError, ValueError, gate_config.ConfigError) as error:
        print("Check the Powergate configuration at %s: %s" % (path, error), file=sys.stderr)
        return None


def local_service_url(bind, port):
    host = {"0.0.0.0": "127.0.0.1", "::": "::1"}.get(bind, bind)
    return "http://%s:%d" % ("[%s]" % host if ":" in host else host, port)


def plist_text(template, replacements):
    if not template.exists():
        raise SystemExit("template missing: %s" % template)
    text = template.read_text(encoding="utf-8")
    for token, value in replacements.items():
        text = text.replace(token, escape(value))
    plistlib.loads(text.encode("utf-8"))
    return text


def render_plist_generic(template, path, replacements, log_path, dry=False):
    text = plist_text(template, replacements)
    print("$ write %s" % path)
    if dry:  # a dry run changes nothing — not even a plist
        return
    PLIST_DIR.mkdir(parents=True, exist_ok=True)
    log_path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    path.chmod(0o644)


def _env_with_values(text, updates):
    """Replace KEY=VALUE lines without touching comments or other settings."""
    lines = []
    seen = set()
    for raw in text.splitlines():
        key, sep, _value = raw.partition("=")
        name = key.strip().removeprefix("export ").strip()
        if sep and not raw.lstrip().startswith("#") and name in updates:
            lines.append("%s=%s" % (name, updates[name]))
            seen.add(name)
        else:
            lines.append(raw)
    for name, value in updates.items():
        if name not in seen:
            lines.append("%s=%s" % (name, value))
    return "\n".join(lines) + "\n"


def set_development_mode(enabled, restart=True, dry=False):
    """Temporarily give this checkout generous development energy.

    The household env file is never replaced wholesale. Only POWERGATE_MODE
    and POLICY_JSON change; the marker remembers their prior values. Other
    edits made while developing survive ``dev-off``. A full backup is kept
    next to the env file as an additional recovery path.
    """
    if not GATE_ENV.exists():
        print("no household env at %s; run: bash install.sh" % GATE_ENV)
        return 1
    try:
        current = GATE_ENV.read_text(encoding="utf-8")
        values = gate_config.read_env_file(str(GATE_ENV))
    except (OSError, UnicodeError, gate_config.ConfigError) as error:
        print("Check the Powergate configuration at %s: %s" % (GATE_ENV, error), file=sys.stderr)
        return 1
    if enabled:
        if DEV_MODE_MARKER.exists():
            print("development energy is already active; use make dev-off first")
            return 0
        policy_raw = values.get("POLICY_JSON", "") or "{}"
        try:
            policy = json.loads(policy_raw)
        except ValueError:
            print("POLICY_JSON is invalid; refusing to change the gate", file=sys.stderr)
            return 1
        marker = {
            "POWERGATE_MODE": values.get("POWERGATE_MODE", "on"),
            "POLICY_JSON": policy,
            "created": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        }
        dev_policy = dict(policy)
        dev_policy.update({
            "voice_min_surplus_w": 0,
            "voice_max_minutes": DEV_MINUTES,
            "background_energy_budget_wh": 0,
        })
        updates = {
            "POWERGATE_MODE": "off",
            "POLICY_JSON": json.dumps(dev_policy, separators=(",", ":")),
        }
        change = ("development energy: POWERGATE_MODE=off, voice=%d min, "
                  "no background Wh cap" % DEV_MINUTES)
    else:
        if not DEV_MODE_MARKER.exists():
            print("development energy is not active; %s is untouched" % GATE_ENV)
            return 0
        try:
            marker = json.loads(DEV_MODE_MARKER.read_text(encoding="utf-8"))
        except (OSError, ValueError) as error:
            print("cannot read development marker %s: %s" % (DEV_MODE_MARKER, error),
                  file=sys.stderr)
            return 1
        updates = {
            "POWERGATE_MODE": marker.get("POWERGATE_MODE", "on"),
            "POLICY_JSON": json.dumps(marker.get("POLICY_JSON", {}),
                                      separators=(",", ":")),
        }
        change = "development energy off: restored the previous mode and policy"
    try:
        settings = gate_config.load({**values, **updates}, network_path=GATE_ENV.with_name("network.json"))
    except (ValueError, gate_config.ConfigError) as error:
        print("Check the Powergate configuration at %s: %s" % (GATE_ENV, error), file=sys.stderr)
        return 1
    print(change)
    if dry:
        return 0
    rendered = _env_with_values(current, updates)
    mode = (GATE_ENV.stat().st_mode & 0o777) or 0o600
    if enabled:
        _atomic_write_private(DEV_ENV_BACKUP, current, mode=0o600)
        _atomic_write_private(DEV_MODE_MARKER, json.dumps(marker, indent=2) + "\n", mode=0o600)
        _atomic_write_private(GATE_ENV, rendered, mode=mode)
    else:
        _atomic_write_private(GATE_ENV, rendered, mode=mode)
        if DEV_ENV_BACKUP.exists():
            DEV_ENV_BACKUP.unlink()
        DEV_MODE_MARKER.unlink()
    if restart:
        if loaded(GATE_LABEL):
            return bootstrap_label(GATE_LABEL, local_service_url(settings.bind, settings.port) + "/power", GATE_LOG)
        print("gate is not loaded; start it with: bash install.sh")
    return 0


def wait_for_unload(label, wait_s=5.0):
    deadline = time.monotonic() + wait_s
    while loaded(label):
        if time.monotonic() >= deadline:
            return False
        time.sleep(0.25)
    return True


def bootstrap_label(label, url, log, wait_s=HTTP_STARTUP_TIMEOUT_S, *, readiness_key=None):
    uid = os.getuid()
    # A kickstart reuses the already-loaded job definition, so a changed
    # ProgramArguments (a new bind, port or environment) silently stays old.
    # Reload the rendered plist instead. A previous uninstall can also leave
    # the label disabled; bootstrap then fails with EIO until it is enabled.
    if loaded(label):
        run(["launchctl", "bootout", "gui/%d/%s" % (uid, label)], check=False)
        # bootout completes asynchronously. Bootstrap during that window
        # fails with EIO, or worse: the old job still answers the probe.
        if not wait_for_unload(label, wait_s):
            print("%s did not unload before the restart deadline." % label, file=sys.stderr)
            return 1
    run(["launchctl", "enable", "gui/%d/%s" % (uid, label)], check=False)
    plist = PLIST_DIR / (label + ".plist")
    boot = ["launchctl", "bootstrap", "gui/%d" % uid, str(plist)]
    for attempt in range(6):
        result = run(boot, check=False)
        if result.returncode == 0:
            break
        # A slow launchd can still be finishing the unload. Retry briefly.
        time.sleep(0.5 + attempt * 0.25)
    else:
        print("%s could not be loaded from %s" % (label, plist))
        if not loaded(label):
            return 1
    deadline = time.monotonic() + wait_s
    last_error = None
    while time.monotonic() < deadline:
        try:
            with urllib.request.urlopen(url, timeout=2) as response:
                body = response.read(65536)
                if readiness_key is None:
                    ready = True
                else:
                    payload = json.loads(body)
                    ready = isinstance(payload, dict) and payload.get(readiness_key) is True
                if ready:
                    print("%s is ready at %s" % (label, url))
                    return 0
                last_error = "%s is not true" % readiness_key
        except (urllib.error.URLError, OSError, ValueError) as exc:
            last_error = exc
        time.sleep(1.5)
    print("%s did not become ready at %s (%s). Log: %s" % (label, url, last_error, log))
    return 1


def vision_ready():
    return VISION_PYTHON.is_file() and subprocess.run(
        [str(VISION_PYTHON), "-c", "import unsloth, mlx_vlm"],
        capture_output=True, check=False).returncode == 0


def installed_argument(plist, name, default):
    try:
        arguments = plistlib.loads(plist.read_bytes())["ProgramArguments"]
        return arguments[arguments.index(name) + 1]
    except (OSError, KeyError, TypeError, ValueError, IndexError,
            plistlib.InvalidFileException, ExpatError):
        return default


def vision_model():
    return (os.environ.get("MLX_MODEL") or os.environ.get("VISION_MODEL") or
            installed_argument(VISION_PLIST, "--model", VISION_MODEL_DEFAULT))


def workstation_config():
    try:
        return load(SESSIOND_CONFIG)
    except ConfigError as error:
        print("Check the Fluxibri configuration at %s: %s" % (SESSIOND_CONFIG, error))
        return None


def check_workstation():
    if platform.system() != "Darwin" or platform.machine() != "arm64":
        print("The workstation installer needs an Apple Silicon Mac running a native arm64 shell.")
        return 1
    if sys.version_info[:2] < MIN_PYTHON:
        print("Install Python %s or newer and run this check again." % ".".join(map(str, MIN_PYTHON)))
        return 1
    if workstation_config() is None or workstation_gate_settings() is None:
        return 1
    print("Workstation setup: Apple Silicon and Python are ready.")
    if not shutil.which(os.environ.get("FLUXIBRI_PI_BIN") or "pi"):
        print("Ask and Voice need the Pi coding agent: https://docs.pi.dev/latest/quickstart")
    if not (shutil.which("cargo") and shutil.which("swiftc")):
        print("The menu-bar app needs Rust and the Xcode command-line tools. The terminal client is available independently.")
    if not shutil.which("uv") and not VISION_PYTHON.is_file():
        print("Preparing the optional Mac model needs uv: https://docs.astral.sh/uv/")
    return 0


def prepare_vision(model):
    if not sys.stdin.isatty():
        return False
    print("The optional local worker serves %s." % model)
    try:
        reply = input("Prepare the worker and allow missing model files to download? [y/N] ")
    except EOFError:
        return False
    if reply.strip().lower() not in ("y", "yes", "j", "ja"):
        return False
    if vision_ready():
        return True
    return run([str(VISION_ROOT / "start.sh"), "prepare"], check=False).returncode == 0


def install_vision(args, model, allow_download=False):
    if not vision_ready():
        print("Vision environment unavailable; run workers/unsloth-text/start.sh prepare, "
              "then re-run --install-gate")
        return 1
    try:
        window = int(os.environ.get("MLX_MAX_KV_SIZE") or
                     installed_argument(VISION_PLIST, "--max-kv-size", VISION_KV_DEFAULT))
        if window <= 0:
            raise ValueError
    except (TypeError, ValueError):
        print("MLX_MAX_KV_SIZE must be a positive number of tokens.")
        return 2
    try:
        installed_env = plistlib.loads(VISION_PLIST.read_bytes())["EnvironmentVariables"]
    except (OSError, KeyError, TypeError, ValueError, plistlib.InvalidFileException, ExpatError):
        installed_env = {}
    try:
        prefill = int(os.environ.get("PREFILL_STEP_SIZE") or
                      installed_env.get("PREFILL_STEP_SIZE", VISION_PREFILL_DEFAULT))
        if prefill <= 0:
            raise ValueError
    except (TypeError, ValueError, AttributeError):
        print("PREFILL_STEP_SIZE must be a positive number of tokens.")
        return 2
    try:
        idle_seconds = int(os.environ.get("FLUXIBRI_ON_DEMAND_IDLE_SECONDS")
                           or ON_DEMAND_IDLE_SECONDS)
        if idle_seconds <= 0:
            raise ValueError
    except (TypeError, ValueError):
        print("FLUXIBRI_ON_DEMAND_IDLE_SECONDS must be a positive number.")
        return 2
    render_plist_generic(VISION_TEMPLATE, VISION_PLIST, {
        "@LABEL@": VISION_LABEL,
        "@PROXY_BIN@": str(REPO / "build/cargo.noindex/release/fluxibri-on-demand"),
        "@PYTHON@": str(VISION_PYTHON),
        "@PROXY@": str(ON_DEMAND_PROXY),
        "@SERVER@": str(VISION_SERVER),
        "@MODEL@": model,
        "@MODEL_NAME@": model,
        "@MAX_KV_SIZE@": str(window),
        "@PREFILL_STEP_SIZE@": str(prefill),
        "@HF_OFFLINE@": "0" if allow_download else "1",
        "@COMPILE_LOCATION@": os.environ.get(
            "UNSLOTH_COMPILE_LOCATION",
            str(Path.home() / ".cache" / "fluxibri" / "unsloth-compiled")),
        "@PORT@": str(VISION_PORT),
        "@BACKEND_PORT@": str(VISION_BACKEND_PORT),
        "@IDLE_SECONDS@": str(idle_seconds),
        "@WORKDIR@": str(VISION_ROOT),
        "@LOG@": str(VISION_LOG),
    }, VISION_LOG, dry=args.dry_run)
    if args.dry_run or args.no_start:
        return 0
    return bootstrap_label(VISION_LABEL, local_service_url("127.0.0.1", VISION_PORT) + "/healthz",
                           VISION_LOG, wait_s=30)


def install_local_workers(args):
    """Install optional local model proxies when their worker is provisioned."""
    status = 0
    try:
        idle = int(os.environ.get("FLUXIBRI_ON_DEMAND_IDLE_SECONDS")
                   or ON_DEMAND_IDLE_SECONDS)
        if idle <= 0:
            raise ValueError
    except (TypeError, ValueError):
        print("FLUXIBRI_ON_DEMAND_IDLE_SECONDS must be a positive number.")
        return 2
    if (REPO / "workers/apple-image/.venv/bin/python").is_file() and \
            (REPO / "models/flux2-klein-4b-q4").is_dir():
        render_plist_generic(IMAGE_TEMPLATE, IMAGE_PLIST, {
            "@LABEL@": IMAGE_LABEL,
            "@SCRIPT@": str(IMAGE_SCRIPT),
            "@WORKDIR@": str(REPO),
            "@LOG@": str(IMAGE_LOG),
        }, IMAGE_LOG, dry=args.dry_run)
        if not args.dry_run and not getattr(args, "no_start", False):
            status += bootstrap_label(
                IMAGE_LABEL, local_service_url("127.0.0.1", IMAGE_PORT) + "/healthz",
                IMAGE_LOG, wait_s=30)
    if UNSLOTH_PYTHON.is_file() and os.environ.get("FLUXIBRI_INSTALL_UNSLOTH", "1") != "0":
        render_plist_generic(UNSLOTH_TEMPLATE, UNSLOTH_PLIST, {
            "@LABEL@": UNSLOTH_LABEL,
            "@PROXY_BIN@": str(REPO / "build/cargo.noindex/release/fluxibri-on-demand"),
            "@PYTHON@": sys.executable,
            "@PROXY@": str(ON_DEMAND_PROXY),
            "@PORT@": str(UNSLOTH_PORT),
            "@BACKEND_PORT@": str(UNSLOTH_BACKEND_PORT),
            "@IDLE_SECONDS@": str(idle),
            "@START_TIMEOUT@": os.environ.get("FLUXIBRI_ON_DEMAND_START_TIMEOUT", "300"),
            "@WORKER_PYTHON@": str(UNSLOTH_PYTHON),
            "@WORKER_SERVER@": str(UNSLOTH_ROOT / "server.py"),
            "@MODEL@": os.environ.get("UNSLOTH_MODEL", UNSLOTH_MODEL_DEFAULT),
            "@MODEL_NAME@": os.environ.get("UNSLOTH_MODEL_NAME", "unsloth-mlx"),
            "@MAX_SEQ_LENGTH@": os.environ.get("UNSLOTH_MAX_SEQ_LENGTH", "4096"),
            "@MAX_REQUEST_BYTES@": os.environ.get("UNSLOTH_MAX_REQUEST_BYTES", "8388608"),
            "@MAX_OUTPUT_TOKENS@": os.environ.get("UNSLOTH_MAX_OUTPUT_TOKENS", "8192"),
            "@COMPILE_LOCATION@": os.environ.get(
                "UNSLOTH_COMPILE_LOCATION",
                str(Path.home() / ".cache" / "fluxibri" / "unsloth-compiled")),
            "@WORKDIR@": str(UNSLOTH_ROOT),
            "@LOG@": str(UNSLOTH_LOG),
        }, UNSLOTH_LOG, dry=args.dry_run)
        if not args.dry_run and not getattr(args, "no_start", False):
            status += bootstrap_label(
                UNSLOTH_LABEL, local_service_url("127.0.0.1", UNSLOTH_PORT) + "/healthz",
                UNSLOTH_LOG, wait_s=30)
    pixelart_python = REPO / "workers/pixelart/.venv/bin/python"
    if pixelart_python.is_file():
        render_plist_generic(PIXELART_TEMPLATE, PIXELART_PLIST, {
            "@LABEL@": PIXELART_LABEL,
            "@PROXY_BIN@": str(REPO / "build/cargo.noindex/release/fluxibri-on-demand"),
            "@PYTHON@": sys.executable,
            "@PROXY@": str(ON_DEMAND_PROXY),
            "@PORT@": str(PIXELART_PORT),
            "@BACKEND_PORT@": str(PIXELART_BACKEND_PORT),
            "@IDLE_SECONDS@": str(idle),
            "@START_TIMEOUT@": os.environ.get("FLUXIBRI_ON_DEMAND_START_TIMEOUT", "300"),
            "@MAX_EDGE@": os.environ.get("FLUXIBRI_PIXELART_MAX_EDGE", "4096"),
            "@MAX_TARGET_EDGE@": os.environ.get("FLUXIBRI_PIXELART_MAX_TARGET_EDGE", "5120"),
            "@XPIXEL_BITS@": os.environ.get("FLUXIBRI_XPIXEL_BITS", "4"),
            "@WORKER_PYTHON@": str(pixelart_python),
            "@WORKER_SERVER@": str(REPO / "workers/pixelart/server.py"),
            "@WORKDIR@": str(REPO / "workers/pixelart"),
            "@LOG@": str(PIXELART_LOG),
        }, PIXELART_LOG, dry=args.dry_run)
        if not args.dry_run and not getattr(args, "no_start", False):
            status += bootstrap_label(
                PIXELART_LABEL, local_service_url("127.0.0.1", PIXELART_PORT) + "/healthz",
                PIXELART_LOG, wait_s=30)
    llama_server = shutil.which("llama-server")
    if llama_server and CODE_MODEL.is_file():
        render_plist_generic(CODE_TEMPLATE, CODE_PLIST, {
            "@LABEL@": CODE_LABEL,
            "@PROXY_BIN@": str(REPO / "build/cargo.noindex/release/fluxibri-on-demand"),
            "@PYTHON@": sys.executable,
            "@PROXY@": str(ON_DEMAND_PROXY),
            "@PORT@": str(CODE_PORT),
            "@BACKEND_PORT@": str(CODE_BACKEND_PORT),
            "@IDLE_SECONDS@": str(idle),
            "@LLAMA_SERVER@": llama_server,
            "@MODEL@": str(CODE_MODEL),
            "@ALIAS@": os.environ.get("FLUXIBRI_CODE_ALIAS", "smolswarm-9b"),
            "@CTX@": "65536",
            "@SLOTS@": "2",
            "@WORKDIR@": str(REPO),
            "@LOG@": str(CODE_LOG),
        }, CODE_LOG, dry=args.dry_run)
        legacy_ok = True
        if not getattr(args, "no_start", False) and loaded(LEGACY_CODE_LABEL):
            uid = os.getuid()
            run(["launchctl", "bootout", "gui/%d/%s" % (uid, LEGACY_CODE_LABEL)],
                dry=args.dry_run, check=False)
            if not args.dry_run and not wait_for_unload(LEGACY_CODE_LABEL):
                print("%s did not unload before installing %s."
                      % (LEGACY_CODE_LABEL, CODE_LABEL), file=sys.stderr)
                status += 1
                legacy_ok = False
        if legacy_ok and LEGACY_CODE_PLIST.exists():
            print("$ rm %s" % LEGACY_CODE_PLIST)
            if not args.dry_run:
                LEGACY_CODE_PLIST.unlink()
        if legacy_ok and not args.dry_run and not getattr(args, "no_start", False):
            status += bootstrap_label(
                CODE_LABEL, local_service_url("127.0.0.1", CODE_PORT) + "/healthz",
                CODE_LOG, wait_s=30)
    return status


PATH_MARKER = "# Fluxibri command (scripts/setup.py)"
PATH_LINE = 'export PATH="$HOME/.local/bin:$PATH"'


def ensure_command_path(dry=False):
    """Make ~/.local/bin reachable in a new terminal, without touching a
    PATH that already works. Returns True when the shell rc was changed."""
    if str(BIN_DIR) in os.environ.get("PATH", "").split(os.pathsep):
        return False
    rc = Path.home() / ".zshrc"
    text = rc.read_text(encoding="utf-8") if rc.exists() else ""
    if PATH_MARKER in text:
        return False
    print("$ add %s to PATH in %s" % (BIN_DIR, rc))
    if not dry:
        with rc.open("a", encoding="utf-8") as handle:
            handle.write("\n%s\n%s\n" % (PATH_MARKER, PATH_LINE))
    return True


def install_launcher(dry=False, start=True):
    """The non-terminal entry points: a shell command and the menu-bar app.

    Both are derived from this checkout and may be refreshed on every
    install. The household env file is the one thing that is never touched.
    """
    print("$ link %s -> %s" % (BIN_LINK, REPO / "bin/fluxibri.py"))
    owned = launcher_link_owned()
    if not owned and (BIN_LINK.is_symlink() or BIN_LINK.exists()):
        print("Existing command belongs to another installation: %s" % BIN_LINK)
        return 1
    if not dry and (not owned or BIN_LINK.resolve() != REPO / "bin/fluxibri.py"):
        BIN_DIR.mkdir(parents=True, exist_ok=True)
        if owned:
            BIN_LINK.unlink()
        BIN_LINK.symlink_to(REPO / "bin/fluxibri.py")
    ensure_command_path(dry=dry)
    if not (shutil.which("swiftc") and shutil.which("cargo")):
        print("The optional menu-bar app requires Rust (cargo) and the macOS command-line tools (swiftc).")
        return 0
    command = [sys.executable, str(REPO / "scripts/build_app.py"), "--install"]
    if not start:
        command.append("--no-start")
    if dry:
        print("$ " + " ".join(command))
    elif subprocess.call(command):
        print("The menu-bar app could not be installed. The terminal client is available. To retry the app, run make app.")
    return 0


def launcher_link_owned():
    if not BIN_LINK.is_symlink():
        return False
    try:
        target = BIN_LINK.resolve()
    except (OSError, RuntimeError):
        return False
    return (target == REPO / "bin/fluxibri.py" or
            (target.parts[-2:] == ("bin", "fluxibri.py")
             and (target.parents[1] / "fluxibri" / "api.py").is_file()))


def uninstall_launcher(dry=False):
    if __package__:
        from .build_app import owns_bundle, stop_app
    else:
        from build_app import owns_bundle, stop_app
    status = 0
    if launcher_link_owned():
        print("$ rm %s" % BIN_LINK)
        if not dry:
            BIN_LINK.unlink()
    if owns_bundle(MENUBAR_APP):
        print("$ remove %s" % MENUBAR_APP)
        if not dry:
            if stop_app(MENUBAR_APP):
                shutil.rmtree(MENUBAR_APP)
            else:
                status = 1
                print("Close the installed Fluxibri app and repeat the uninstall.")
    if not dry:
        rc = Path.home() / ".zshrc"
        if rc.is_file():
            contents = rc.read_text(encoding="utf-8")
            installer_block = "\n%s\n%s\n" % (PATH_MARKER, PATH_LINE)
            if installer_block in contents:
                rc.write_text(contents.replace(installer_block, "", 1), encoding="utf-8")
    return status


def harness_launch_fields():
    """Resolve the same storage and Pi executable for the two local services."""
    if str(REPO) not in sys.path:
        sys.path.insert(0, str(REPO))
    from fluxibri.config import default_memory_dir, default_tasks_dir

    pi_bin = os.environ.get("FLUXIBRI_PI_BIN") or shutil.which("pi") or "pi"
    path_parts = [part for part in os.environ.get("PATH", "").split(os.pathsep) if part]
    pi_dir = str(Path(pi_bin).parent) if os.path.isabs(pi_bin) else ""
    if pi_dir and pi_dir not in path_parts:
        path_parts.insert(0, pi_dir)
    for candidate in ("/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"):
        if candidate not in path_parts:
            path_parts.append(candidate)
    return {
        "@PYTHON@": sys.executable, "@ROOT@": str(REPO),
        "@CONFIG@": str(SESSIOND_CONFIG), "@PATH@": os.pathsep.join(path_parts),
        "@PI_BIN@": pi_bin, "@TASKS@": str(default_tasks_dir(REPO).expanduser().resolve()),
        "@MEMORY@": str(default_memory_dir().resolve()),
    }


def install_session_service(args, start=True, restart=True, gate_url=None):
    """Create the durable local session broker as one per-user service."""
    if workstation_config() is None:
        return 1
    fields = harness_launch_fields()
    if not args.dry_run:
        SESSIOND_CONFIG.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    if not SESSIOND_CONFIG.exists():
        print("$ create %s" % SESSIOND_CONFIG)
        if not args.dry_run:
            config = default_config()
            if gate_url is not None:
                config["runtime"].update(gate_url=gate_url, chat_url=chat_url_for_gate(gate_url))
            _atomic_write_private(SESSIOND_CONFIG, json.dumps(config, indent=2) + "\n", mode=0o600)
    if args.dry_run:
        print("$ render %s -> %s" % (SESSIOND_TEMPLATE, SESSIOND_PLIST))
        if not start:
            print("(dry-run: session service not started)")
        return 0
    render_plist_generic(SESSIOND_TEMPLATE, SESSIOND_PLIST, {
        **fields,
        "@LABEL@": SESSIOND_LABEL,
        "@SOCKET@": str(SESSIOND_SOCKET),
        "@LOG@": str(SESSIOND_LOG),
    }, SESSIOND_LOG, dry=args.dry_run)
    if args.dry_run or not start:
        return 0
    uid = os.getuid()
    if loaded(SESSIOND_LABEL):
        if not restart:
            try:
                from fluxibri.api import ControlClient
                hello = ControlClient(SESSIOND_SOCKET, timeout=1).call("system.hello")
                if hello.get("protocol") == 1:
                    print("Fluxibri session service is already running (%s)" % SESSIOND_SOCKET)
                    return 0
            except (OSError, ConnectionError, ValueError):
                pass
        run(["launchctl", "bootout", "gui/%d/%s" % (uid, SESSIOND_LABEL)], check=False)
        if not wait_for_unload(SESSIOND_LABEL):
            return 1
    run(["launchctl", "enable", "gui/%d/%s" % (uid, SESSIOND_LABEL)], check=False)
    result = run(["launchctl", "bootstrap", "gui/%d" % uid,
                  str(SESSIOND_PLIST)], check=False)
    if result.returncode != 0 and not loaded(SESSIOND_LABEL):
        print("session service could not be loaded from %s" % SESSIOND_PLIST)
        return 1
    deadline = time.time() + 20
    while time.time() < deadline:
        try:
            from fluxibri.api import ControlClient
            hello = ControlClient(SESSIOND_SOCKET, timeout=1).call("system.hello")
            if hello.get("protocol") == 1:
                print("Fluxibri session service is ready (%s)" % SESSIOND_SOCKET)
                return 0
        except (OSError, ConnectionError, ValueError):
            time.sleep(0.5)
    print("session service did not answer; log: %s" % SESSIOND_LOG)
    return 1


def stop_session_service(dry=False, remove=False):
    """Stop the per-user session service; optionally remove its LaunchAgent."""
    uid = os.getuid()
    if loaded(SESSIOND_LABEL):
        run(["launchctl", "bootout", "gui/%d/%s" % (uid, SESSIOND_LABEL)],
            dry=dry, check=False)
    if remove and SESSIOND_PLIST.exists():
        print("$ rm %s" % SESSIOND_PLIST)
        if not dry:
            SESSIOND_PLIST.unlink()
    return 0


def install_scheduler(args, start=True):
    target = "gui/%d" % os.getuid()
    job = target + "/" + SCHEDULER_LABEL
    fields = harness_launch_fields()
    only = getattr(args, "model3d_only", False)
    if getattr(args, "install_gate", False) and SCHEDULER_PLIST.is_file():
        with SCHEDULER_PLIST.open("rb") as current:
            only = plistlib.load(current).get("EnvironmentVariables", {}).get("FLUXIBRI_MODEL3D_ONLY") == "1"
    if start and not args.dry_run and not only and not shutil.which(fields["@PI_BIN@"]):
        print("Pi is unavailable. Install Pi before starting the background scheduler.")
        return 1
    render_plist_generic(SCHEDULER_TEMPLATE, SCHEDULER_PLIST, {
        **fields, "@LABEL@": SCHEDULER_LABEL, "@LOG@": str(SCHEDULER_LOG),
        "@MODEL3D_ONLY@": "1" if only else "0",
    }, SCHEDULER_LOG, dry=args.dry_run)
    if not start:
        return 0
    if loaded(SCHEDULER_LABEL):
        run(["launchctl", "bootout", job], dry=args.dry_run, check=False)
        if not args.dry_run and not wait_for_unload(SCHEDULER_LABEL):
            return 1
    run(["launchctl", "enable", job], dry=args.dry_run, check=False)
    return run(["launchctl", "bootstrap", target, str(SCHEDULER_PLIST)],
               dry=args.dry_run, check=False).returncode


def stop_scheduler(dry=False):
    job = "gui/%d/%s" % (os.getuid(), SCHEDULER_LABEL)
    if loaded(SCHEDULER_LABEL):
        run(["launchctl", "bootout", job], dry=dry, check=False)
        if not dry and not wait_for_unload(SCHEDULER_LABEL):
            return 1
    if SCHEDULER_PLIST.exists():
        return run(["launchctl", "disable", job], dry=dry, check=False).returncode
    return 0


def demo_start_values():
    values = {"@BIND@": os.environ.get("FLUXIBRI_PLANT_BIND") or
              installed_argument(PLANT_PLIST, "--bind", "127.0.0.1")}
    for argument, variable, placeholder, default, limit in (
            ("--start-hour", "FLUXIBRI_PLANT_START_HOUR", "@START_HOUR@", DEMO_START_HOUR, 24),
            ("--start-soc", "FLUXIBRI_PLANT_START_SOC", "@START_SOC@", DEMO_START_SOC, 100)):
        value = os.environ.get(variable)
        if value is None:
            value = installed_argument(PLANT_PLIST, argument, default)
        try:
            if not 0 <= float(value) <= limit:
                raise ValueError
        except (TypeError, ValueError):
            print("%s must be between 0 and %d." % (variable, limit))
            return None
        values[placeholder] = value
    return values


def build_gate_binary(dry=False):
    """Build the production Rust Powergate and on-demand worker proxy binaries."""
    manifests = [RUST_GATE_MANIFEST]
    if ON_DEMAND_RUST_MANIFEST.is_file():
        manifests.append(ON_DEMAND_RUST_MANIFEST)
    commands = [
        ["cargo", "build", "--locked", "--release", "--manifest-path", str(manifest)]
        for manifest in manifests
    ]
    for command in commands:
        print("$ " + " ".join(command))
    if dry:
        return 0
    if not shutil.which("cargo"):
        print("Rust toolchain (cargo) is required to build Powergate.", file=sys.stderr)
        return 1
    for command in commands:
        result = subprocess.run(command, cwd=REPO)
        if result.returncode:
            return result.returncode
    return 0


def install_gate(args):
    """Gate + demo plant as services. Idempotent; the env file is household
    truth and is never overwritten once it exists."""
    workstation = workstation_config()
    if workstation is None:
        return 1
    settings = workstation_gate_settings()
    if settings is None:
        return 1
    meter = urllib.parse.urlsplit(settings.endpoint)
    demo = (meter.scheme == "http" and meter.port == PLANT_PORT_DEFAULT
            and meter.hostname in ("127.0.0.1", "localhost") and meter.path == "/energy")
    plant_start = demo_start_values() if demo else {}
    if plant_start is None:
        return 1
    gate_url = local_service_url(settings.bind, settings.port)
    gate_host = urllib.parse.urlsplit(gate_url).hostname
    loopback = gate_host == "localhost"
    try:
        loopback = loopback or ipaddress.ip_address(gate_host).is_loopback
    except ValueError:
        pass
    client_url = gate_url if loopback else local_service_url("127.0.0.1", settings.port)
    if SESSIOND_CONFIG.exists():
        existing = workstation["runtime"]["gate_url"]
        connection = urllib.parse.urlsplit(existing)
        if (connection.port or (443 if connection.scheme == "https" else 80)) != settings.port:
            print("The clients use %s from %s. This Powergate listens at %s. "
                  "Update runtime.gate_url if the clients should use this gate."
                  % (existing, SESSIOND_CONFIG, gate_url))
    if not (loopback or settings.bind in ("0.0.0.0", "::")):
        print("Local clients require a loopback connection to Powergate. "
              "Use a loopback address in POWERGATE_BIND or configure a local proxy.")
    if not args.dry_run and not gate_env_ready():
        return 1
    if build_gate_binary(dry=args.dry_run):
        return 1
    if not args.dry_run and not GATE_BINARY.is_file():
        print("Powergate binary was not produced at %s" % GATE_BINARY, file=sys.stderr)
        return 1
    render_plist_generic(GATE_TEMPLATE, GATE_PLIST, {
        "@LABEL@": GATE_LABEL,
        "@GATE_BIN@": str(GATE_BINARY),
        "@ENV@": str(GATE_ENV),
        "@WORKDIR@": str(REPO),
        "@LOG@": str(GATE_LOG),
    }, GATE_LOG, dry=args.dry_run)
    if demo:
        # Other household gates can read the demo meter on the same day.
        render_plist_generic(PLANT_TEMPLATE, PLANT_PLIST, {
            "@LABEL@": PLANT_LABEL,
            "@PYTHON@": sys.executable,
            "@PLANT@": str(REPO / "scripts/plant_sim.py"),
            "@PORT@": str(PLANT_PORT_DEFAULT),
            **plant_start,
            "@WORKDIR@": str(REPO),
            "@LOG@": str(PLANT_LOG),
        }, PLANT_LOG, dry=args.dry_run)
    status = 0
    start = not (args.dry_run or args.no_start)
    if start:
        if demo:
            plant_url = local_service_url(plant_start["@BIND@"], PLANT_PORT_DEFAULT)
            status += bootstrap_label(PLANT_LABEL, plant_url + "/energy", PLANT_LOG)
        status += bootstrap_label(GATE_LABEL, gate_url + "/power", GATE_LOG)
    if not (args.dry_run or args.core):
        model = vision_model()
        allow_download = args.prepare_model and start and prepare_vision(model)
        if install_vision(args, model, allow_download):
            print("Optional vision worker unavailable (:%d). Run bash install.sh "
                  "in a terminal to set it up." % VISION_PORT)
        status += install_local_workers(args)
    status += install_session_service(args, start=start, gate_url=client_url)
    if SCHEDULER_PLIST.exists():
        status += install_scheduler(args, start=start and loaded(SCHEDULER_LABEL))
    status += install_launcher(dry=args.dry_run, start=start)
    if args.dry_run:
        print("(dry run: services were not started)")
    return 1 if status else 0


def uninstall_gate(args):
    uid = os.getuid()
    status = 0
    for label in (SCHEDULER_LABEL, SESSIOND_LABEL, GATE_LABEL, PLANT_LABEL,
                  VISION_LABEL, IMAGE_LABEL, PIXELART_LABEL, CODE_LABEL,
                  LEGACY_CODE_LABEL, UNSLOTH_LABEL):
        if loaded(label):
            run(["launchctl", "bootout", "gui/%d/%s" % (uid, label)],
                dry=args.dry_run, check=False)
            if not args.dry_run and not wait_for_unload(label):
                status = 1
                print("Could not unload %s. Its LaunchAgent was kept." % label)
                continue
        plist = PLIST_DIR / (label + ".plist")
        if plist.exists() and not args.dry_run:
            plist.unlink()
            print("$ rm %s" % plist)
    status |= uninstall_launcher(dry=args.dry_run)
    print("Kept household configuration in %s." % GATE_ENV_DIR)
    return status


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--check-install", action="store_true",
                        help="check the Mac installer requirements")
    action.add_argument("--dev-on", action="store_true",
                        help="generous local development energy (temporary)")
    action.add_argument("--dev-off", action="store_true",
                        help="restore the gate policy from before --dev-on")
    action.add_argument("--dev-status", action="store_true",
                        help="show whether development energy is active")
    action.add_argument("--install-gate", action="store_true",
                        help="gate + demo plant as services (the ask-path)")
    action.add_argument("--uninstall-gate", action="store_true",
                        help="remove the gate and demo-plant agents")
    action.add_argument("--start-session", action="store_true",
                        help="install or start the per-user session service")
    action.add_argument("--stop-session", action="store_true",
                        help="stop the per-user session service")
    action.add_argument("--restart-session", action="store_true",
                        help="restart the per-user session service")
    action.add_argument("--start-scheduler", action="store_true",
                        help="install or start the per-user background scheduler")
    action.add_argument("--stop-scheduler", action="store_true",
                        help="stop the background scheduler and disable it at login")
    parser.add_argument("--no-start", action="store_true",
                        help="write the install files without starting agents or opening the app")
    parser.add_argument("--core", action="store_true",
                        help="with --install-gate: skip the optional model worker")
    parser.add_argument("--model3d-only", action="store_true", help="start only 3D background work")
    parser.add_argument("--prepare-model", action="store_true",
                        help="with --install-gate: ask before preparing the optional model")
    parser.add_argument("--dry-run", action="store_true", help="print commands, change nothing")
    args = parser.parse_args(argv)

    if args.check_install:
        return check_workstation()
    dev_flags = (args.dev_on or args.dev_off or args.dev_status)
    if not (args.install_gate or args.uninstall_gate or args.start_session
            or args.stop_session or args.restart_session or args.start_scheduler
            or args.stop_scheduler or dev_flags):
        return check_workstation()
    if args.dev_status:
        if DEV_MODE_MARKER.exists():
            try:
                marker = json.loads(DEV_MODE_MARKER.read_text(encoding="utf-8"))
            except (OSError, ValueError) as error:
                print("development marker is unreadable: %s" % error, file=sys.stderr)
                return 1
            print("development energy active since %s"
                  % marker.get("created", "unknown"))
            return 0
        print("development energy off; production gate policy is active")
        return 0
    if args.dev_on or args.dev_off:
        return set_development_mode(args.dev_on, dry=args.dry_run)
    if args.start_session:
        return install_session_service(args, restart=False)
    if args.stop_session:
        return stop_session_service(dry=args.dry_run)
    if args.restart_session:
        return install_session_service(args, restart=True)
    if args.start_scheduler:
        return install_scheduler(args)
    if args.stop_scheduler:
        return stop_scheduler(dry=args.dry_run)
    if args.install_gate:
        return install_gate(args)
    if args.uninstall_gate:
        return uninstall_gate(args)
    return check_workstation()


if __name__ == "__main__":
    sys.exit(main())
