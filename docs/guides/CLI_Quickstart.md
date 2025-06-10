---
title: CLI Quickstart
summary: Quick guide for using Fluxibri from the command line.
updated: 2025-06-06
---

# CLI Quickstart

This guide shows how to use **Fluxibri** from the command line. It targets developers who want to experiment with the orchestrator and workers.

## Requirements
- Python 3.11 or 3.12
- `poetry` installed
- running `redis-server` (local or networked)

## Installation

```bash
poetry install
poetry run build-proto
```

If you prefer a native binary, you can use the Go based CLI as well:

```bash
go run ./cmd/fluxibri dev-up --skip-tests
```


## Start the services

To start all core components from a single terminal, run:

```bash
poetry run fluxibri dev-up
```

The Go CLI expects `python3` by default. Set `PYTHON_BIN=python` or pass
`--python-bin python` if your system only provides the `python` command.

`dev-up` uses the `redis.conf` file in the project root by default. Set `REDIS_CONF=/path/to/redis.conf` to use a custom configuration.

This launches the orchestrator, workers and helper services in the background.

To speed up the small worker you can specify a thread count:

```bash
poetry run python scripts/worker_small_entrypoint.py --threads 6
```

The same effect can be achieved with `WORKER_THREADS=6`.

For cleaning up the Docker environment, use

```bash
poetry run fluxibri cleanup --force
```

```bash
go run ./cmd/fluxibri cleanup --force
```

With `--prune-volumes` you can also remove orphaned volumes. Use `--profile <service>` to stop only specific containers. The command internally calls `scripts/cleanup_env.py` and is useful before building new images or after a `git pull`.

## Test your first prompt

In a second terminal, send a prompt to the orchestrator and follow the response token by token:

```bash
poetry run python -m fluxibri.prompt_composer.cli "Hello World"
```

Optionally you can enable the large model:

```bash
poetry run python -m fluxibri.prompt_composer.cli "Write a haiku" --big
```

More flags are available with:

```bash
poetry run python -m fluxibri.prompt_composer.cli --help
```

## Naming Workshop

The creative workshop demonstrates several small workers that comment on naming ideas. Start it with:

```bash
poetry run fluxibri workshop
```

```bash
go run ./cmd/fluxibri workshop --stream
```

Use ``--stream`` to output tokens as they arrive. A more advanced variant with feedback logging is available via ``poetry run alpha-workshop``. Run the commands from the project root so that ``Marketing_Namensideen.md`` in ``docs/business`` can be found.
