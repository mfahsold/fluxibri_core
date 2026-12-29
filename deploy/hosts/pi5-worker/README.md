# Secondary Pi 5 CPU Worker (`pi-worker`, `:8191`)

Dedicated 16 GiB Raspberry Pi 5 running the on-demand Tarkh v2.4.1 bare-metal
CPU text worker (`fluxibri-cpu.service`, `127.0.0.1:8191` -> `:8192`) behind
the workstation Powergate (`:8091`, channel `pi-worker-cpu`, `host_group:
"pi-worker"`).

## Role in the Fleet

- **Channel:** `pi-worker-cpu` (forwarded to workstation loopback `:8198` ->
  remote `127.0.0.1:8191`, `host_group: "pi-worker"`, `text_only: true`,
  `on_demand: true`, `draw_w: 27.0`, context `4096`)
- **Unit:** [fluxibri-cpu.service](fluxibri-cpu.service) (replaces legacy
  `fluxibri-tarkh-qwen.service`, which `scripts/install_remote.sh` stops,
  disables, and removes automatically before starting `fluxibri-cpu.service`)
- **Standby proxy:** `fluxibri-on-demand` answers `/healthz` passively without
  cold-loading the `.tarkh` pack, wakes `quanta_core` on loopback `:8192` on
  the first admitted request, and unloads it after 900 s idle.

## Install / Update

Add `"pi-worker": "<operator>@<host>"` to `~/.fluxibri/hosts.json` on the
workstation, then deploy:

```bash
make install-pi-worker RESTART=1
make release-audit
```

Ensure user lingering is enabled once on the host so the user unit stays active
across SSH logouts:

```bash
loginctl enable-linger "$USER"
```

## Health & Logs

```bash
systemctl --user status fluxibri-cpu.service
journalctl --user -u fluxibri-cpu.service -f
curl -fsS http://127.0.0.1:8191/healthz
```

Per-host model or thread overrides can be placed in `~/.fluxibri/tarkh.env`.
See [Pi 5 Tarkh setup](../pi5/README.md#6-qualify-the-optional-tarkh-text-worker)
and [models.md](../../../docs/models.md) for staging instructions and measured
throughput.
