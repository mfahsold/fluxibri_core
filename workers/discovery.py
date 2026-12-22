"""Node discovery — finds Fluxibri worker nodes on the network.

Uses Tailscale peer list + healthz probe. Model-agnostic: discovers
capabilities, not model names.

Usage:
    python3 discovery.py --subnet 100.x.x.0/24 --port 8091
    python3 discovery.py --tailscale
"""

from __future__ import annotations

import argparse
import json
import socket
import subprocess
import urllib.request
from concurrent.futures import ThreadPoolExecutor, as_completed


def probe_node(host: str, port: int, timeout: float = 3.0) -> dict | None:
    """Probe a node's healthz endpoint. Returns node info or None."""
    try:
        url = f"http://{host}:{port}/healthz"
        with urllib.request.urlopen(url, timeout=timeout) as resp:
            data = json.loads(resp.read())
            return {
                "host": host,
                "port": port,
                "status": data.get("status", "unknown"),
                "mode": data.get("mode", "unknown"),
                "image": data.get("image", False),
            }
    except Exception:
        return None


def discover_subnet(subnet: str, port: int, timeout: float = 3.0) -> list[dict]:
    """Scan a subnet for Fluxibri nodes."""
    # Parse subnet (e.g., "192.168.1.0/24")
    import ipaddress
    network = ipaddress.ip_network(subnet, strict=False)
    hosts = [str(h) for h in network.hosts()]

    results = []
    with ThreadPoolExecutor(max_workers=50) as executor:
        futures = {executor.submit(probe_node, h, port, timeout): h for h in hosts}
        for future in as_completed(futures):
            result = future.result()
            if result is not None:
                results.append(result)
    return results


def discover_tailscale(port: int, timeout: float = 3.0) -> list[dict]:
    """Discover nodes via Tailscale peer list."""
    try:
        output = subprocess.check_output(
            ["tailscale", "status", "--json"],
            text=True, timeout=10,
        )
        status = json.loads(output)
    except Exception:
        return []

    peers = status.get("Peer", {})
    self_info = status.get("Self", {})

    hosts = []
    # Add self
    self_ips = self_info.get("TailscaleIPs", [])
    if self_ips:
        hosts.append(self_ips[0])

    # Add peers
    for peer in peers.values():
        ips = peer.get("TailscaleIPs", [])
        if ips:
            hosts.append(ips[0])

    results = []
    with ThreadPoolExecutor(max_workers=20) as executor:
        futures = {executor.submit(probe_node, h, port, timeout): h for h in hosts}
        for future in as_completed(futures):
            result = future.result()
            if result is not None:
                results.append(result)
    return results


def main():
    parser = argparse.ArgumentParser(description="Discover Fluxibri nodes")
    parser.add_argument("--subnet", help="Subnet to scan (e.g., 192.168.1.0/24)")
    parser.add_argument("--port", type=int, default=8091)
    parser.add_argument("--tailscale", action="store_true", help="Use Tailscale peers")
    parser.add_argument("--timeout", type=float, default=3.0)
    args = parser.parse_args()

    if args.tailscale:
        nodes = discover_tailscale(args.port, args.timeout)
    elif args.subnet:
        nodes = discover_subnet(args.subnet, args.port, args.timeout)
    else:
        print("Specify --subnet or --tailscale")
        sys.exit(1)

    print(json.dumps(nodes, indent=2))
    print(f"\nFound {len(nodes)} node(s)")


if __name__ == "__main__":
    main()
