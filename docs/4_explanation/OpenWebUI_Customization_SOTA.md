# Open WebUI Customizations - SOTA 2026 Pattern

Fluxibri employs a strict dual-pattern approach for customizing Open WebUI. This architecture ensures stability against upstream updates while still providing a deeply integrated user experience.

## The Problem: The Svelte DOM Trap
Early attempts at customizing Open WebUI relied on deeply injecting JavaScript via `MutationObserver` to hack the chat interface. This approach is highly volatile: every upstream update to Svelte components breaks the selectors, resulting in a maintenance nightmare.

## The Solution: The SOTA 2026 Dual-Pattern

### Pattern A: Static Global Assets (UI Branding & Ingestion)
Use **read-only shadow mounts** for assets that load globally across the entire UI.
*   **What goes here:** Custom themes/CSS, welcome modals, background services (like our ingestion watcher polling), and branding (e.g., logo overrides).
*   **How it works:** We mount generic `open-webui-custom.css` and `open-webui-custom.js` files over the dummy placeholders in `/app/backend/open_webui/static/`.
*   **Why it's safe:** It avoids touching the internal SQLite database (`webui.db`) and requires zero custom Docker image builds. The files survive container recreation.
*   **Location:**
    *   `deploy/k3s/apps/open-webui/configmap.yaml` (Defines the scripts)
    *   `deploy/k3s/apps/open-webui/deployment.yaml` (Mounts the files as `subPath` into `/app/backend/open_webui/static/loader.js` and `custom.css`)

### Pattern A.2: Drift-Safe Versioning (Frictionless Ops)

To prevent repo-vs-cluster UX version drift, Fluxibri uses hash-suffixed generated ConfigMaps for custom UX assets.

*   **Mechanism:** `configMapGenerator` hash suffix is enabled in `deploy/k3s/apps/open-webui/kustomization.yaml`.
*   **Result:** when `open-webui-custom.js` or `open-webui-custom.css` changes, the generated ConfigMap name changes, the Deployment template reference is updated, and Kubernetes performs a rollout automatically.
*   **Operational commands:**

```bash
# Check for repo-vs-cluster UX drift
make -C deploy/k3s openwebui-ux-check

# Sync canonical kustomization and wait for rollout
make -C deploy/k3s openwebui-ux-sync
```

This is the recommended path instead of ad-hoc `kubectl apply -f` on individual files.

### Pattern A.1: Identity Context Bridge (Roles + Groups)
The global custom payload now resolves user identity from Open WebUI session state and propagates stable headers on same-origin API requests.

*   **Headers propagated:** `X-User-ID`, `X-User-Role`, `X-User-Groups`
*   **Sources (fallback order):**
  1. `/api/v1/auths/` (authoritative self-session endpoint in the current Open WebUI runtime)
  2. JWT token claims in `localStorage.token`
  3. Cached identity context (`fluxibri_identity_ctx_v1`)
*   **Why this matters:** downstream components (for example `cognee-mcp-user-proxy`) can enforce role/group aware policy without brittle DOM hooks.

### Pattern B: Native Functions & Tools (The API/Chat Layer)
Use **Open WebUI's native API & Functions/Tools engine** for anything interacting with the chat window or external APIs.
*   **What goes here:** Custom buttons *inside* the chat, interactive charts, specific tool invocations (like searching the local cluster or executing python code), and system prompt overrides.
*   **How it works:** You write Python code that adheres to the Open WebUI `Tools` or `Pipes`/`Filters` specification. The LLM executes the tool, and returns Markdown to the WebUI. Open WebUI natively knows how to render Markdown, HTML snippets, and SVG charts returned by these tools.
*   **Why it's safe:** The WebUI natively supports these extensions. It requires ZERO DOM hacking. If Svelte updates, the WebUI maintainers ensure their Markdown renderer still works.

## Using the REST API

Open WebUI offers a comprehensive REST API. 

1. Create an admin user by registering through the web interface (the first registered user becomes the admin).
2. Go to `Settings -> Account -> API Keys` and generate a JWT token.
3. Access the API.

We have provided a Python wrapper and example script at `scripts/api/openwebui_client.py`.

### Common Endpoints for Automation:

- `GET /api/models` - List available models (from LiteLLM)
- `GET /api/v1/users/all` - List all registered users (requires admin)
- `POST /api/v1/auths/signup` - Register a new user
- `POST /api/v1/groups/create` - Create a new user group (requires admin)
- `POST /api/chat/completions` - Send a chat prompt (OpenAI compatible format)

## Automated Provisioning (Bootstrap)

For fresh cluster deployments, use the automated bootstrap script to set up the initial admin, users, and groups.

```bash
# Run the bootstrap script
python3 scripts/api/bootstrap_org.py

# Or use Fluxibri CLI wrappers
fluxibri webui setup
fluxibri webui bootstrap-org
```

### What the script does:
1.  **Health Check**: Waits for the Open WebUI backend to be responsive.
2.  **Signup Enablement**: Uses `kubectl exec` to temporarily set `enable_signup: true` in the internal SQLite `config` table.
3.  **Registration**: Sign up the admin and 5 standard users.
4.  **Organization**: Creates `Research_Team` and `Dev_Team` groups and assigns users.
5.  **Security Lockdown**: Sets `enable_signup: false` to prevent unauthorized manual registrations.

### Declarative Identity Spec (Recommended)

`bootstrap_org.py` supports `--spec` to define users/groups in one JSON file:

```json
{
  "users": [
    {"name": "Alice", "email": "alice@fluxibri.lan", "password": "<secret>", "role": "admin"},
    {"name": "Bob", "email": "bob@fluxibri.lan", "password": "<secret>", "role": "user"}
  ],
  "groups": [
    {"name": "Research_Team", "description": "Analysts", "members": ["alice@fluxibri.lan", "bob@fluxibri.lan"]}
  ]
}
```

Usage:

```bash
python3 scripts/api/bootstrap_org.py --spec ./identity-spec.json
```

## Troubleshooting

### 403 Forbidden on Signup
If the API returns `403 Forbidden` during signup, it means `ENABLE_SIGNUP` is disabled.
*   **Fix**: The `bootstrap_org.py` script handles this automatically.
*   **Manual Fix**:
    ```bash
    kubectl exec -it deployment/open-webui -n default -- \
      python -c "import sqlite3, json; db=sqlite3.connect('/app/backend/data/webui.db'); res = db.execute('SELECT data FROM config WHERE id=1').fetchone(); data = json.loads(res[0]); data['ui']['enable_signup'] = True; db.execute('UPDATE config SET data=? WHERE id=1', (json.dumps(data),)); db.commit();"
    ```

### 405 Method Not Allowed
Ensure you are using the correct prefix (`/api/v1/`) and verify the trailing slash requirement. Our `bootstrap_org.py` uses the discovered SOTA 2026 routes.
