---
title: Network Basics
summary: A beginner-friendly overview of networking and how Fluxibri uses it.
updated: 2025-06-09
---

# Network Basics

This short guide introduces fundamental networking concepts and shows
how they apply to Fluxibri. No prior knowledge is required.

## Foundations

- **IP Address**: Numerical label that identifies a device on the network.
  In local networks you often see addresses like `192.168.2.X`.
- **MAC Address**: Unique identifier assigned to a network interface.
  It usually looks like `00:11:22:33:44:55` and never changes.
- **OSI Layers**: A useful mental model that splits networking into
  seven layers. For most day‑to‑day tasks you only need to remember
  that IP addresses live on layer 3 ("network") while MAC addresses
  belong to layer 2 ("link").
- **Ports & Protocols**: Applications talk over ports such as 22 for
  SSH or 9000 for our gRPC services. TCP is used for reliable
  communication, UDP for lightweight cases like DNS.

Common troubleshooting commands:

```bash
ping 192.168.2.21          # check if a host is reachable
ip addr show               # list all interfaces and their IPs
```

## Fluxibri Networking

Fluxibri runs fully on a local network and relies on a few helper
scripts and services to keep all nodes in sync.
For the initial setup the project reserves the range `192.168.2.20-24`
so each device uses a predictable address.

### `infra/nodes.yaml`

This YAML file stores the IP and MAC address of each worker. The
orchestrator reads it on startup and exposes a small gRPC service
called `NodeRegistry` to update entries. A typical snippet looks like:

```yaml
orchestrator:
  ip: 192.168.2.20
  mac: "00:28:F8:A6:F4:50"
node1:
  ip: 192.168.2.21
  mac: "AA:BB:CC:DD:EE:01"
node2:
  ip: 192.168.2.23
  mac: "AA:BB:CC:DD:EE:02"
context_builder:
  ip: 192.168.2.22
  mac: "2C:CF:67:E3:FA:BA"
energy_manager:
  ip: 192.168.2.24
  mac: "00:11:22:33:44:55"
```

All nodes are listed here. The orchestrator is reached via the
`ORCHESTRATOR_HOST` and `ORCHESTRATOR_GRPC_PORT` environment variables
defined in the `.env` file.

### `cmd/network_setup`

Run this command on every node to assign the correct static IP. It reads
`infra/nodes.yaml`, configures the interface (auto-detected if not given)
and writes the detected MAC address back to the file.

```bash
sudo go run ./cmd/network_setup --detect
```

Use `--dry-run` for a preview or `--list` to print available entries. If
NetworkManager does not manage the interface, the script falls back to
plain `ip` commands.

### Node Registry gRPC service

The orchestrator exposes a gRPC API on port `9000`. Nodes can register
themselves or query the current list:

```bash
grpcurl -plaintext -d '{"name":"node1","ip":"192.168.2.21","mac":"AA:BB:CC:DD:EE:01"}' \
  localhost:9000 fluxibri.orchestrator.NodeRegistry/RegisterNode
```


### Installing `grpcurl`

`grpcurl` is a handy CLI to test gRPC services. Install it with `sudo snap install grpcurl` on most Linux systems or grab a prebuilt binary from the [GitHub releases](https://github.com/fullstorydev/grpcurl).


### Local Container Registry

Fluxibri builds and distributes all Docker images inside the LAN. The
file `docker-compose.registry.yml` starts a `registry:2` container that
listens on port 5000. Buildx pushes images there so all
machines share the same source.

```bash
docker compose -f docker-compose.registry.yml up -d
# IPv6 localhost may fail; prefer 127.0.0.1
REGISTRY_HOST=127.0.0.1 REGISTRY_PORT=5000 \
REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT} TAG=dev docker buildx bake --push
```

Create the builder with `--driver-opt env.HOME="$HOME" --driver-opt network=host`
so Buildx can reach the registry under `127.0.0.1` and store its cache in the
current user's home directory.


The first build pulls Python base images from Docker Hub. Ensure the host can reach the Internet or use a local mirror if this step fails.

Additional builder nodes can be attached via
`scripts/setup_buildx_builder.sh` which reads `infra/nodes.yaml` and
adds each host over TCP.
## Router Setup

All nodes share the same `/24` network (default `192.168.2.0/24`). Reserve static IPs via "static leases" or "DHCP reservations" in the router. Open ports `9000` and `5000` inside the LAN so gRPC and the registry remain reachable. If your router offers client isolation on Wi‑Fi, disable it so the machines can talk to each other. Service discovery relies on mDNS; if that fails, fall back to the IPs in `.env`.

## Debugging Connectivity
Check cables and Wi-Fi first, then use tools like:
```bash
ip link show            # interface status
traceroute 192.168.2.1  # route to the router
tcpdump -n -i eth0 port 9000
```
If a service does not respond, verify your firewall rules.

## Example Topologies
Fluxibri can run on several small devices. The README outlines tested layouts:
- **Solo Pi** with orchestrator, context builder and small worker.
- **Dual Node** with one Pi hosting orchestrator & context builder and another as small worker.
  - **Tri Node** where a laptop adds the large worker or the new web UI service (`cmd/webui`).
- **Power Management Node** that monitors solar power and sends Wake-on-LAN packets.
All machines stay in the same LAN and advertise their services via mDNS.

The [Quickstart section](../../README.md#quickstart) walks through building and launching the entire stack.

## Going Further

Once you are comfortable with the basics, explore the dedicated guides:

- [Node Registry](NodeRegistry.md) for details about the gRPC API
- [Local Container Registry](LocalContainerRegistry.md) for advanced build tips

For step-by-step instructions on preparing a worker and registering it, see [Worker Node Setup](Worker_Node_Setup.md) and [Node Registry](NodeRegistry.md).

