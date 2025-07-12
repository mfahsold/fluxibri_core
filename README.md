---
title: Fluxibri

summary: Overview and local preview instructions
updated: 2026-09-27

---

# Fluxibri

Fluxibri orchestrates lightweight language models on everyday hardware.
All documentation lives in [docs/README.md](docs/README.md).
See [docs/technical/guides/README.md](docs/technical/guides/README.md) for in-depth guides.
Automated contributors must read [AGENTS.md](AGENTS.md) before making changes.

## Quickstart

*A swift wingbeat prepares your workspace.*

Follow these steps to build the CLI, fetch the weights and launch the
development stack. The commands are sourced from
`docs/snippets/quickstart_commands.md` so every guide stays consistent. For a deeper tour see
[docs/technical/guides/CLI_Quickstart.md](docs/technical/guides/CLI_Quickstart.md):

--8<-- "docs/snippets/quickstart_commands.md"

Run `scripts/check_redisearch.sh` to verify the RediSearch module loaded once
Redis is running.

Stop the services with `fluxibri down` and restart them later with
`fluxibri up`. The helper verifies required tools and model paths on each run.

See [docs/technical/guides/Precommit_Hooks.md](docs/technical/guides/Precommit_Hooks.md) for
details about the hooks. With all checks passing, the stack stays light on its wings.
