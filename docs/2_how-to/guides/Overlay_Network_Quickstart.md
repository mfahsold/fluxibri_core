---
title: "Overlay Network Quickstart"
summary: "Overlay Network Quickstart documentation for Fluxibri."
updated: 2025-12-19
---

# Overlay Network Quickstart

A hummingbird only thrives when every wingbeat is in sync. In a
distributed Fluxibri cluster, an authenticated overlay keeps controller
and workers within whispering distance, even across NATs or guest Wi-Fi.

This guide walks through two supported overlays---**Tailscale** and
**WireGuard**---and shows how to wire the resulting IPs into Fluxibri's
environment files and NodeRegistry.

# # Goals

-   Establish a stable, encrypted L3 mesh between all cluster nodes.
-   Use overlay addresses for orchestration (`FLUXIBRI_CONTROLLER`,
    `REDIS_URL`, `LLAMA_SERVER_ENDPOINT`, ...).
-   Keep the static `infra/nodes.yaml` file as a fallback when the
    overlay goes dark.
-   Verify connectivity with `fluxibri nodes list` and runtime
    self-checks.

# # 1. Prerequisites

-   Fluxibri repository cloned on every host and quickstart
    prerequisites installed (see [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md#prerequisites)).
-   Root or sudo access to install network packages.
-   Time synchronisation (`systemd-timesyncd`/`chrony`) enabled so
    WireGuard handshakes do not drift.
-   Optional: a DNS name for the controller if you also expose HTTPS
    endpoints. Overlay IPs remain the source of truth for internal
    services.

# # 2. Tailscale mesh

Tailscale is the fastest path: one command to install, one to
authenticate, and the mesh forms automatically.

1.  **Install** on each node:

    ``` bash
    curl -fsSL https://tailscale.com/install.sh | sh
    ```

    On Debian/Ubuntu you can also use `sudo apt install tailscale`.

2.  **Authenticate**. Generate a reusable auth key in the Tailscale
    admin console ("Access controls" → "Keys" → "Generate auth key").
    For short‑lived experiments, tick "ephemeral".

    ``` bash
    sudo tailscale up --authkey tskey-xxxxxxxxxxxxxxxx --hostname fluxibri-controller
    ```

    Replace the hostname per node (e.g., `fluxibri-worker-01`).

3.  **Check connectivity**:

    ``` bash
    tailscale status
    tailscale ip -4   # returns the 100.x overlay IP
    ```

    Ensure every node lists the others as "active" or "online".

4.  **Route overlay IPs into Fluxibri**. For the controller node, record
    the Tailscale IPv4---usually `100.x.y.z`. Workers should reference
    that IP in their `.env.local`:

    ``` bash
    cat <<'EOF' >> .env.local
    FLUXIBRI_CONTROLLER=100.64.0.10
    REDIS_URL=redis://100.64.0.10:6379/0
    LLAMA_SERVER_ENDPOINT=http://100.64.0.10:8080
    NODE_IP=100.64.0.21
    EOF
    ```

    `NODE_IP` should match the worker's own overlay address so the
    NodeRegistry records the reachable endpoint.

5.  **Open firewall rules** if needed. Tailscale manages the mesh, but
    local firewalls must allow the service ports (9000, 9001, 8100) on
    the overlay interface (e.g., `tailscale0`). On ufw:

    ``` bash
    sudo ufw allow in on tailscale0 to any port 9000 comment "Fluxibri orchestrator"
    sudo ufw allow in on tailscale0 to any port 9001 comment "Fluxibri retriever"
    sudo ufw allow in on tailscale0 to any port 8100 comment "Fluxibri API"
    ```

# # 3. WireGuard mesh

If you prefer self‑managed overlays, WireGuard offers a thin, auditable
configuration. The example below uses a simple hub‑and‑spoke layout with
the controller as hub.

1.  **Install WireGuard**:

    ``` bash
    sudo apt install wireguard
# or sudo dnf install wireguard-tools / brew install wireguard-tools
    ```

2.  **Generate key pairs** on every node:

    ``` bash
    umask 077
    wg genkey | tee ~/wg-private.key | wg pubkey > ~/wg-public.key
    ```

3.  **Create `/etc/wireguard/wg0.conf`**.

    Controller (`wg0.conf`):

    ``` ini
    [Interface]
    PrivateKey = <controller-private-key>
    Address = 10.88.0.1/24
    ListenPort = 51820

# Worker 01
    [Peer]
    PublicKey = <worker1-public-key>
    AllowedIPs = 10.88.0.2/32

# Worker 02 …
    ```

    Worker (`wg0.conf`):

    ``` ini
    [Interface]
    PrivateKey = <worker-private-key>
    Address = 10.88.0.2/24

    [Peer]
    PublicKey = <controller-public-key>
    Endpoint = controller.example.com:51820
    AllowedIPs = 10.88.0.0/24
    PersistentKeepalive = 25
    ```

4.  **Enable and start**:

    ``` bash
    sudo systemctl enable --now wg-quick@wg0
    sudo wg show
    ```

5.  **Feed overlay IPs into Fluxibri** exactly like the Tailscale setup,
    but using the `10.88.0.x` addresses.

6.  **Firewall**. Allow UDP/51820 and the service ports on `wg0`:

    ``` bash
    sudo ufw allow 51820/udp comment "WireGuard"
    sudo ufw allow in on wg0 to any port 9000
    sudo ufw allow in on wg0 to any port 9001
    sudo ufw allow in on wg0 to any port 8100
    ```

# # 4. Update Fluxibri configuration

Regardless of overlay, confirm these variables on each node:

  -----------------------------------------------------------------------
  Role           Variables to set
  -------------- --------------------------------------------------------
  Controller     `NODE_IP` (overlay IP), `REDIS_URL`,
                 `ORCHESTRATOR_GRPC_PORT` (optional if 9000),
                 `LLAMA_SERVER_HOST_PORT` (if remote workers connect)

  Worker         `FLUXIBRI_CONTROLLER`, `NODE_IP`, `REDIS_URL`,
                 `LLAMA_SERVER_ENDPOINT`, `MODEL_CACHE` (shared path if
                 using FluxShare)
  -----------------------------------------------------------------------

-   Edit `.env.local` or source `local_env/overlay.sh` if you maintain
    per-node scripts.
-   Re-run `./fluxibri up` or `./fluxibri workers up` so the services
    reload the settings.

# # 5. Validate discovery

1.  From the controller, list live nodes:

    ``` bash
    ./fluxibri nodes list --active 5m
    ```

    Check that the `IP` column shows overlay addresses.

2.  Use the TUI monitor:

    ``` bash
    ./fluxibri monitor
    ```

3.  Run a self-check from a worker to ensure it reaches Redis and the
    orchestrator via the overlay:

    ``` bash
    ./fluxibri self-check
    ```

4.  If you rely on `infra/nodes.yaml`, update the `ip:` fields to match
    the overlay addresses. The file keeps working as a fallback when
    discovery backends (Consul/Redis) are down.

# # 6. Troubleshooting

  -------------------------------------------------------------------------------
  Symptom                                       Fix
  --------------------------------------------- ---------------------------------
  `fluxibri nodes list` shows controller but no Ensure workers export `NODE_IP`,
  workers                                       `FLUXIBRI_CONTROLLER`, and that
                                                the NodeRegistry heartbeat is
                                                reaching port 9000 on the
                                                overlay. Check firewalls.

  Worker logs                                   Overlay up, but ACLs or firewalls
  `dial tcp 100.x.y.z:9000: i/o timeout`        block traffic. Confirm Tailscale
                                                ACLs allow the hostname/IP pair
                                                and `tailscale ping 100.x.y.z`
                                                succeeds.

  WireGuard handshakes flap                     Verify both peers share the same
                                                subnet mask, keepalive interval
                                                is set
                                                (`PersistentKeepalive = 25`), and
                                                system clocks are synchronised.

  NodeRegistry still reports LAN IPs            Remove stale entries
                                                (`./fluxibri nodes list --json` →
                                                feed into
                                                `fluxibri nodes delete <name>`)
                                                and restart the worker so it
                                                registers with the new `NODE_IP`.
  -------------------------------------------------------------------------------

# # 7. Next steps

-   Automate overlay bootstrap with scripts (see
    `docs/plans/Distributed_Cluster_Implementation.md` task CLSTR‑02).
-   Feed overlay identities into scheduler labels
    (`NODE_LABELS=overlay:tailscale,arch:arm64`). This keeps policy
    decisions aligned with network reachability.
-   Layer discovery backends (Consul, etcd) once the overlay is stable
    to remove the last static configuration pieces.

With the overlay in place, Fluxibri's hummingbird wings can span
offices, home labs, and cloud VMs without tripping over NATs or brittle
port forwards. Keep the mesh lean, the ACLs tight, and the NodeRegistry
will always know where to land the next job.
