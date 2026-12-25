# Optional EdgeEver Collaborative Workspace (External Docker Service)

Fluxibri can escalate complex, persistent, or collaborative answers (e.g. travel
plans, project dossiers, burst-swarm research outputs) into a self-hosted
[EdgeEver](https://github.com/tianma-if/edgeever) notebook over Streamable-HTTP
MCP (`/mcp`).

> **License boundary:** EdgeEver is `AGPL-3.0`, whereas `fluxibri_core` is
> `MIT`. EdgeEver runs strictly as a separate optional Docker container and is
> contacted only over HTTP/MCP (`fluxibri/edgeever_bridge.py`). No EdgeEver
> source code is copied or linked into `fluxibri_core`.

## 1. Deploy on a low-power LAN host (`pi5` arm64 or `fluxibri-server` amd64)

```sh
cd deploy/optional/edgeever
cp .env.example .env 2>/dev/null || cat > .env <<'EOF'
EDGE_EVER_VERSION=v2.43.0
EDGE_EVER_BIND=0.0.0.0
EDGE_EVER_PORT=8787
EDGE_EVER_AUTH_PASSWORD=replace-with-a-long-random-password
EOF
docker compose up -d
docker compose ps
```

*(Pin `EDGE_EVER_VERSION` to the release you want to run; the official GHCR
image supports both `linux/amd64` and `linux/arm64` on kernel `>= 5.6`.)*

## 2. Wire Fluxibri's inference cluster into EdgeEver

In EdgeEver **Settings → AI / Provider**, configure a custom OpenAI-compatible
endpoint pointing at your local gate:

- **Base URL:** `http://<mac-or-gate-host>:8091/v1`
- **Model:** `agent` (or `swarm` for parallel fleet dispatch)

## 3. Create a notebook-scoped MCP token (least privilege)

1. In EdgeEver, create a dedicated notebook (e.g. **`Fluxibri Workspace`**).
2. Open **Profile → API / MCP** and create a token with **Custom access**
   (Read/write), whitelisted **only** to `Fluxibri Workspace`.
3. Save the connection settings on the Fluxibri host with mode `0600`:

```sh
cat > ~/.fluxibri/edgeever.json <<'EOF'
{
  "url": "http://<edgeever-host>:8787",
  "token": "<paste-notebook-scoped-mcp-token>",
  "notebook": "Fluxibri Workspace",
  "enabled": true
}
EOF
chmod 600 ~/.fluxibri/edgeever.json
```

Alternatively, pass environment variables: `EDGEEVER_URL`, `EDGEEVER_TOKEN`,
and optionally `EDGEEVER_NOTEBOOK` (default: `Fluxibri Workspace`).

## 4. Collaborative `@fluxibri` comment workflow

EdgeEver does not expose native inline comment threads, so Fluxibri uses a
revision-safe Markdown marker protocol inside workspace notes:

```markdown
- [ ] @fluxibri: shorten day 5 and focus more on the west coast
```

Running `process_note_comments()` reads the current note + revision, executes
the requested update (using `expectedRevision` for optimistic concurrency),
and marks handled items as `- [x] @fluxibri: ...`. Every edit stays visible in
EdgeEver's built-in revision history.

## 5. Regular model selection hygiene

Use the existing Pareto evaluator to re-check which models deserve the `large`,
`burst`, and `verifier` roles as new open-weight releases appear:

```sh
python3 scripts/select_models.py /path/to/eval_*.json --channels http://127.0.0.1:8091/channels --emit-pools
```
