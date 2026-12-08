# T14s Hexagon NPU Worker (`:8087`)

ThinkPad T14s Gen 6 (Snapdragon X Elite, Ubuntu ARM64) running
`LFM3-1.7B-QAD-Q4_0` on the Qualcomm Hexagon HTP v73 NPU as an
OpenAI-compatible `llama-server` channel behind the workstation Powergate
(`:8091`).

## Role in the Fleet

- **Channel:** `t14s-lfm3` (`http://<t14s-host>:8087/v1`, `draw_w: 15.0`)
- **Model alias:** `lfm3-1.7b`
- **Performance:** ~45 tok/s on Hexagon HTP v73, ~15 W package draw

## Install / Update

From the workstation checkout:

```bash
make install-t14s HOST=user@t14s-host
```

This syncs the committed tree to `~/fluxibri_core`, writes a
`.fluxibri-release` stamp, installs the user-level systemd unit
`~/.config/systemd/user/fluxibri-lfm3.service`, reloads `systemctl --user`,
and verifies `http://127.0.0.1:8087/health`.

Ensure user lingering is enabled once on the host so the service stays up
across SSH logouts:

```bash
loginctl enable-linger "$USER"
```

## Health & Logs

```bash
systemctl --user status fluxibri-lfm3
journalctl --user -u fluxibri-lfm3 -f
curl -s http://127.0.0.1:8087/health
curl -s http://127.0.0.1:8087/v1/models
```
