# Claude CLI: Switching between Subscription and Cluster Router

This guide explains how to switch between your official Claude Pro subscription and the Fluxibri Cluster Router (Claude Code Router).

## Summary of Aliases

We have harmonized the environment across all cluster nodes. You can use the following aliases to switch modes:

| Alias | Mode | Target | Use Case |
|-------|------|--------|----------|
| Alias | Mode | Target | Use Case |
| :--- | :--- | :--- | :--- |
| `claude-pro` | **Subscription** | `api.anthropic.com` | Official Anthropic models, personal quota. |
| `claude-cluster` | **Gateway** | `claude.fluxibri.lan` | Fluxibri models, Together AI (Kimi, Ministral), Local models. |

---

## 1. Mode: Claude Pro (Subscription)

If you have a Claude Pro subscription and want to use your included CLI quota directly with Anthropic.

### Usage of the Claude Pro Mode

```bash
claude-pro
```

### Effect of the Claude Pro Mode

- Unsets `ANTHROPIC_API_KEY`.
- Unsets `ANTHROPIC_BASE_URL`.
- Runs the `claude` CLI using your local login credentials (from `claude login`).

---

## 2. Mode: Fluxibri Cluster (Gateway)

If you want to use the cluster's aggregated models (Kimi, Ministral, Llama 3, or local models).

### Usage of the Fluxibri Cluster Mode

```bash
claude-cluster
```

### Effect of the Fluxibri Cluster Mode

- Sets `ANTHROPIC_BASE_URL` to `http://claude.fluxibri.lan`.
- Sets `ANTHROPIC_API_KEY` to `sk-ant-api-v1-fluxibri-ccr-token`.
- Runs the `claude` CLI pointing to our internal CCR gateway.

### Handling the "Custom API Key" Prompt

When you run `claude-cluster` for the first time in a session, the CLI will output:

```text
Detected a custom API key in your environment
...
Do you want to use this API key?
❯ 1. Yes
  2. No (recommended)
```

**You MUST select `1. Yes`** to use the cluster gateway. This tells the CLI to ignore your Pro login for this specific session and use the provided environment variable.

### Switching Models in the Cluster

Once inside the `claude-cluster` session, you can use the `/model` command to switch between available providers and models. The list is provided by the gateway:

- `claude-3-5-sonnet-20241022` (**Local 7B Default**)
- `fluxibri-7b-local` (**Direct Local Access**)
- `claude-opus-4-5-20251101` (**Together Llama 70B**)
- `together-llama-3.3-70b` (**Native Together ID**)
- `together-deepseek-v3` (**DeepSeek Choice**)
- `claude-haiku-4-5-20251001` (**Local 0.5B Eco**)

---

## 🛠️ Infrastructure Details

- **Gateway URL**: `http://claude.fluxibri.lan` (internal to LAN)
- **Token**: `fluxibri-ccr-token` (required for CCR authentication)
- **Router Logic**: Managed via `claude-code-router` in the `fluxibri-apps` namespace.
- **Backend**: Proxies requests to `litellm.llama-box-system.svc.cluster.local:4000`.

---

## 💡 Troubleshooting

- **"Permission Denied" inside the CLI**: Ensure you selected **"Yes"** at the prompt.
- **"502 Bad Gateway"**: Check if the router pod is healthy: `kubectl get pods -n fluxibri-apps -l app=claude-router`.
- **"Command not found"**: Ensure you have reloaded your shell (`source ~/.bashrc`) or that you installed the router locally (`npm install -g @musistudio/claude-code-router`).
