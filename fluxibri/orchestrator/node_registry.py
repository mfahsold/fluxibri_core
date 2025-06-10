"""Simple node registry loaded from YAML.

The class is thread-safe and validates IP as well as MAC addresses before
persisting entries. This prevents malformed data from hitting the disk and
makes local network tests deterministic."""

from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Dict, List
import re
from threading import Lock
import os
import logging
import time

import yaml

__all__ = ["NodeEntry", "NodeRegistry"]


@dataclass
class NodeEntry:
    name: str
    ip: str
    mac: str
    last_seen: float | None = None


class NodeRegistry:
    """In-memory registry persisted to a YAML file.

    Parameters
    ----------
    path:
        Path to the YAML file from which the registry is loaded and to
        which it is written back on changes.
    """

    def __init__(self, path: Path) -> None:
        self.path = Path(path)
        self.nodes: Dict[str, NodeEntry] = {}
        self._lock = Lock()
        self.load()

    _IP_RE = re.compile(r"^(?:\d{1,3}\.){3}\d{1,3}$")
    _MAC_RE = re.compile(r"^(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$")

    @classmethod
    def _validate_ip(cls, ip: str) -> None:
        if not cls._IP_RE.match(ip):
            raise ValueError(f"invalid IP address: {ip}")
        parts = ip.split(".")
        for p in parts:
            if int(p) > 255:
                raise ValueError(f"invalid IP address {ip}: octet {p} out of range")

    @classmethod
    def _validate_mac(cls, mac: str) -> None:
        if not cls._MAC_RE.match(mac):
            raise ValueError(f"invalid MAC address: {mac}")

    def load(self) -> None:
        """Load entries from ``self.path`` if present."""
        with self._lock:
            self.nodes.clear()
            if not self.path.exists():
                return
            try:
                data = yaml.safe_load(self.path.read_text()) or {}
            except yaml.YAMLError as exc:
                logging.warning("Failed to parse YAML %s: %s", self.path, exc)
                data = {}
            except Exception:
                # Re-raise unexpected errors like permission issues
                raise
            if isinstance(data, dict):
                for name, val in data.items():
                    if isinstance(val, dict):
                        ip = str(val.get("ip", ""))
                        mac = str(val.get("mac", ""))
                        try:
                            self._validate_ip(ip)
                            self._validate_mac(mac)
                        except ValueError:
                            logging.warning("Ignoring invalid node %s", name)
                            continue
                        self.nodes[name] = NodeEntry(name, ip, mac)

    def save(self) -> None:
        """Persist the registry back to ``self.path``."""
        data = {n: {"ip": e.ip, "mac": e.mac} for n, e in self.nodes.items()}
        self.path.parent.mkdir(parents=True, exist_ok=True)
        tmp = self.path.with_suffix(".tmp")
        with open(tmp, "w", encoding="utf-8") as f:
            yaml.safe_dump(data, f)
        try:
            os.replace(tmp, self.path)
        except OSError as exc:
            logging.error("unable to save node registry: %s", exc)
            try:
                tmp.unlink()
            except OSError:
                pass

    def register(self, name: str, ip: str, mac: str) -> None:
        """Add or update a node entry."""
        self._validate_ip(ip)
        self._validate_mac(mac)
        with self._lock:
            self.nodes[name] = NodeEntry(name, ip, mac, time.time())
            self.save()

    def list_nodes(self) -> List[NodeEntry]:
        """Return all registered nodes."""
        with self._lock:
            return list(self.nodes.values())

    def update_heartbeat(self, name: str) -> bool:
        """Refresh ``last_seen`` timestamp for ``name``."""
        with self._lock:
            entry = self.nodes.get(name)
            if entry is None:
                return False
            entry.last_seen = time.time()
            return True
