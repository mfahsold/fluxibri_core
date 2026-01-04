---
title: "VSCode Extension npx ENOENT Fix"
summary: "Fix 'spawn npx ENOENT' error for VSCode MCP server extensions"
updated: 2026-01-04
---

# VSCode Extension npx ENOENT Fix

## Problem

VSCode extensions that use MCP (Model Context Protocol) servers fail with:

```
Error: spawn npx ENOENT
    at ChildProcess._handle.onexit (node:internal/child_process:286:19)
    at onErrorNT (node:internal/child_process:484:16)
```

This occurs because:
1. Node.js/npx is installed via `nvm` (Node Version Manager)
2. nvm adds node to PATH in shell init files (`~/.bashrc`)
3. VSCode extension host process doesn't source shell init files
4. Extensions can't find `npx` command

## Root Cause

VSCode extension host runs in a non-interactive environment that doesn't load `~/.bashrc`. When extensions try to spawn `npx`, it's not in the PATH.

## Solutions

### Option 1: System-Wide Node Installation (Recommended)

Install Node.js system-wide so it's available to all processes:

```bash
# Remove nvm-managed node from PATH (optional cleanup)
# Keep nvm if you need multiple Node versions for development

# Install Node.js via apt (Debian/Ubuntu)
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt-get install -y nodejs

# Verify
which node  # Should be /usr/bin/node
which npx   # Should be /usr/bin/npx
```

### Option 2: Symlink to System Paths

Create symlinks so nvm-managed node is available system-wide:

```bash
# Symlink current nvm node to /usr/local/bin
sudo ln -sf ~/.nvm/versions/node/v24.12.0/bin/node /usr/local/bin/node
sudo ln -sf ~/.nvm/versions/node/v24.12.0/bin/npx /usr/local/bin/npx

# Verify
/usr/local/bin/node --version
/usr/local/bin/npx --version
```

**Important**: This breaks if you switch Node versions with nvm. Update symlinks after `nvm use <version>`.

### Option 3: VSCode Settings (Per-Extension)

Configure VSCode to use explicit paths for node/npx. This varies by extension.

For MCP extensions, edit `.vscode/settings.json`:

```json
{
  "mcp.servers": {
    "context7": {
      "command": "/home/codeai/.nvm/versions/node/v24.12.0/bin/npx",
      "args": ["-y", "@upstash/context7"]
    }
  }
}
```

### Option 4: Environment Variables (User Service)

Make PATH available to systemd user services (which VSCode extension host may use):

```bash
# Set default PATH for user services
systemctl --user set-environment PATH=$PATH

# Or persist in ~/.config/environment.d/node.conf
mkdir -p ~/.config/environment.d
echo "PATH=$HOME/.nvm/versions/node/v24.12.0/bin:$PATH" > ~/.config/environment.d/node.conf

# Reload systemd user daemon
systemctl --user daemon-reload
```

Then restart VSCode.

## Verification

After applying a fix:

1. **Restart VSCode** (full quit, not just reload window)
2. Open Output panel: `View → Output`
3. Select `Model Context Protocol` from dropdown
4. Look for successful MCP server initialization

If fixed, you should see:
```
[context7] MCP server started successfully
[context7] Connected to @upstash/context7
```

## Recommended Fix for Fluxibri

For the Fluxibri cluster, use **Option 2 (Symlink)** since:
- Multiple Node versions aren't required for MCP servers
- Keeps nvm available for development
- Works across VSCode, terminal, and system services
- No package manager conflicts with apt

```bash
# One-time setup
sudo ln -sf ~/.nvm/versions/node/v24.12.0/bin/node /usr/local/bin/node
sudo ln -sf ~/.nvm/versions/node/v24.12.0/bin/npx /usr/local/bin/npx
sudo ln -sf ~/.nvm/versions/node/v24.12.0/bin/npm /usr/local/bin/npm

# Restart VSCode
code --reuse-window
```

## Prevention

To avoid this in the future:

1. Install Node system-wide first (`apt install nodejs`)
2. Use nvm only when multiple Node versions are needed
3. Document which services depend on node/npx
4. Test VSCode extensions after Node version changes

## Related Issues

- [VSCode #103919](https://github.com/microsoft/vscode/issues/103919) - Extension host doesn't source shell rc files
- [nvm #1652](https://github.com/nvm-sh/nvm/issues/1652) - System integration challenges
- [Context7 MCP Extension](https://github.com/upstash/context7)

## See Also

- [Node.js Installation](https://nodejs.org/en/download/)
- [nvm Documentation](https://github.com/nvm-sh/nvm)
- [VSCode Extension Host](https://code.visualstudio.com/api/advanced-topics/extension-host)
