---
title: Fluxibri

summary: Overview and local preview instructions
updated: 2026-09-27

---

# Fluxibri

Fluxibri orchestrates lightweight language models on everyday hardware.
All documentation lives in [docs/README.md](docs/README.md).
Browse the [Backlog Overview](docs/general/backlog.md#backlog-overview) to see what's next
and consult the [Troubleshooting guide](docs/technical/guides/Troubleshooting.md)
when you run into issues.
See [docs/technical/guides/README.md](docs/technical/guides/README.md) for in-depth guides.
Automated contributors must read [AGENTS.md](AGENTS.md) before making changes.

## Quickstart

*A swift wingbeat prepares your workspace.*

Clone the repository, run `scripts/install_go_local.sh` and build **llama.cpp** with `scripts/setup_llama_cpp.sh`. Source `local_env/llama_env.sh` afterwards. Build the CLI, run `./fluxibri install --yes` to install Docker, Redis and other prerequisites, then set up the hooks with `pre-commit`. Copy `.env.example` to `.env` and download the models. Start the stack using `./fluxibri devstack --build` and run `go test ./...` to verify the setup. The copy‑and‑paste list lives in [docs/snippets/quickstart_commands.md](docs/snippets/quickstart_commands.md).
