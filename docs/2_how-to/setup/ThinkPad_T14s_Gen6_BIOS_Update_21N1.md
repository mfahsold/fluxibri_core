---
title: "ThinkPad T14s Gen 6 21N1 BIOS Update (2.28) via USB"
summary: "Vendor capsule for 21N1 when LVFS has no update — extract, USB, flash, re-audit"
updated: 2026-09-01
---

# ThinkPad T14s Gen 6 21N1 BIOS Update (2.28) via USB

This page is the **only** vendor-supported path for `21N1` when `fwupd` reports no update. `System Firmware 1.12 (N42ET38W)` → `2.28 (N42ET98W)` / `ECP 1.32 (N42HT58W)` is currently a **Windows Utility** (`DS569693` `N42UJ20W` `17 MiB` `PE32`) with no LVFS `cab` for `T14s Gen 6 (21N1)` on `fwupd.org`. Do not `fwupdmgr install` the raw `$0AN4200.FL1` — `fwupd` expects `MSCF` `cab`, hence `FuStructCabHeader.signature was not valid`.

## Current host evidence (T14s `21N1`, `7.0.0-34-qcom-x1e`)

- `fwupdmgr get-devices` → `System Firmware 222626066` (`1.12`) `Success`, `Prometheus 10.01.4234207` — `get-updates` → `Devices with no available firmware updates` (LVFS `21N1` not `Supported`).
- `qcom-apm gprsvc:1001002` `Failed to start APM port 130` + `q6apm-lpass-dais: ASoC error (-22) DISPLAY_PORT_RX_2` + `gcc/gpucc 3d6a000.gmu sync_state pending` trigger reboots when `llama` `mmap` (`22.1G`) + `pi` `q6apm` race. `thermal_zone` `90/115°C` vs `sensors 57°C`, `PSI 0`, `remoteproc running` — no thermal emergency.

## Prerequisites (explicit apply gate)

- External AC power, battery >50% (`upower -d` `percentage` `charging`), backup of `21N1` work.
- `cma=128M` + `s2idle` (`/proc/cmdline`) — required for `qcom` `remoteproc` on `X1E`.
- Mask `droid-juicer` (`systemctl mask droid-juicer.service`) — `qcom-firmware-extract` hangs Plymouth.
- `7zip`, `cabextract`, `innoextract` for extraction (`sudo apt install`).

## Download

- Lenovo `DS569693` `N42UJ20W` `2.28.1.32` (`2026-07-13`): <https://pcsupport.lenovo.com/us/en/products/laptops-and-netbooks/thinkpad-t-series-laptops/thinkpad-t14s-gen-6-type-21n1-21n2/downloads/ds569693-bios-update-utility-for-windows-11-arm-version-24h2-or-later-thinkpad-t14s-gen-6-type-21n1-21n2?category=BIOS%2FUEFI>
- Current release table: `N42UJ19W 2.27 (N42ET97W)` / `N42UJ20W 2.28 (N42ET98W)` `1.32` is latest; `N42UJ01W 1.12` is initial.

```bash
ls -lh ~/Downloads/n42uj20w.exe  # 17 MiB PE32
innoextract --list ~/Downloads/n42uj20w.exe 2>&1 | head -20
# → Rfs/Fw/N42ET98W/$0AN4200.FL1 (21M) + Rfs/Usb/Bootaa64.efi (986K)
mkdir -p /tmp/n42uj20w && innoextract -d /tmp/n42uj20w ~/Downloads/n42uj20w.exe
ls -lh "/tmp/n42uj20w/code\$GetExtractPath\$/Rfs/Fw/N42ET98W/\$0AN4200.FL1"
ls -lh "/tmp/n42uj20w/code\$GetExtractPath\$/Rfs/Usb/Bootaa64.efi"
```

`7z x` on the `PE` fails with `Data Error : [0]~` (tail `LZMA2:23` Inno `BlockPackSize`) — use `innoextract`.

## USB creation (capsule-on-disk, not `fwupd` `cab`)

`mkusbkey.bat` expects `FAT32` USB, `EFI/Boot` + `Flash`:

```bash
lsblk -d -o NAME,SIZE,MODEL
sudo mkfs.vfat -F 32 /dev/sdX1   # replace sdX1 with your stick
sudo mount /dev/sdX1 /mnt
sudo mkdir -p /mnt/EFI/Boot /mnt/Flash
sudo cp "/tmp/n42uj20w/code\$GetExtractPath\$/Rfs/Usb/Bootaa64.efi" /mnt/EFI/Boot/Bootaa64.efi
sudo cp "/tmp/n42uj20w/code\$GetExtractPath\$/Rfs/Fw/N42ET98W/\$0AN4200.FL1" /mnt/Flash/
ls -lh /mnt/EFI/Boot/Bootaa64.efi /mnt/Flash/\$0AN4200.FL1
sudo umount /mnt
```

Do **not** `sudo fwupdmgr install /tmp/.../\$0AN4200.FL1` — it is `data` not `MSCF`.

## Flash

1. Power on `21N1`, press `F12` → Boot Menu → `USB HDD`.
2. `Bootaa64.efi` loads capsule, `Flash` `$0AN4200.FL1` flashes `BIOS 2.28` + `ECP 1.32`. Several reboots, Lenovo logo, `BIOS Self Healing backup progressing` — **do not power off** (5-10 min).
3. After reboot to Ubuntu:
   ```bash
   fwupdmgr get-devices 2>&1 | grep -A 2 "System Firmware"
   # → 2.28 (N42ET98W) Success
   sudo dmesg -T 2>&1 | tail -20
   cat /sys/class/remoteproc/remoteproc*/state; cat /sys/class/thermal/thermal_zone0/trip_point_1_temp
   ```

## Rollback

LVFS downgrade not guaranteed for `21N1`. Keep `n42uj01w.exe` (`1.12`) as rollback capsule and the same USB method. `fwupd` `downgrade` may still show `No updates` — use USB.

## Related

- `GH 3368` — hardware provenance + `qcom-apm`/`gmu`/`DISPLAY_PORT_RX_2` evidence.
- `scripts/ops/t14s-x1e-stabilize.sh` — `droid-juicer` masking.
- `deploy/k3s/CLUSTER_STATE.md` — not a laptop firmware doc, do not duplicate `21N1` there.
