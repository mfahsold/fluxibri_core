---
title: Google Drive Backup
summary: Use rclone to mirror the repo to Google Drive while respecting ignore rules.
updated: 2025-06-10
---

# Google Drive Backup

Although Fluxibri emphasises an offline-first workflow, you may keep an extra copy
of the repository on Google Drive. The CLI tool `rclone` can mirror the
folder tree without creating archives.

## Install and configure `rclone`

```bash
curl https://rclone.org/install.sh | sudo bash
rclone config
```

Create a remote called `gdrive` and follow the OAuth instructions. The
default settings are usually sufficient.

## Sync with filter rules

The repository contains a `.rclone-filter` file that mirrors the `.gitignore`.
It excludes cached data and large model files while keeping tracked docs.
Run the sync command with this filter:

```bash
rclone sync . gdrive:RepoBackup --filter-from .rclone-filter
```

The command copies all regular files to the `RepoBackup` folder in your
Google Drive but skips ignored artifacts.

## Periodic backups

You can automate the sync every 15 minutes via `cron`:

```bash
*/15 * * * * /usr/bin/rclone sync /path/to/repo gdrive:RepoBackup --filter-from /path/to/repo/.rclone-filter
```

Adjust the path and destination as needed. A systemd timer works as well if
you prefer more detailed logging.

> Note: Remote backups are optional. The project continues to run entirely
> offline, but an extra copy on another provider can be handy during
development.

