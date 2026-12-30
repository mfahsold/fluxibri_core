"""Private host substitutions shared by Powergate clients and the session service."""

import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import tempfile
from urllib.parse import urlsplit, urlunsplit
import urllib.request


TAILNETS = (ipaddress.ip_network("100.64.0.0/10"), ipaddress.ip_network("fd7a:115c:a1e0::/48"))
LAN_NETS = tuple(ipaddress.ip_network(prefix) for prefix in
                 ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"))
LABEL = re.compile(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\Z")
FILE_LIMIT = 16384


def default_path():
    return Path(os.environ.get("FLUXIBRI_NETWORK_CONFIG") or "~/.fluxibri/network.json").expanduser()


def _host(value, *, tailnet):
    label = "Tailscale" if tailnet else "LAN"
    if not isinstance(value, str):
        raise ValueError(f"{label} host must be text.")
    host = value.strip().lower().removesuffix(".")
    try:
        address = ipaddress.ip_address(host)
    except ValueError:
        parts = host.split(".")
        valid = (len(host) <= 253 and all(LABEL.fullmatch(part) for part in parts)
                 and not parts[-1].isdigit())
        valid = (valid and not tailnet and host != "localhost"
                 and (len(parts) == 1 or host.endswith(
                     (".local", ".lan", ".home", ".home.arpa", ".internal"))))
        if valid:
            return host
    else:
        if getattr(address, "scope_id", None):
            raise ValueError(f"{label} host must not contain an interface identifier.")
        networks = TAILNETS if tailnet else LAN_NETS
        if any(address in network for network in networks) and (tailnet or not any(
                address in network for network in TAILNETS)):
            return str(address)
    if tailnet:
        raise ValueError("Use the device's Tailscale IPv4 or IPv6 address.")
    raise ValueError("Use a private LAN address or local hostname. Loopback and URLs are excluded.")


def lan_host(value):
    return _host(value, tailnet=False)


def validate(value):
    if not isinstance(value, dict) or set(value) != {"mode", "hosts"}:
        raise ValueError("Network settings require a mode and a hosts object.")
    mode, hosts = value["mode"], value["hosts"]
    if mode not in ("lan", "tailscale"):
        raise ValueError("Choose LAN or Tailscale.")
    if not isinstance(hosts, dict) or len(hosts) > 64:
        raise ValueError("Supply up to 64 host mappings.")
    normalized = {}
    for original, new in hosts.items():
        key = lan_host(original)
        if key in normalized:
            raise ValueError("Each LAN host can appear once.")
        normalized[key] = _host(new, tailnet=True)
    return {"mode": mode, "hosts": normalized}


def load(path):
    if path is None:
        return {"mode": "lan", "hosts": {}}
    try:
        with Path(path).expanduser().open("rb") as stream:
            raw = stream.read(FILE_LIMIT + 1)
    except FileNotFoundError:
        return {"mode": "lan", "hosts": {}}
    except OSError as error:
        raise ValueError("Could not read the network settings file.") from error
    if len(raw) > FILE_LIMIT:
        raise ValueError("The network settings file is too large.")
    try:
        value = json.loads(raw)
    except ValueError as error:
        raise ValueError("The network settings file is invalid JSON.") from error
    return validate(value)


def save(path, value):
    settings = validate(value)
    payload = json.dumps(settings, indent=2, sort_keys=True) + "\n"
    if len(payload.encode()) > FILE_LIMIT:
        raise ValueError("The network settings file is too large.")
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    handle = tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=path.parent, delete=False)
    temporary = Path(handle.name)
    try:
        with handle:
            handle.write(payload)
        temporary.replace(path)
    finally:
        temporary.unlink(missing_ok=True)
    return settings


def active(settings):
    hosts = settings["hosts"] if settings["mode"] == "tailscale" else {}
    encoded = json.dumps(hosts, sort_keys=True).encode()
    return {"mode": settings["mode"], "revision": hashlib.sha256(encoded).hexdigest()}


def endpoint(url, settings):
    if not url or settings["mode"] != "tailscale":
        return url
    parsed = urlsplit(url)
    host = (parsed.hostname or "").rstrip(".")
    try:
        host = str(ipaddress.ip_address(host))
    except ValueError:
        pass
    target = settings["hosts"].get(host)
    if not target:
        return url
    if parsed.username is not None or parsed.password is not None:
        raise ValueError("A mapped worker URL must not contain credentials.")
    address = f"[{target}]" if ":" in target else target
    if parsed.port is not None:
        address += f":{parsed.port}"
    return urlunsplit(parsed._replace(netloc=address))


def is_tailnet(url):
    try:
        address = ipaddress.ip_address(urlsplit(url).hostname or "")
    except ValueError:
        return False
    return any(address in network for network in TAILNETS)


class NoRedirects(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def open_endpoint(url_or_request, *, timeout, context=None):
    url = getattr(url_or_request, "full_url", url_or_request)
    if is_tailnet(url):
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirects(),
                                             urllib.request.HTTPSHandler(context=context))
        return opener.open(url_or_request, timeout=timeout)
    if context is not None:
        return urllib.request.urlopen(url_or_request, timeout=timeout, context=context)
    return urllib.request.urlopen(url_or_request, timeout=timeout)
