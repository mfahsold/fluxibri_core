---
title: Conky Resource Monitor
summary: Install and run a Lua-based Conky setup for local metrics.
updated: 2026-08-30
---

# Conky Resource Monitor

*Whirring wings keep a gentle watch over your system.*

This guide explains how to deploy Conky with Lua support on both a Raspberry Pi and a desktop client. The provided `setup_conky.sh` script installs the required packages, copies the configuration files and launches Conky in one step.

## Requirements

- Debian or Ubuntu based system with `apt-get`
- Network access to the shared NFS mount defined in `settings.lua`
- `lm-sensors` for temperature readings

## Directory structure

The repository stores all Conky files under `infra/conky`:

```
infra/conky/
├── settings.lua
├── functions.lua
└── conky.conf
```

Running the setup script copies these files to `~/.config/conky/` so Conky can load them automatically.

## Architecture

```
    [Sensors]      [NFS Share]
        |              |
        v              v
  +-----------+  +-----------+
  |  Raspi    |  |  Desktop  |
  |  Conky    |  |  Conky    |
  +-----------+  +-----------+
        ^              ^
        |              |
     setup_conky.sh installs and syncs configs
```

## Setup and usage

```bash
scripts/setup_conky.sh
```

The script installs packages when missing, copies the configuration under the current user and starts Conky. Pass `--install-only` if you want to launch it manually later.

Adjust `NET_IF` and `DISK_PATH` in `settings.lua` to match your network interface and mount point.

## Takeaway

Deploy the script on your Pi and desktop to keep a unified view of CPU load, memory usage and NFS status. Tiny wings will keep watch while you focus on development.
