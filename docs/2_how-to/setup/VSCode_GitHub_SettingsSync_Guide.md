---
title: "VSCode Settings Sync Setup Guide - GitHub Account Integration"
summary: "Synchronize MCP agent configurations across multiple machines via GitHub account"
updated: 2026-01-05
category: "how-to"
tags: ["vscode", "settings-sync", "github", "mcp", "setup"]
---

# VSCode Settings Sync & GitHub Integration

## Overview

**VSCode Settings Sync** lets you synchronize your development environment (settings, extensions, keybindings, snippets) across all your machines using your GitHub or Microsoft account.

**Benefits for Fluxibri:**
- ✅ **Single MCP Configuration** - Set it once, use everywhere
- ✅ **Automatic Sync** - Changes sync automatically in background
- ✅ **No Manual Copy-Paste** - Just sign in with GitHub
- ✅ **Cloud Backup** - Keep 20 versions of each setting
- ✅ **SOTA 2026** - Official VS Code feature

**What Syncs:**
- ✅ Settings (including MCP Gateway config)
- ✅ Keybindings
- ✅ User snippets
- ✅ User tasks
- ✅ Extensions
- ✅ UI State

**What Does NOT Sync:**
- ❌ Machine-specific settings (ports, local paths)
- ❌ Extension workspace data
- ❌ Passwords (encrypted in OS keychain)

---

## Quick Setup (5 Minutes)

### Step 1: Enable Settings Sync in VSCode

1. Open VSCode
2. Click **Accounts** icon (bottom-left corner) → Sign in
3. Choose: **Sign in with GitHub**
4. Browser opens → Authenticate with GitHub
5. Return to VSCode
6. A dialog appears: Choose **Merge** (keep your local settings)

### Step 2: Configure MCP Gateway URL

Since the MCP Gateway URL is **same across all machines** (it's internal to cluster), it will sync automatically. However, you may need to manually add it if you're setting up fresh.

**Option A: Manual (one time)**

```json
// ~/.config/Code/User/settings.json (Linux/Mac)
// %APPDATA%\Code\User\settings.json (Windows)
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri": {
          "url": "http://mcp-gateway.default.svc.cluster.local:8200"
        }
      }
    }
  },
  "fluxibri.mcp.gateway": "http://mcp-gateway.default.svc.cluster.local:8200"
}
```

**Option B: Automatic (using setup script)**

```bash
# From fluxibri_core repo
bash scripts/setup-vscode-mcp-sync.sh
```

This script sets up:
- Cline (Claude in VSCode)
- Cursor (OpenAI Codex)
- Continue.dev
- GitHub Copilot

### Step 3: Verify Sync

1. Check sync status: Accounts → "Settings Sync is On" → Show Settings Sync details
2. Should show synced machines, extensions, settings

---

## What Does Each Tool Sync?

### GitHub Copilot (Native VSCode)
- **Synced:** Extensions, settings, keybindings
- **Setup:** Built-in to VSCode, just enable Settings Sync
- **MCP URL:** In `settings.json` under `github.copilot.advanced.mcp.servers.fluxibri`

### Cline (Claude in VSCode)
- **Synced:** Extension installed via Settings Sync
- **Setup:** Auto-configured via `cline_mcp_settings.json`
- **MCP URL:** In `~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json`
- **Note:** Extension data lives in workspace, not synced (by design)

### Cursor (OpenAI Codex)
- **Synced:** Extension installed via Settings Sync
- **Setup:** Via `~/.cursor/config.json`
- **MCP URL:** In `~/.cursor/config.json` under `mcp.gateway_url`
- **Note:** Separate from VSCode, has own settings file

### Continue.dev
- **Synced:** Extension installed via Settings Sync
- **Setup:** Via `~/.continue/config.json`
- **MCP URL:** In `~/.continue/config.json` under `mcpServers[0].url`
- **Note:** Separate from VSCode, has own settings file

---

## Synchronization Workflow

### First Machine Setup

```
1. VSCode installed
2. Sign in with GitHub (Accounts button)
3. Choose "Merge" when prompted
4. Run: bash scripts/setup-vscode-mcp-sync.sh
5. Restart editors
6. Done! ✅
```

### Second Machine Setup

```
1. VSCode installed  
2. Sign in with GitHub (Accounts button)
3. Choose "Replace Local" to pull synced settings
4. Extensions auto-install from sync
5. Run: bash scripts/setup-vscode-mcp-sync.sh (for non-VSCode tools)
6. Restart editors
7. Done! ✅
```

### Making Changes

**Scenario: You change VSCode settings on Machine A**

```
Machine A:
  1. Edit settings.json (e.g., add extension)
  2. VSCode detects change
  3. Auto-syncs to GitHub cloud (5-30 seconds)

Machine B:
  1. Downloads synced settings automatically
  2. Installs extensions if needed
  3. You see: "Extensions installed from Settings Sync"
```

---

## Machine-Specific Settings (DO NOT SYNC)

Some settings are **machine-specific** and should NOT sync:

```json
{
  // ❌ DO NOT SYNC (machine-specific)
  "python.defaultInterpreterPath": "/usr/bin/python3",      // Path varies per machine
  "go.lintOnSave": "package",                                 // May vary
  "shellformat.path": "/usr/local/bin/shfmt",                // Path varies
  
  // ✅ SAFE TO SYNC (machine-agnostic)
  "editor.fontSize": 13,
  "editor.formatOnSave": true,
  "editor.wordWrap": "on",
  "github.copilot.advanced.mcp.servers.fluxibri": {...},   // MCP URLs same everywhere
  "[python]": { "editor.formatOnSave": true }
}
```

**To exclude settings from sync:**

1. Cmd+Shift+P → "Settings Sync: Configure"
2. Toggle off settings you don't want synced
3. Or add to `settingsSync.ignoredSettings`:

```json
{
  "settingsSync.ignoredSettings": [
    "python.defaultInterpreterPath",
    "shellformat.path"
  ]
}
```

---

## Troubleshooting

### Settings Sync Not Turning On

**Symptom:** Button shows "Sign in" but doesn't work

**Solutions:**

```bash
# Check VS Code version (needs 1.48+)
code --version

# Clear auth cache
# Linux/Mac:
rm -rf ~/.config/Code/globalState.json

# Windows:
Remove-Item $env:APPDATA\Code\globalState.json

# Restart VSCode and try again
```

### Extensions Not Installing

**Symptom:** Downloaded settings but extensions don't appear

**Solutions:**

```bash
# Extension download takes time (1-5 minutes)
# Watch Extensions view for progress

# Force manual install:
code --install-extension saoudrizwan.claude-dev  # For Cline
code --install-extension continue.continue       # For Continue.dev
```

### MCP Gateway URL Not Syncing

**Symptom:** Added to one machine, doesn't appear on another

**Solutions:**

1. **Verify sync is enabled:**
   - Accounts (bottom-left) → check "Settings Sync is On"

2. **Check ignored settings:**
   - Cmd+Shift+P → "Settings Sync: Configure"
   - Ensure MCP URLs are NOT in ignored list

3. **Manually re-add:**
   ```json
   {
     "github.copilot.advanced": {
       "mcp": {
         "servers": {
           "fluxibri": {
             "url": "http://mcp-gateway.default.svc.cluster.local:8200"
           }
         }
       }
     }
   }
   ```

4. **Force sync:**
   - Cmd+Shift+P → "Settings Sync: Turn off"
   - Cmd+Shift+P → "Settings Sync: Turn on"

### Conflict Between Machines

**Symptom:** Settings changed on 2 machines offline, conflict when sync resumes

**Resolution dialog options:**
- **Accept Local:** Your current machine wins
- **Accept Remote:** Cloud version wins
- **Show Conflicts:** Manually merge changes

**Best practice:** Don't edit settings on multiple offline machines simultaneously.

---

## Advanced: What's Synced vs What's Not

### VSCode Settings Sync Details

**Synced (Cloud):**
```
~/.config/Code/User/settings.json
~/.config/Code/User/keybindings.json
~/.config/Code/User/snippets/
~/.config/Code/User/globalState.json (UI state)
Installed extensions list
```

**NOT Synced (Local only):**
```
Workspace settings (.vscode/settings.json)
Extension workspace data
SSH keys, auth tokens
Local extension cache
Terminal history
```

### Cline (Claude Extension)

**Synced:** Extension installed, enabled/disabled state
**NOT Synced:** MCP server configs (see setup script)

**Location:** `~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/`

### Cursor (Separate App)

**Synced:** Nothing (separate from VSCode)
**Manual Sync:** Use setup script to update `~/.cursor/config.json`

### Continue.dev (Extension)

**Synced:** Extension installed, enabled/disabled state
**NOT Synced:** MCP server configs (see setup script)

---

## Security & Privacy

### What's Encrypted?

- ✅ All synced data encrypted in transit (HTTPS)
- ✅ Stored encrypted on Microsoft servers
- ✅ Passwords stored in OS keychain (never synced)
- ✅ GitHub token stored in OS keychain (never synced)

### What's Not Encrypted?

- ❌ File paths in settings (readable on server)
- ❌ Extension names (readable on server)
- ❌ Keybindings (readable on server)

**Recommendation:** Don't store secrets in `settings.json`. Use environment variables instead.

### Linux Keychain Setup (if needed)

```bash
# Install gnome-keyring
sudo apt install gnome-keyring

# Or configure kwallet (KDE):
code --password-store="kwallet5"

# Or use basic encryption (NOT recommended):
code --password-store="basic"
```

---

## Reverting Sync

### Turn Off Sync

```
Accounts (bottom-left) → "Settings Sync is On" → Turn off
```

Optionally:
- ☐ Keep local copy of synced data
- ☐ Clear cloud data

### Restore Previous Version

```
Cmd+Shift+P → "Settings Sync: Show Synced Data"
→ Backups section
→ Select previous version
→ Restore
```

Keeps last 20 versions of each resource for 30 days.

---

## Fluxibri-Specific Setup

### Pre-configured Script

We provide `scripts/setup-vscode-mcp-sync.sh` that:

1. Detects your OS (Linux, macOS, Windows)
2. Creates MCP config directories
3. Writes Cline, Cursor, Continue.dev configs
4. Backs up existing configs with `.backup` suffix
5. Shows summary of what was configured

**Usage:**
```bash
bash scripts/setup-vscode-mcp-sync.sh
```

### What It Does

```
Creates/Updates:
  • ~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json
  • ~/.cursor/config.json
  • ~/.continue/config.json
  
Backs up existing:
  • *.backup files with timestamp

MCP Gateway URL:
  • All tools configured to: http://mcp-gateway.default.svc.cluster.local:8200
```

---

## FAQ

**Q: What if I use multiple GitHub accounts?**  
A: Settings Sync tied to one GitHub account. To switch:
1. Turn off sync
2. Sign out (Accounts → Sign out)
3. Sign in with different account
4. Choose "Merge" or "Replace"

**Q: Can I sync across Stable and Insiders?**  
A: Yes, but can cause incompatibilities. Insiders > Stable in version, so if Insiders settings aren't understood by Stable, sync auto-disables on Stable.

**Q: Does it sync Devcontainer settings?**  
A: No, remote connections (SSH, devcontainer, WSL) don't sync extensions/settings. You need to configure them separately in the container.

**Q: Can I use an existing GitHub Gist instead?**  
A: No. VSCode Settings Sync uses Microsoft's servers, not GitHub Gists. The old "Settings Sync" extension used Gists but is now deprecated.

**Q: How do I exclude a single setting?**  
A: Cmd+Shift+P → "Settings Sync: Configure" → toggle off specific settings.

---

## Next Steps

1. **Enable Settings Sync** in VSCode (Accounts → GitHub sign-in)
2. **Run setup script:** `bash scripts/setup-vscode-mcp-sync.sh`
3. **Test MCP:** `curl http://mcp-gateway.default.svc.cluster.local:8200/health`
4. **Restart editors** (VSCode, Cursor, etc.)
5. **Verify on second machine** - same setup, settings sync automatically

---

## Further Reading

- [VSCode Settings Sync Docs](https://code.visualstudio.com/docs/editor/settings-sync)
- [MCP Gateway Integration Guide](./MCP_Gateway_Integration_Guide.md)
- [Fluxibri Architecture](../4_explanation/architecture/)
