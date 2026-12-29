#!/usr/bin/env python3
"""Guided, idempotent installer for the optional external EdgeEver workspace.

EdgeEver (AGPL-3.0) runs strictly outside MIT-licensed ``fluxibri_core`` as a
separate lightweight container (single Bun + SQLite process). This routine
follows ``scripts/install_remote.sh`` conventions: SSH targets come from
``~/.fluxibri/hosts.json`` (never committed), existing ``.env`` passwords are
preserved, web-login credentials are saved locally in macOS Keychain (or a
``0600`` JSON fallback on Linux), and ``--dry-run`` prints every action
without changing anything.

Examples:
    python3 scripts/install_edgeever.py
    python3 scripts/install_edgeever.py --device fluxibri-server --dry-run
    python3 scripts/install_edgeever.py --device fluxibri-server --install-docker
    python3 scripts/install_edgeever.py --local --memory-limit 512m
    python3 scripts/install_edgeever.py --configure-only --url http://node:8787
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import getpass
import http.cookiejar
import ipaddress
import json
import os
from pathlib import Path
import platform
import re
import secrets
import shlex
import shutil
import subprocess
import sys
import tempfile
import time
from typing import Callable, Dict, List, Optional, Sequence, Tuple
import urllib.error
import urllib.parse
import urllib.request

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.edgeever_bridge import EdgeEverError, load_edgeever_login, save_edgeever_login

if __package__:
    from ._hosts import load_hosts, load_profiles, validate_ssh_target
else:
    from _hosts import load_hosts, load_profiles, validate_ssh_target

COMPOSE_SOURCE = REPO / "deploy" / "optional" / "edgeever" / "compose.yaml"
DEFAULT_CONFIG_PATH = Path.home() / ".fluxibri" / "edgeever.json"
DEFAULT_IMAGE = "ghcr.io/tianma-if/edgeever"
DEFAULT_VERSION = "v2.43.0"
DEFAULT_PORT = 8787
DEFAULT_MEM_LIMIT = "512m"
DEFAULT_NOTEBOOK = "Fluxibri Workspace"
DEFAULT_REMOTE_DIR = "$HOME/fluxibri-edgeever"

MEM_LIMIT_RE = re.compile(r"^[1-9]\d{0,5}[mMgG]$")
VERSION_RE = re.compile(r"^[A-Za-z0-9._-]+$")
KERNEL_RE = re.compile(r"(\d+)\.(\d+)")


def preferred_devices(repo: Path = REPO) -> Tuple[str, ...]:
    """Return host devices ordered by declarative `edgeever_priority` in install.json."""
    ranked: List[Tuple[int, str]] = []
    for device, data in load_profiles(repo).items():
        priority = data.get("edgeever_priority")
        if type(priority) is int and priority >= 0:
            ranked.append((priority, device))
    ranked.sort()
    return tuple(device for _, device in ranked)


@dataclass(frozen=True)
class HostProbe:
    ok: bool
    os_name: str = ""
    kernel: str = ""
    arch: str = ""
    mem_avail_mb: int = 0
    disk_avail_gb: float = 0.0
    has_docker: bool = False
    has_compose: bool = False
    daemon_running: bool = False
    error: str = ""


def parse_kernel_version(raw: str) -> Optional[Tuple[int, int]]:
    match = KERNEL_RE.search(str(raw or ""))
    if not match:
        return None
    return int(match.group(1)), int(match.group(2))


def is_kernel_supported(raw: str, minimum: Tuple[int, int] = (5, 6)) -> bool:
    parsed = parse_kernel_version(raw)
    return parsed is not None and parsed >= minimum


def validate_mem_limit(value: str) -> str:
    cleaned = str(value or "").strip()
    if not MEM_LIMIT_RE.fullmatch(cleaned):
        raise ValueError(
            f"invalid memory limit {value!r}: expected e.g. 256m, 512m, or 1g"
        )
    return cleaned.lower()


def validate_port(value: int) -> int:
    port = int(value)
    if not (1 <= port <= 65535):
        raise ValueError(f"invalid port {value!r}: must be 1..65535")
    return port


def validate_version(value: str) -> str:
    cleaned = str(value or "").strip()
    if not cleaned or not VERSION_RE.fullmatch(cleaned):
        raise ValueError(f"invalid EdgeEver image tag {value!r}")
    return cleaned


def validate_bind(value: str) -> str:
    """Validate an IPv4 or IPv6 bind address (including loopback and 0.0.0.0)."""
    cleaned = str(value or "").strip()
    if not cleaned:
        raise ValueError("invalid bind address '': expected an IPv4 or IPv6 address")
    unwrapped = cleaned[1:-1] if cleaned.startswith("[") and cleaned.endswith("]") else cleaned
    try:
        addr = ipaddress.ip_address(unwrapped)
    except ValueError as exc:
        raise ValueError(
            f"invalid bind address {value!r}: expected an IPv4 or IPv6 address "
            "(e.g. 127.0.0.1, 0.0.0.0, or host IP)"
        ) from exc
    return str(addr)


def default_remote_bind(target: str) -> str:
    """Derive a safe default remote container bind address from an SSH target.

    When the SSH host is a literal IPv4/IPv6 address, bind to that interface
    instead of ``0.0.0.0`` (Docker's iptables rules bypass UFW on ``0.0.0.0``).
    For hostnames or aliases, fail safe to loopback ``127.0.0.1``.
    """
    host = hostname_from_ssh_target(target).strip()
    if host.startswith("[") and host.endswith("]"):
        host = host[1:-1]
    try:
        return str(ipaddress.ip_address(host))
    except ValueError:
        return "127.0.0.1"


def _url_host(host: str) -> str:
    cleaned = str(host or "").strip()
    if ":" in cleaned and not (cleaned.startswith("[") and cleaned.endswith("]")):
        return f"[{cleaned}]"
    return cleaned


def recommend_device(hosts: Dict[str, str], *, repo: Path = REPO) -> Optional[str]:
    for name in preferred_devices(repo):
        if hosts.get(name):
            return name
    for name in sorted(hosts):
        if hosts.get(name):
            return name
    return None


def hostname_from_ssh_target(target: str) -> str:
    cleaned = str(target or "").strip()
    if "@" in cleaned:
        return cleaned.split("@", 1)[1]
    return cleaned


def macos_docker_warning(system: Optional[str] = None, hosts: Optional[Dict[str, str]] = None) -> str:
    sys_name = system if system is not None else platform.system()
    if sys_name != "Darwin":
        return ""
    rec = recommend_device(hosts or {})
    hint = (
        f"Empfehlung: Nutze deinen Linux-Node '{rec}' "
        f"(z. B. `python3 scripts/install_edgeever.py --device {rec}`) — "
        "dort gibt es 0 MB VM-Overhead."
        if rec
        else "Empfehlung: Installiere EdgeEver auf einem kleinen Linux-Node im LAN "
        "(0 MB VM-Overhead) oder nutze Colima/OrbStack mit kleinerem RAM-Limit."
    )
    return (
        "Hinweis zu Docker auf macOS: Docker Desktop startet eine dauerhafte "
        "Linux-VM, die oft 2–4+ GiB RAM im Leerlauf belegt. EdgeEver selbst ist "
        "nur ein kleiner Bun+SQLite-Prozess.\n"
        f"  {hint}"
    )


def render_env(
    *,
    password: str,
    bind: str,
    port: int,
    mem_limit: str,
    version: str = DEFAULT_VERSION,
    image: str = DEFAULT_IMAGE,
) -> str:
    validated_bind = validate_bind(bind)
    validated_port = validate_port(port)
    validated_mem = validate_mem_limit(mem_limit)
    validated_ver = validate_version(version)
    lines = [
        f"EDGE_EVER_IMAGE={image}",
        f"EDGE_EVER_VERSION={validated_ver}",
        f"EDGE_EVER_BIND={validated_bind}",
        f"EDGE_EVER_PORT={validated_port}",
        f"EDGE_EVER_MEM_LIMIT={validated_mem}",
        f"EDGE_EVER_AUTH_PASSWORD={password}",
        "",
    ]
    return "\n".join(lines)


def write_edgeever_config(
    *,
    url: str,
    token: str,
    notebook: str = DEFAULT_NOTEBOOK,
    path: Optional[Path] = None,
) -> Path:
    cfg_path = path or DEFAULT_CONFIG_PATH
    cleaned_url = str(url or "").strip().rstrip("/")
    parsed = urllib.parse.urlparse(cleaned_url)
    if parsed.scheme not in ("http", "https") or not parsed.netloc:
        raise ValueError(f"invalid EdgeEver URL {url!r}: expected http(s)://host:port")
    cleaned_token = str(token or "").strip()
    if not cleaned_token:
        raise ValueError("MCP token must not be empty")
    cfg_path.parent.mkdir(parents=True, exist_ok=True)
    payload = {
        "url": cleaned_url,
        "token": cleaned_token,
        "notebook": str(notebook or DEFAULT_NOTEBOOK).strip() or DEFAULT_NOTEBOOK,
        "enabled": True,
    }
    raw = json.dumps(payload, indent=2, ensure_ascii=False) + "\n"
    fd, tmp_name = tempfile.mkstemp(prefix=f".{cfg_path.name}.", suffix=".tmp", dir=str(cfg_path.parent))
    tmp = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            os.fchmod(handle.fileno(), 0o600)
            handle.write(raw)
        os.replace(tmp, cfg_path)
    except BaseException:
        tmp.unlink(missing_ok=True)
        raise
    return cfg_path


def read_existing_config(path: Optional[Path] = None) -> Dict[str, object]:
    cfg_path = path or DEFAULT_CONFIG_PATH
    try:
        if not cfg_path.is_file():
            return {}
        raw = json.loads(cfg_path.read_text(encoding="utf-8"))
        return raw if isinstance(raw, dict) else {}
    except (OSError, ValueError):
        return {}


def parse_probe_output(output: str) -> HostProbe:
    kv: Dict[str, str] = {}
    for line in str(output or "").splitlines():
        if "=" in line:
            k, v = line.split("=", 1)
            kv[k.strip()] = v.strip()
    try:
        mem_mb = int(kv.get("MEM_AVAIL_MB") or "0")
    except ValueError:
        mem_mb = 0
    try:
        disk_gb = float(kv.get("DISK_AVAIL_GB") or "0")
    except ValueError:
        disk_gb = 0.0
    return HostProbe(
        ok=True,
        os_name=kv.get("OS", ""),
        kernel=kv.get("KERNEL", ""),
        arch=kv.get("ARCH", ""),
        mem_avail_mb=mem_mb,
        disk_avail_gb=disk_gb,
        has_docker=kv.get("DOCKER") == "1",
        has_compose=kv.get("COMPOSE") == "1",
        daemon_running=kv.get("DAEMON") == "1",
    )


def _ssh_base(target: str, key: str = "") -> List[str]:
    cmd = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "StrictHostKeyChecking=yes"]
    if key:
        cmd += ["-o", "IdentitiesOnly=yes", "-i", key]
    cmd += ["--", target]
    return cmd


_PROBE_SHELL = (
    'printf "OS=%s\\nKERNEL=%s\\nARCH=%s\\n" "$(uname -s)" "$(uname -r)" "$(uname -m)"; '
    'if command -v free >/dev/null 2>&1; then '
    '  awk \'/^Mem:/ {print "MEM_AVAIL_MB=" $7}\' <(free -m); '
    'else echo "MEM_AVAIL_MB=0"; fi; '
    'df -Pk / 2>/dev/null | awk \'NR==2 {printf "DISK_AVAIL_GB=%.1f\\n", $4/1024/1024}\'; '
    'if command -v docker >/dev/null 2>&1; then echo "DOCKER=1"; else echo "DOCKER=0"; fi; '
    'if docker compose version >/dev/null 2>&1; then echo "COMPOSE=1"; else echo "COMPOSE=0"; fi; '
    'if docker info >/dev/null 2>&1; then echo "DAEMON=1"; else echo "DAEMON=0"; fi'
)


def probe_local() -> HostProbe:
    if platform.system() == "Darwin":
        docker = shutil.which("docker") is not None
        compose = False
        daemon = False
        if docker:
            compose = subprocess.run(
                ["docker", "compose", "version"], capture_output=True
            ).returncode == 0
            daemon = subprocess.run(
                ["docker", "info"], capture_output=True
            ).returncode == 0
        stat = shutil.disk_usage("/")
        return HostProbe(
            ok=True,
            os_name="Darwin",
            kernel=platform.release(),
            arch=platform.machine(),
            mem_avail_mb=0,
            disk_avail_gb=round(stat.free / (1024 ** 3), 1),
            has_docker=docker,
            has_compose=compose,
            daemon_running=daemon,
        )
    r = subprocess.run(["bash", "-c", _PROBE_SHELL], capture_output=True, text=True)
    if r.returncode != 0:
        return HostProbe(ok=False, error=r.stderr.strip() or "local probe failed")
    return parse_probe_output(r.stdout)


def probe_remote(target: str, key: str = "") -> HostProbe:
    r = subprocess.run(
        [*_ssh_base(target, key), f"bash -c {shlex.quote(_PROBE_SHELL)}"],
        capture_output=True,
        text=True,
    )
    if r.returncode != 0:
        err = (r.stderr or "").strip().replace(target, "<host>")
        return HostProbe(ok=False, error=err or f"ssh failed (exit {r.returncode})")
    return parse_probe_output(r.stdout)


def docker_install_command() -> str:
    return (
        "sudo apt-get update && "
        "sudo apt-get install -y docker.io docker-compose-v2 && "
        "sudo systemctl enable --now docker && "
        "sudo usermod -aG docker \"$USER\""
    )


def wait_for_health(
    url: str,
    *,
    timeout_s: float = 90.0,
    interval_s: float = 2.0,
    opener: Optional[Callable[..., object]] = None,
) -> bool:
    health_url = url.rstrip("/") + "/api/health"
    deadline = time.monotonic() + timeout_s
    fetch = opener or urllib.request.urlopen
    while time.monotonic() < deadline:
        try:
            with fetch(health_url, timeout=4) as resp:  # type: ignore[attr-defined]
                if getattr(resp, "status", 200) == 200:
                    return True
        except (OSError, urllib.error.URLError, ValueError):
            pass
        time.sleep(interval_s)
    return False


def _print_probe(label: str, probe: HostProbe) -> None:
    if not probe.ok:
        print(f"✗ {label} nicht erreichbar: {probe.error}")
        return
    parts = [f"{probe.os_name} {probe.arch}", f"Kernel {probe.kernel}"]
    if probe.mem_avail_mb:
        parts.append(f"{probe.mem_avail_mb / 1024:.1f} GiB RAM frei")
    if probe.disk_avail_gb:
        parts.append(f"{probe.disk_avail_gb:.1f} GiB frei")
    print(f"✓ {label}: " + " · ".join(parts))
    if probe.has_docker and probe.has_compose and probe.daemon_running:
        print("  ✓ Docker & Docker Compose v2 laufen.")
    elif probe.has_docker and not probe.daemon_running:
        print("  ! Docker ist installiert, aber der Dienst läuft noch nicht.")
    else:
        print("  ! Docker / Docker Compose v2 noch nicht installiert.")


def _parse_env_text(raw: str) -> Dict[str, str]:
    values: Dict[str, str] = {}
    for line in str(raw or "").splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#") or "=" not in stripped:
            continue
        k, v = stripped.split("=", 1)
        values[k.strip()] = v.strip().strip("'\"")
    return values


def _store_login_and_report(username: str, password: str, *, dry_run: bool = False) -> None:
    """Save EdgeEver login securely without printing the raw password."""
    user = str(username or "admin").strip() or "admin"
    if dry_run:
        print("+ (dry-run) speichere Login lokal (macOS-Schlüsselbund / 0600-Datei, kein Passwort-Log)")
        return
    if not password:
        return
    try:
        store = save_edgeever_login(user, password)
    except EdgeEverError:
        print("! Login konnte nicht lokal gespeichert werden (bitte in Fluxibri.app prüfen).")
        return
    label = "macOS-Schlüsselbund" if store == "keychain" else store
    print(f"✓ Login gespeichert ({label} · Benutzer: {user}).")
    print("  Abruf jederzeit in Fluxibri.app über „Login kopieren“ oder per CLI: fluxibri workspace login --copy")


def auto_provision_mcp(
    base_url: str,
    *,
    password: str,
    notebook: str = DEFAULT_NOTEBOOK,
    username: str = "admin",
    token_name: str = "fluxibri-local",
    config_path: Optional[Path] = None,
    timeout_s: float = 10.0,
    opener: Optional[object] = None,
) -> Optional[Path]:
    """Login, ensure the workspace notebook exists, issue a scoped MCP token, and save 0600 config.

    Never prints or logs passwords or tokens. Returns the written config path on
    success, or ``None`` if the server declines (e.g. MFA required).
    """
    if not password:
        return None
    base = base_url.rstrip("/")
    jar = http.cookiejar.CookieJar()
    http_opener = opener or urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

    def _api(method: str, path: str, payload: Optional[Dict[str, object]] = None) -> Dict[str, object]:
        body = json.dumps(payload).encode("utf-8") if payload is not None else None
        headers = {"Accept": "application/json"}
        if body is not None:
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(base + path, data=body, headers=headers, method=method)
        with http_opener.open(req, timeout=timeout_s) as resp:  # type: ignore[attr-defined]
            raw = resp.read().decode("utf-8")
            parsed = json.loads(raw) if raw.strip() else {}
            return parsed if isinstance(parsed, dict) else {}

    try:
        login = _api("POST", "/api/v1/auth/login", {"username": username or "admin", "password": password})
        if login.get("mfaRequired"):
            return None
        nb_resp = _api("GET", "/api/v1/notebooks")
        notebooks = nb_resp.get("notebooks") if isinstance(nb_resp.get("notebooks"), list) else []
        target = next(
            (n for n in notebooks if isinstance(n, dict)
             and str(n.get("name") or "").strip().casefold() == notebook.strip().casefold()),
            None,
        )
        if target is None:
            created = _api("POST", "/api/v1/notebooks", {"name": notebook})
            target = created.get("notebook") if isinstance(created.get("notebook"), dict) else created
        nb_id = str((target or {}).get("id") or "").strip()
        if not nb_id:
            return None
        tok_resp = _api("GET", "/api/v1/api-tokens")
        tokens = tok_resp.get("apiTokens") if isinstance(tok_resp.get("apiTokens"), list) else []
        existing = next(
            (t for t in tokens if isinstance(t, dict)
             and t.get("name") == token_name and not t.get("isRevoked")
             and t.get("token") and t.get("notebookAccessLevel") == "write"),
            None,
        )
        if existing is not None:
            token_value = str(existing["token"])
        else:
            created_tok = _api("POST", "/api/v1/api-tokens", {
                "name": token_name,
                "scopes": ["read:notebooks", "read:memos", "write:memos", "read:tags", "write:tags"],
                "notebookAccess": [{"notebookId": nb_id, "read": True, "write": True}],
                "notebookAccessLevel": "write",
            })
            tok_obj = created_tok.get("apiToken") if isinstance(created_tok.get("apiToken"), dict) else created_tok
            token_value = str((tok_obj or {}).get("token") or "").strip()
        if not token_value:
            return None
        return write_edgeever_config(url=base, token=token_value, notebook=notebook, path=config_path)
    except (OSError, ValueError, urllib.error.URLError, urllib.error.HTTPError):
        return None
    finally:
        try:
            _api("POST", "/api/v1/auth/logout", {})
        except Exception:
            pass


def _prompt_mcp_and_write_config(
    *,
    base_url: str,
    notebook: str,
    token: str,
    non_interactive: bool,
    dry_run: bool,
) -> None:
    existing = read_existing_config()
    chosen_token = token.strip()
    if not chosen_token and existing.get("token") and existing.get("url", "").rstrip("/") == base_url.rstrip("/"):
        chosen_token = str(existing["token"])
    print("\n── Nächster Schritt: Fluxibri verbinden (nur 1× nötig, z. B. bei aktivem MFA) ──")
    print(f"1. Öffne im Browser: {base_url} (Login: in Fluxibri.app auf „Login kopieren“ oder `fluxibri workspace login --copy`)")
    print(f"2. Erstelle ein Notizbuch namens: {notebook}")
    print("3. Öffne Profile → API / MCP → Custom access (Read/write) → nur dieses Notizbuch.")
    print("4. Optional: Settings → AI / Provider → Base URL = http://<dein-mac>:8091/v1, Model = agent")
    if not chosen_token and not non_interactive and not dry_run and sys.stdin.isatty():
        entered = getpass.getpass("\nMCP-Token hier einfügen (Enter zum Überspringen): ").strip()
        if entered:
            chosen_token = entered
    if not chosen_token:
        print(
            "\nSobald du den Token hast, speichere ihn sicher mit:\n"
            f"  python3 scripts/install_edgeever.py --configure-only --url {base_url}"
        )
        return
    if dry_run:
        print(f"+ (dry-run) schreibe {DEFAULT_CONFIG_PATH} (mode 0600) für {base_url} / {notebook}")
        return
    path = write_edgeever_config(url=base_url, token=chosen_token, notebook=notebook)
    print(f"✓ Verbindung gespeichert: {path} (mode 0600)")


def _choose_target_interactively(hosts: Dict[str, str]) -> Tuple[str, str]:
    order = preferred_devices()
    options: List[Tuple[str, str, str]] = []
    for name in sorted(hosts, key=lambda n: (order.index(n) if n in order else 99, n)):
        options.append(("remote", name, hosts[name]))
    options.append(("local", "local", "dieser Rechner"))
    print("\nWähle das Ziel für EdgeEver:")
    for idx, (kind, name, _desc) in enumerate(options, 1):
        tag = " (empfohlen · 0 MB Mac-VM-RAM)" if idx == 1 and kind == "remote" else ""
        if kind == "local" and platform.system() == "Darwin":
            tag = " (Achtung: Docker Desktop VM belegt 2–4+ GiB RAM)"
        print(f"  {idx}) {name}{tag}")
    while True:
        raw = input("Auswahl [1]: ").strip() or "1"
        if raw.isdigit() and 1 <= int(raw) <= len(options):
            kind, name, target = options[int(raw) - 1]
            return kind, (name if kind == "remote" else "")
        print("Bitte eine gültige Zahl eingeben.")


def _run_remote_install(
    *,
    device: str,
    target: str,
    key: str,
    port: int,
    mem_limit: str,
    version: str,
    install_docker: bool,
    dry_run: bool,
    yes: bool,
    notebook: str,
    token: str,
    bind: str = "",
) -> int:
    target = validate_ssh_target(target)
    probe = probe_remote(target, key) if not dry_run else HostProbe(ok=True, os_name="Linux", kernel="6.0+", arch="auto", has_docker=True, has_compose=True, daemon_running=True)
    if dry_run:
        print(f"== EdgeEver Dry-Run auf '{device}' ==")
    else:
        _print_probe(device, probe)
        if not probe.ok:
            return 1
        if probe.os_name == "Linux" and not is_kernel_supported(probe.kernel):
            print(f"✗ Kernel {probe.kernel} ist zu alt (EdgeEver braucht Linux >= 5.6).", file=sys.stderr)
            return 1
        if not (probe.has_docker and probe.has_compose):
            if not install_docker:
                if not yes and sys.stdin.isatty():
                    ans = input("Docker & Docker Compose v2 jetzt auf dem Node installieren? [j/N]: ").strip().lower()
                    install_docker = ans in ("j", "ja", "y", "yes")
                else:
                    print("\nDocker fehlt auf diesem Linux-Node. Führe erneut mit --install-docker aus:")
                    print(f"  python3 scripts/install_edgeever.py --device {device} --install-docker")
                    return 1
            if install_docker:
                cmd = docker_install_command()
                print(f"+ ssh {device} {cmd}")
                r = subprocess.run([*_ssh_base(target, key), cmd])
                if r.returncode != 0:
                    print("✗ Docker-Installation fehlgeschlagen. Prüfe sudo-Rechte auf dem Node.", file=sys.stderr)
                    return r.returncode
                print("Hinweis: Falls 'docker compose' nach usermod noch Rechtefehler zeigt, "
                      "einmal neu per SSH verbinden oder erneut starten.")

    remote_dir = DEFAULT_REMOTE_DIR
    effective_bind = validate_bind(bind) if bind else default_remote_bind(target)
    stored_login = None if dry_run else load_edgeever_login()
    password = stored_login[1] if (stored_login and stored_login[1]) else secrets.token_urlsafe(24)
    env_text = render_env(
        password=password,
        bind=effective_bind,
        port=port,
        mem_limit=mem_limit,
        version=version,
    )
    compose_text = COMPOSE_SOURCE.read_text(encoding="utf-8")
    ssh = _ssh_base(target, key)

    if dry_run:
        print(f"+ ssh {device} mkdir -p {remote_dir}")
        print(f"+ (dry-run) sync {COMPOSE_SOURCE.relative_to(REPO)} -> {device}:{remote_dir}/compose.yaml")
        print(f"+ (dry-run) create {remote_dir}/.env (0600, mem_limit={mem_limit}, bind={effective_bind}, port={port}) if missing")
        if install_docker:
            print(f"+ ssh {device} {docker_install_command()}")
        print(f"+ ssh {device} 'cd {remote_dir} && docker compose up -d'")
        _store_login_and_report("admin", "", dry_run=True)
        host_display = _url_host(hostname_from_ssh_target(target))
        _prompt_mcp_and_write_config(
            base_url=f"http://{host_display}:{port}",
            notebook=notebook,
            token=token,
            non_interactive=yes,
            dry_run=True,
        )
        return 0

    r = subprocess.run([*ssh, f"mkdir -p {remote_dir}"])
    if r.returncode != 0:
        return r.returncode

    r = subprocess.run(
        [*ssh, f"cat > {remote_dir}/compose.yaml"],
        input=compose_text,
        text=True,
    )
    if r.returncode != 0:
        return r.returncode

    check_env = subprocess.run([*ssh, f"test -s {remote_dir}/.env"])
    created_env = check_env.returncode != 0
    if created_env:
        r = subprocess.run(
            [*ssh, f"umask 077 && cat > {remote_dir}/.env"],
            input=env_text,
            text=True,
        )
        if r.returncode != 0:
            return r.returncode
        print(f"✓ Neue {remote_dir}/.env erstellt (bind={effective_bind}, mem_limit={mem_limit}, Passwort sicher generiert).")
    else:
        print(f"✓ Bestehende {remote_dir}/.env bleibt unverändert (Passwort erhalten).")

    up_cmd = (
        f"cd {remote_dir} && "
        "(docker compose up -d || sudo -n docker compose up -d)"
    )
    print(f"+ ssh {device} {up_cmd}")
    r = subprocess.run([*ssh, up_cmd])
    if r.returncode != 0:
        print("✗ Container konnte nicht gestartet werden.", file=sys.stderr)
        return r.returncode

    host_display = _url_host(hostname_from_ssh_target(target))
    base_url = f"http://{host_display}:{port}"
    print(f"Warte auf Healthcheck unter {base_url}/api/health …")
    if wait_for_health(base_url, timeout_s=90.0):
        print(f"✓ EdgeEver läuft und antwortet unter {base_url}")
    else:
        print(f"! Healthcheck unter {base_url}/api/health hat nach 90 s noch nicht geantwortet.")
        print(f"  Prüfe auf dem Node: cd {remote_dir} && docker compose logs --tail=40")

    env_pw = password
    env_user = "admin"
    if not created_env:
        probe_env = subprocess.run([*ssh, f"cat {remote_dir}/.env"], capture_output=True, text=True)
        if probe_env.returncode == 0:
            parsed_env = _parse_env_text(probe_env.stdout)
            env_pw = parsed_env.get("EDGE_EVER_AUTH_PASSWORD", "")
            env_user = parsed_env.get("EDGE_EVER_AUTH_USERNAME", "") or "admin"

    _store_login_and_report(env_user, env_pw)

    auto_ok = False
    if not token.strip():
        cfg_written = auto_provision_mcp(base_url, password=env_pw, username=env_user, notebook=notebook)
        if cfg_written is not None:
            print(f"✓ Notizbuch '{notebook}' und MCP-Token automatisch eingerichtet: {cfg_written} (mode 0600)")
            auto_ok = True

    if not auto_ok:
        _prompt_mcp_and_write_config(
            base_url=base_url,
            notebook=notebook,
            token=token,
            non_interactive=yes,
            dry_run=False,
        )
    return 0


def _run_local_install(
    *,
    port: int,
    mem_limit: str,
    version: str,
    dry_run: bool,
    yes: bool,
    notebook: str,
    token: str,
    hosts: Dict[str, str],
    bind: str = "",
) -> int:
    warning = macos_docker_warning(hosts=hosts)
    if warning:
        print(f"\n⚠  {warning}\n")

    target_dir = COMPOSE_SOURCE.parent
    env_path = target_dir / ".env"
    effective_bind = validate_bind(bind) if bind else "127.0.0.1"
    password = secrets.token_urlsafe(24)
    env_text = render_env(
        password=password,
        bind=effective_bind,
        port=port,
        mem_limit=mem_limit,
        version=version,
    )
    base_url = f"http://127.0.0.1:{port}"

    if dry_run:
        print("== EdgeEver lokaler Dry-Run ==")
        print(f"+ (dry-run) erstelle {env_path} (0600, mem_limit={mem_limit}, bind={effective_bind}, port={port}) falls fehlend")
        print(f"+ (dry-run) docker compose -f {COMPOSE_SOURCE} up -d")
        _store_login_and_report("admin", "", dry_run=True)
        _prompt_mcp_and_write_config(
            base_url=base_url,
            notebook=notebook,
            token=token,
            non_interactive=yes,
            dry_run=True,
        )
        return 0

    probe = probe_local()
    _print_probe("local", probe)
    if not probe.has_docker or not probe.has_compose:
        print("✗ Docker & Docker Compose v2 werden für den lokalen Betrieb benötigt.", file=sys.stderr)
        return 1
    if not probe.daemon_running:
        print("✗ Der Docker-Dienst läuft nicht. Starte Docker (oder wähle einen Linux-Node).", file=sys.stderr)
        return 1

    created_env = not env_path.exists()
    if created_env:
        fd, tmp_name = tempfile.mkstemp(prefix=f".{env_path.name}.", suffix=".tmp", dir=str(env_path.parent))
        tmp = Path(tmp_name)
        try:
            with os.fdopen(fd, "w", encoding="utf-8") as handle:
                os.fchmod(handle.fileno(), 0o600)
                handle.write(env_text)
            os.replace(tmp, env_path)
        except BaseException:
            tmp.unlink(missing_ok=True)
            raise
        print(f"✓ Neue {env_path} erstellt (mem_limit={mem_limit}).")
    else:
        print(f"✓ Bestehende {env_path} bleibt unverändert.")

    r = subprocess.run(["docker", "compose", "-f", str(COMPOSE_SOURCE), "up", "-d"])
    if r.returncode != 0:
        return r.returncode

    print(f"Warte auf Healthcheck unter {base_url}/api/health …")
    if wait_for_health(base_url, timeout_s=90.0):
        print(f"✓ EdgeEver läuft unter {base_url}")
    else:
        print(f"! Healthcheck antwortet noch nicht. Logs: docker compose -f {COMPOSE_SOURCE} logs --tail=40")

    env_pw = password
    env_user = "admin"
    if not created_env and env_path.is_file():
        parsed_env = _parse_env_text(env_path.read_text(encoding="utf-8"))
        env_pw = parsed_env.get("EDGE_EVER_AUTH_PASSWORD", "")
        env_user = parsed_env.get("EDGE_EVER_AUTH_USERNAME", "") or "admin"

    _store_login_and_report(env_user, env_pw)

    auto_ok = False
    if not token.strip():
        cfg_written = auto_provision_mcp(base_url, password=env_pw, username=env_user, notebook=notebook)
        if cfg_written is not None:
            print(f"✓ Notizbuch '{notebook}' und MCP-Token automatisch eingerichtet: {cfg_written} (mode 0600)")
            auto_ok = True

    if not auto_ok:
        _prompt_mcp_and_write_config(
            base_url=base_url,
            notebook=notebook,
            token=token,
            non_interactive=yes,
            dry_run=False,
        )
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Guided installer for the optional external EdgeEver workspace."
    )
    target = parser.add_mutually_exclusive_group()
    target.add_argument("--device", help="Device alias from ~/.fluxibri/hosts.json (e.g. fluxibri-server, pi)")
    target.add_argument("--local", action="store_true", help="Run EdgeEver locally with Docker Compose")
    parser.add_argument("--host", help="Explicit SSH target (user@host), overrides ~/.fluxibri/hosts.json")
    parser.add_argument("--key", default="", help="Optional SSH private key path")
    parser.add_argument(
        "--bind",
        default="",
        help="Host IP to bind EdgeEver (default: literal SSH host IP or 127.0.0.1; pass 0.0.0.0 explicitly if needed)",
    )
    parser.add_argument("--port", type=int, default=DEFAULT_PORT)
    parser.add_argument("--memory-limit", default=DEFAULT_MEM_LIMIT, help="Container RAM cap, e.g. 512m or 1g")
    parser.add_argument("--version", default=DEFAULT_VERSION, help="Pinned GHCR image tag")
    parser.add_argument("--notebook", default=DEFAULT_NOTEBOOK)
    parser.add_argument("--token", default="", help="Notebook-scoped EdgeEver MCP token")
    parser.add_argument("--url", default="", help="Server URL for --configure-only")
    parser.add_argument("--configure-only", action="store_true", help="Only write ~/.fluxibri/edgeever.json")
    parser.add_argument("--install-docker", action="store_true", help="Install Docker + Compose v2 on remote Linux host if missing")
    parser.add_argument("--dry-run", action="store_true", help="Print actions without changing anything")
    parser.add_argument("--yes", action="store_true", help="Non-interactive mode")
    return parser


def main(argv: Optional[Sequence[str]] = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        port = validate_port(args.port)
        mem_limit = validate_mem_limit(args.memory_limit)
        version = validate_version(args.version)
        bind = validate_bind(args.bind) if args.bind != "" else ""
    except ValueError as error:
        print(f"✗ {error}", file=sys.stderr)
        return 2

    if args.configure_only:
        existing = read_existing_config()
        url = str(args.url or existing.get("url") or f"http://127.0.0.1:{port}").strip()
        _prompt_mcp_and_write_config(
            base_url=url,
            notebook=args.notebook,
            token=args.token,
            non_interactive=args.yes,
            dry_run=args.dry_run,
        )
        return 0

    hosts = load_hosts()
    device = str(args.device or "").strip()
    use_local = bool(args.local)

    if not device and not use_local and not args.host:
        warning = macos_docker_warning(hosts=hosts)
        if warning:
            print(warning)
        if not args.yes and sys.stdin.isatty():
            kind, picked = _choose_target_interactively(hosts)
            use_local = kind == "local"
            device = picked
        else:
            rec = recommend_device(hosts)
            if rec:
                device = rec
            else:
                use_local = True

    if use_local:
        return _run_local_install(
            port=port,
            mem_limit=mem_limit,
            version=version,
            dry_run=args.dry_run,
            yes=args.yes,
            notebook=args.notebook,
            token=args.token,
            hosts=hosts,
            bind=bind,
        )

    ssh_target = str(args.host or hosts.get(device) or "").strip()
    if not ssh_target:
        print(
            f"✗ Kein SSH-Ziel für '{device}' gefunden. "
            "Nutze --host user@host oder trage es in ~/.fluxibri/hosts.json ein.",
            file=sys.stderr,
        )
        return 2
    label = device or hostname_from_ssh_target(ssh_target)
    return _run_remote_install(
        device=label,
        target=ssh_target,
        key=args.key,
        port=port,
        mem_limit=mem_limit,
        version=version,
        install_docker=args.install_docker,
        dry_run=args.dry_run,
        yes=args.yes,
        notebook=args.notebook,
        token=args.token,
        bind=bind,
    )


if __name__ == "__main__":
    raise SystemExit(main())
