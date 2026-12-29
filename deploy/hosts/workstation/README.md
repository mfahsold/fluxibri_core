# Workstation Deployment (Apple Silicon macOS)

The workstation hosts the sole production Powergate authority (`:8091`), the
local session service (`fluxibri-sessiond`), the optional background scheduler,
and loopback-only on-demand local workers rendered by `scripts/setup.py` into
`~/Library/LaunchAgents/`.

## LaunchAgent Templates

| Label | Port (Backend) | Role |
|---|---|---|
| `com.fluxibri.powergate` | `:8091` | Production Rust Powergate decision authority (`fluxibri-gate --production`) |
| `com.fluxibri.sessiond` | Unix socket | Durable local conversations and voice leases (`fluxibri-sessiond`) |
| `com.fluxibri.plant-sim` | `:9123` | Optional local demo PV plant simulator |
| `com.fluxibri.scheduler` | — | Optional solar background task scheduler |
| `com.fluxibri.vision` | `:8090` (`:8290`) | Unified Unsloth Core MLX text + vision worker (`mac-text` / `mac-vision`) |
| `com.fluxibri.code` | `:8095` (`:8295`) | On-demand `llama-server` GGUF code/text worker (`mac-code`; replaces legacy `com.fluxibri.smolswarm`) |
| `com.fluxibri.image` | `:8094` (`:8294`) | On-demand MFLUX image generation worker (`mac-image`) |
| `com.fluxibri.pixelart` | `:8096` (`:8296`) | On-demand pixel-art image worker (`mac-pixelart`) |
| `com.fluxibri.unsloth` | `:8099` (`:8299`) | Optional Unsloth Core MLX text pilot |

## Configuration Profiles

- [powergate.local.env.example](powergate.local.env.example): loopback-only
  single-host default copied once to `~/.fluxibri/powergate.env` by
  `scripts/setup.py --install-gate`.
- [powergate.env.example](powergate.env.example): multi-host 3-layer reference
  profile (`mac-*`, `gpu-text`, `jetson-text`, `t14s-*`, `pi-*`,
  `pi-worker-cpu`, `code` alias, and `large_max_tokens: 4096`).

Existing `~/.fluxibri/powergate.env` files are household truth and are never
overwritten by installation. When installing `com.fluxibri.code`,
`scripts/setup.py` automatically unloads and removes any legacy
`com.fluxibri.smolswarm` LaunchAgent before binding `:8095`.

See [docs/install.md](../../../docs/install.md) and
[docs/operations.md](../../../docs/operations.md) for installation, dev mode,
and rollback runbooks.
