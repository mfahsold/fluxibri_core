---
title: GitHub & VS Code Setup
summary: How to create a GitHub account, install VS Code and fetch Fluxibri doc server dependencies.
updated: 2026-05-20
---

# GitHub & VS Code Setup

*A hummingbird flutters by, guiding new contributors through their first steps.*

## 1. Create a GitHub Account

1. Visit [github.com](https://github.com) and click **Sign up**.
2. Follow the prompts to enter your email and password.
3. Confirm the verification email and choose the **Free plan**.

## 2. Install VS Code

- **Windows**: Download the installer from [code.visualstudio.com](https://code.visualstudio.com/download) and run it.
- **macOS**: Drag the downloaded `.zip` to your Applications folder.
- **Linux**: Install via package manager, e.g. `sudo apt install code` on Ubuntu or use the Snap package.

Open the cloned `fluxibri_core` folder in VS Code and let it fetch the Go extensions.

## 3. Install Doc Server Dependencies

Install dependencies with the CLI:

```bash
./fluxibri install --yes
```
If the `fluxibri` binary is missing, `scripts/quickstart.sh` will build it automatically. See [the quickstart note](../snippets/quickstart_commands.md#redis-password) if Redis uses a password or you run the container manually.
Consult the [Onboarding Overview](README.md) only for custom builds or cross‑compiling.
MkDocs depends on Python, so `pipx` keeps those packages separate from the Go workflow. The old `scripts/setup_mkdocs.sh` helper still works when Go isn't built yet.

With these tools available you can preview the documentation using **MkDocs**:

```bash
mkdocs serve
```

## Takeaway

Once GitHub, VS Code and the dependencies are set up, the little hummingbird is ready to serve pages from `http://127.0.0.1:8090/`. Keep the server running while you explore the rest of the documentation.

