---
title: Samba Share Setup
summary: Configure a local Samba server and mount it on clients.
updated: 2026-10-08
---

# Samba Share Setup

*Our hummingbird pecks at a shiny new perch, ready to share its treasure.*

This guide explains how to install Samba on a Debian-based host, create a dedicated user and expose a share for Fluxibri models. The same steps work on Ubuntu and Raspberry Pi OS.

## 1. System and package installation

```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y samba samba-common-bin smbclient
```

## 2. Create users

```bash
sudo useradd -m -s /usr/sbin/nologin nasuser
sudo smbpasswd -a nasuser
sudo smbpasswd -e nasuser
```

## 3. Directories and permissions

```bash
sudo mkdir -p /srv/share/models /srv/share/logs
sudo chown -R nasuser:nasuser /srv/share
sudo chmod -R 2770 /srv/share
```

Place models under `/srv/share/models` and keep a common log folder at
`/srv/share/logs`. All nodes can write there when `LOG_FILE` points to the
network share—see [Logging](Logging.md#shared-log-storage).

## 4. /etc/samba/smb.conf

Append the following lines to the end of your `smb.conf`:

```ini
[global]
  log file = /var/log/samba/log.%m
  max log size = 1000
  server role = standalone server
  map to guest = Bad User
  passdb backend = smbpasswd

[FluxShare]
  comment = FluxShare: common network share
  path = /srv/share
  browseable = yes
  read only = no
  valid users = nasuser
  force user = nasuser
  create mask = 0777
  directory mask = 0777
```

Run `sudo testparm` to check the syntax, then restart the service:

```bash
sudo systemctl restart smbd
sudo systemctl status smbd
```

## 5. Local tests

```bash
smbclient -L localhost -U nasuser
smbclient //localhost/FluxShare -U nasuser -c 'ls'
```

Uploading a file should succeed:

```bash
smbclient //localhost/FluxShare -U nasuser -c 'put /etc/hostname testfile'
```

## 6. Environment variables

Add these lines to `.env` if you mount the share with `mount_model_cache.sh`:

```bash
# Example Samba share
SAMBA_USER=nasuser
SAMBA_PASS=changeme
MODEL_CACHE_SERVER=//192.168.2.22/FluxShare
```

Set `MODEL_CACHE` to the mount point on the client, e.g. `/mnt/fluxibri-models`.

## 7. Client mounts

- **Windows**: `\\192.168.2.22\FluxShare`
- **macOS**: `smb://192.168.2.22/FluxShare`
- **Linux** `/etc/fstab`:
  `//192.168.2.22/FluxShare /mnt/FluxShare cifs credentials=/home/user/.smbcredentials,uid=1000,gid=1000,dir_mode=0777,file_mode=0777,_netdev 0 0`

## Takeaway

Once the share responds to `smbclient`, Fluxibri workers can mount it via `MODEL_CACHE_SERVER` and reuse the same weights. The hummingbird has a reliable depot to visit.
