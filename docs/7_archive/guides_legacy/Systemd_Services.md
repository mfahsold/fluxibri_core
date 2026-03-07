---
title: "Systemd Services"
updated: 2026-01-09
---

*A swift bird keeps our daemons poised to soar.*

# Systemd Services

Systemd handles automatic restarts and log collection for each Fluxibri
binary. The sample units below expect binaries in `/usr/local/bin` and
read shared variables from `/etc/fluxi.env`.

# # Sample units

# ## orchestrator.service

``` ini
[Unit]
Description=Fluxibri Orchestrator
After=network.target

[Service]
EnvironmentFile=/etc/fluxi.env
ExecStart=/usr/local/bin/orchestrator
Restart=always

[Install]
WantedBy=multi-user.target
```

# ## retriever.service

``` ini
[Unit]
Description=Fluxibri Retriever
After=network.target

[Service]
EnvironmentFile=/etc/fluxi.env
ExecStart=/usr/local/bin/retriever
Restart=always

[Install]
WantedBy=multi-user.target
```

# ## context_builder.service

``` ini
[Unit]
Description=Fluxibri Context Builder
After=network.target

[Service]
EnvironmentFile=/etc/fluxi.env
ExecStart=/usr/local/bin/context_builder
Restart=always

[Install]
WantedBy=multi-user.target
```

# ## worker.service

``` ini
[Unit]
Description=Fluxibri Worker
After=network.target

[Service]
EnvironmentFile=/etc/fluxi.env
ExecStart=/usr/local/bin/worker_big
Restart=always

[Install]
WantedBy=multi-user.target
```

Load common environment variables through the `EnvironmentFile` option
so each unit pulls from the same `.env` file. Edit `/etc/fluxi.env` to
match your setup.

# # Environment file

Create a global config so every unit shares the same settings:

``` bash
sudo tee /etc/fluxi.env <<'EOF'
REDIS_HOST=localhost
SMALL_MODEL_PATH=/opt/models/phi-mini.gguf
LOG_FILE=/var/log/fluxi.log
EOF
```

The worker and orchestrator pick up these variables on startup.

# # Logs

`journalctl -u <service>` shows recent output. Rotate `logs/fluxi.log`
as described in the [Operations guide](Operations.md#log-rotation).

------------------------------------------------------------------------

Takeaway: drop these units in `/etc/systemd/system`, reload daemon and
enable them to keep Fluxibri services fluttering on boot.
