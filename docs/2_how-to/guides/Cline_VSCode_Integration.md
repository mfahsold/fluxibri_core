---
title: "# Prerequisites"
updated: 2026-01-09
---

A swift hummingbird darts between code blocks, eager to help with every
keystroke.

Roo Code---formerly Cline---offers an AI coding companion inside VS
Code. Fluxibri's CLI provides an OpenAI-compatible API server that works
locally. By combining both tools you can develop offline while retaining
a playful workflow.

# # Prerequisites

1.  Install the Roo Code extension from the VS Code Marketplace. See
    [docs.roocode.com](https://docs.roocode.com) for guidance.

2.  Start Fluxibri's API server:

    ``` bash
    go run ./cmd/fluxibri api server
    ```

    The server listens on `http://localhost:8100`.

# # Configure Roo Code

1.  Open the Roo Code sidebar and click the gear icon.
2.  Choose **Custom Provider** in the API list.
3.  Set **Base URL** to `http://localhost:8100`.
4.  Enter any text in **API Key** (Fluxibri currently skips validation).

Now Roo Code forwards prompts to your local worker.

# # Architecture

                      VS Code
                          |
              +-----------+-----------+
              |     Roo Code plugin   |
              +-----------+-----------+
                          |
              HTTP / CLI calls (prompt, tests)
                          v
               +----------+-----------+
               |  Fluxibri API server |
               +----------+-----------+
                          |
                    gRPC & Redis
                          v
                    Orchestrator
                          |
                        Workers

The extension either sends requests directly via HTTP or spawns the
`fluxibri` CLI to record test output. The API server hands jobs off to
the orchestrator which streams results from the appropriate worker.

# # Minimal Extension Stub

If you want a dedicated helper extension, start with this pseudo-code:

``` ts
import * as vscode from 'vscode';

export function activate(ctx: vscode.ExtensionContext) {
  const runPrompt = vscode.commands.registerCommand('fluxibri.ask', async () => {
    const text = await vscode.window.showInputBox({ prompt: 'Ask Fluxibri' });
    if (!text) { return; }
    const term = vscode.window.createTerminal('Fluxibri');
    term.sendText(`fluxibri prompt "${text}" --stream`);
    term.show();
  });
  ctx.subscriptions.push(runPrompt);
}
```

This stub spawns a terminal, runs the CLI and streams the response back
to VS Code.

# # Automatic Test Runs

Roo Code itself does not execute Go tests, but VS Code's built-in tasks
make it easy. The following extension snippet spawns `go test` whenever
you save a file and pipes the results into Fluxibri:

``` ts
export function activate(ctx: vscode.ExtensionContext) {
  const runPrompt = vscode.commands.registerCommand('fluxibri.ask', async () => {
    const text = await vscode.window.showInputBox({ prompt: 'Ask Fluxibri' });
    if (!text) { return; }
    const term = vscode.window.createTerminal('Fluxibri');
    term.sendText(`fluxibri prompt "${text}" --stream`);
    term.show();
  });

  const runTests = vscode.workspace.onDidSaveTextDocument(() => {
    const term = vscode.window.createTerminal('Fluxibri Tests');
    term.sendText('go test ./... | tee fluxi_test.log');
    term.sendText('fluxibri prompt "$(cat fluxi_test.log)"');
    term.show();
  });

  ctx.subscriptions.push(runPrompt, runTests);
}
```

The connector sends the test output back via `fluxibri prompt`, so
results appear in your chat history. \## gopls Configuration A nimble
flutter tunes gopls to our custom tags. Add the following snippet to
`.vscode/settings.json` so the language server includes files gated by
`//go:build llama`:

``` json
{
  "gopls": {
    "buildFlags": ["-tags=llama"]
  }
}
```

Then reload the window and IntelliSense will pick up every humming line.
\## Takeaway

Linking Roo Code with Fluxibri lets your hummingbird assistant respond
instantly from a local model.
