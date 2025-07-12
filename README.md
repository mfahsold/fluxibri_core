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

### First time setup

*Gather your tools as the hummingbird builds its nest.*

Clone the repository and run `scripts/install_go_local.sh` to fetch Go and build
the local dependencies. Compile the CLI with `go build -o fluxibri ./cmd/fluxibri`,
then execute `./fluxibri install --yes`. Copy `.env.example` to `.env` and
download the models with `./fluxibri model env --download`. Launch the stack with
`fluxibri devstack --build`.

Your local environment is ready.

### Rebuild after code changes

*The bird refreshes its feathers before the next flight.*

Run `fluxibri devstack --build` whenever you change the code to rebuild images
and start the stack.

Your updates take effect immediately.

### Start without rebuilding

*Let the hummingbird take off without rebuilding the nest.*

If images already exist, start the stack quickly with `fluxibri up`.

You can resume work in seconds.
