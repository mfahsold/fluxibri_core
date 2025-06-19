---
title: Cobra CLI Overview
summary: Structure of Fluxibri's Cobra commands and Redis configuration.
updated: 2025-07-18
---

# Overview

Fluxibri uses [Cobra](https://github.com/spf13/cobra) for its command-line tools.
The main entry point lives in [`cmd/fluxibri`](https://github.com/mfahsold/llm_local/blob/main/cmd/fluxibri/main.go).
This short guide explains how the root command and its subcommands are built and
how the services connect to Redis.

## Command Structure

`cmd/fluxibri/main.go` defines a root command named `fluxibri` and currently one
subcommand `dev-up`:

```go
var rootCmd = &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}
var debug bool
var devUpCmd = &cobra.Command{
    Use:   "dev-up",
    Short: "Start Redis and worker processes",
    Run: func(cmd *cobra.Command, args []string) {
        runDevUp(debug)
    },
}
devUpCmd.Flags().BoolVar(&debug, "debug", debugEnv, "enable debug output")
rootCmd.AddCommand(devUpCmd)
```

The `dev-up` command launches Redis and the worker processes. A `--debug` flag
forwards verbose output to help troubleshooting. Additional commands will be
added over time, following the same pattern.

Run the CLI with `go run ./cmd/fluxibri dev-up` or build a binary via `go build`.

## Redis Integration

All services use [go-redis/v9](https://github.com/redis/go-redis) for database
access. Connections are created with the host and port from the environment:

```go
rdb := redis.NewClient(&redis.Options{Addr: host + ":" + port, DB: db})
```

Here `db` is parsed from `REDIS_DB` and defaults to `0`.

Set `REDIS_HOST`, `REDIS_PORT` and optionally `REDIS_DB` in your `.env` file to configure the address.
Optional settings like `REDIS_CONF` and `REDIS_MODULES_DIR` adjust the embedded
`redis-server` used by `dev-up`.
All available variables are explained in [Environment Variables](Environment.md).

For practical walkthroughs, try the [CLI Quickstart](CLI_Quickstart.md) and the
[Quickstart](Quickstart.md). These guides demonstrate the commands above in a
minimal build-and-run workflow.

