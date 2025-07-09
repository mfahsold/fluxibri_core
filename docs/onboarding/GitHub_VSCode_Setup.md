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

Open the cloned `llm_local` folder in VS Code and let it fetch the Go extensions.

## 3. Install Doc Server Dependencies

The helper scripts install everything for you:

```bash
scripts/setup_mkdocs.sh      # installs MkDocs and the Material theme via pipx
scripts/setup_hugo.sh        # downloads Hugo
```
MkDocs depends on Python, so `pipx` keeps those packages separate from the Go workflow.

With these tools available you can start the local server via:

```bash
scripts/run_doc_server.sh mkdocs
```

If Go modules are missing, run:

```bash
GOWORK=off go run ./cmd/internal_doc_server
```

## Takeaway

Once GitHub, VS Code and the dependencies are set up, the little hummingbird is ready to serve pages from `http://127.0.0.1:8090/`. Keep the server running while you explore the rest of the documentation.

