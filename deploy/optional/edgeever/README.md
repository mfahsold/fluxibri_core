# Optional EdgeEver Collaborative Workspace (External Docker Service)

Fluxibri can escalate complex, persistent, or collaborative answers (e.g. travel
plans, project dossiers, burst-swarm research outputs, images, and 3D assets)
into a self-hosted [EdgeEver](https://github.com/tianma-if/edgeever) notebook
over Streamable-HTTP MCP (`/mcp`).

> **License boundary:** EdgeEver is `AGPL-3.0`, whereas `fluxibri_core` is
> `MIT`. EdgeEver runs strictly as a separate optional Docker container and is
> contacted only over HTTP/MCP (`fluxibri/edgeever_bridge.py`). No EdgeEver
> source code is copied or linked into `fluxibri_core`.

## Why Docker uses RAM (and how to keep it near zero)

EdgeEver itself is a **single lightweight Bun + SQLite process** (no Postgres,
no Redis, no bundled LLM). There is no official standalone server binary, so
Docker is the standard self-hosting path — the RAM cost depends entirely on
*where* Docker runs:

| Host | Docker overhead | Recommended? |
|---|---|---|
| **macOS + Docker Desktop** | **2–4+ GiB idle** (always-on Linux VM) | No — only for quick tests |
| **macOS + Colima / OrbStack** | Much lower VM footprint (`~512–1024 MiB` cap) | Okay if you have no Linux node |
| **Linux node (`fluxibri-server` / `pi`)** | **0 MiB VM overhead** — measured **61.9 MiB** idle (`v2.43.0`), capped at `mem_limit: 512m` | **Yes (recommended)** |
| **Your Mac when EdgeEver runs on a LAN node** | **0 MiB Docker RAM** (only `WKWebView` while the Workspace window is open) | **Best** |

## 1. Guided one-command install (recommended)

Use the installer routine (mirrors `scripts/install_remote.sh` and reads
`~/.fluxibri/hosts.json` without ever committing host addresses):

```sh
# Interactive guide (checks nodes, warns about macOS Docker Desktop VM, walks through setup)
fluxibri workspace install

# Or directly via Make / script:
make install-edgeever DEVICE=fluxibri-server DRY=1   # preview every step first
make install-edgeever DEVICE=fluxibri-server         # deploy onto Linux node
```

What the installer does automatically:
- Warns if you try to run locally on macOS and recommends a Linux node from `~/.fluxibri/hosts.json`.
- Checks Linux kernel `>= 5.6`, free RAM, free disk space, and Docker Compose v2.
- If Docker is missing on Linux, offers an explicit `--install-docker` option (never installs system packages silently).
- Generates a strong random `EDGE_EVER_AUTH_PASSWORD` on first install and preserves existing `.env` files on re-runs.
- Copies `compose.yaml` with `mem_limit: 512m`, `EDGE_EVER_LOCAL_DEMO_SEED=false` (clean workspace without demo clutter), and bounded log rotation (`10m × 3`).
- Starts EdgeEver, waits for `/api/health`, saves web-login credentials locally (**macOS Keychain** or `~/.fluxibri/edgeever.login.json` `0600` on Linux — never echoed to logs), and automatically creates the `Fluxibri Workspace` notebook plus a write-scoped MCP token in `~/.fluxibri/edgeever.json` (`0600`).
- Inside **Fluxibri.app**, **More → Workspace (EdgeEver)…** docks right beside `Fluxibri` (10 px gap, Light/Dark contrast sync) with toolbar controls **`⇄ Fluxibri`**, **`↻`**, **`Login`** (copies the saved Keychain password), **`URL`**, **`↗`**, and **`Kommentare`** (`⌘⇧R`). On the CLI, run `fluxibri workspace login --copy`.

## 2. AI inference boundary (Powergate stays loopback-only)

Fluxibri's own EdgeEver flows (burst-swarm exports, dossier/image/3D mirroring,
chat tools `workspace_list`/`workspace_read`/`workspace_write`, and
`@fluxibri:` comment resolution) already talk to your local Powergate on
`127.0.0.1:8091`.

By design, Powergate binds strictly to loopback (`127.0.0.1:8091`) — do **not**
rebind it to `0.0.0.0` just to reach it from a separate Linux Docker host.
The macOS Workspace window keeps EdgeEver's own chat sidebar collapsed and
hidden by default, so Fluxibri's Ask/Voice chat remains the only chat surface.
If you also want EdgeEver's optional built-in AI button inside the browser UI
on a remote node, forward Powergate explicitly via an SSH reverse tunnel
(or run a loopback-bound host gateway mapping) and point EdgeEver **Settings →
AI / Provider** at that forwarded endpoint with model `agent`.

## 3. Manual MCP token fallback (only if MFA is enabled)

1. In EdgeEver, create a dedicated notebook (e.g. **`Fluxibri Workspace`**).
2. Open **Profile → API / MCP** and create a token with **Custom access**
   (Read/write), whitelisted **only** to `Fluxibri Workspace`.
3. Save the connection settings on the Fluxibri host with mode `0600`:

```sh
python3 scripts/install_edgeever.py --configure-only --url http://<edgeever-host>:8787
```

Alternatively, pass environment variables: `EDGEEVER_URL`, `EDGEEVER_TOKEN`,
and optionally `EDGEEVER_NOTEBOOK` (default: `Fluxibri Workspace`).

## 4. Manual Docker Compose (advanced)

```sh
cd deploy/optional/edgeever
cp .env.example .env
# Edit .env to set a long random EDGE_EVER_AUTH_PASSWORD (and EDGE_EVER_BIND=0.0.0.0 on LAN hosts)
docker compose up -d
docker compose ps
```

> **Verified env var & MCP contract (`v2.43.0`):** EdgeEver's Bun server reads
> `EDGE_EVER_AUTH_PASSWORD` and `EDGE_EVER_DATA_DIR` inside the container (not
> `AUTH_PASSWORD` / `DATA_DIR`), and `EDGE_EVER_LOCAL_DEMO_SEED=false` keeps
> new workspaces clean. Its MCP API writes `contentMarkdown` (not `content`).
> On a fresh Linux install, `usermod -aG docker "$USER"` takes effect on the
> next SSH login; `install_edgeever.py` falls back to `sudo -n docker compose
> up -d` automatically.

## 5. Collaborative `@fluxibri` comment workflow & telemetry

EdgeEver does not expose native inline comment threads, so Fluxibri uses a
revision-safe Markdown marker protocol inside workspace notes:

```markdown
- [ ] @fluxibri: shorten day 5 and focus more on the west coast
```

Clicking **Kommentare** (`⌘⇧R`) in **More → Workspace (EdgeEver)…** (or
running `process_note_comments()` / `process_notebook_comments()`) reads the
note and revision, scans the full notebook whenever EdgeEver's SPA keeps
`window.location` at `/`, runs Powergate with `expectedRevision`, strips
self-mentions to prevent reply loops, and marks handled items as
`- [x] @fluxibri: ...`.

Redacted operational events (`edgeever.status`, `edgeever.export`,
`edgeever.resolve`, `edgeever.search`, `edgeever.read`, `edgeever.login_copy` —
never passwords, tokens, or note content) are logged with mode `0600` to
`~/.fluxibri/state/edgeever-events.jsonl` and included in `python3 scripts/stats.py`.

## 6. Regular model selection hygiene

Use the existing Pareto evaluator to re-check which models deserve the `large`,
`burst`, and `verifier` roles as new open-weight releases appear:

```sh
python3 scripts/select_models.py /path/to/eval_*.json --channels http://127.0.0.1:8091/channels --emit-pools
```
