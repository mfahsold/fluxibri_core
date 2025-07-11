---
title: Business Onboarding Step-by-Step
summary: Short walkthrough for your first moves in Fluxibri.
updated: 2025-07-09
---

[Main version](Business_Onboarding.md)

# Business Onboarding

A lively hummingbird guides you through the basics.

## 1. Create a GitHub account

- Visit [github.com](https://github.com) and click **Sign up**.
- Choose your email, password and username, then enter the verification code.
- Confirm the free **Plan**.

## 2. Clone the repository

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
```
Fehlt `./fluxibri`, liefert das [Onboarding Overview](README.md) die Build-Anleitung.

You can also download the ZIP via **Code → Download ZIP**.

## 3. Install VS Code

- [Download Visual Studio Code](https://code.visualstudio.com/download).
- After installation open the `llm_local` folder (**Open Folder**).

## 4. Install Go

- [Download Go](https://golang.org/dl/) and install it, then check with `go version`.
- Python is no longer required.

## 5. Start the documentation server

```bash
# Abhängigkeiten installieren und dann den Server starten
./fluxibri install --yes
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
```
When `go.work` references missing modules start the server with `GOWORK=off`:

```bash
GOWORK=off go run ./cmd/internal_doc_server
# Legacy-Skript: bash scripts/run_doc_server.sh
```

On macOS/Linux you can run both steps via

```bash
bash scripts/run_doc_server.sh
```

Then open [http://127.0.0.1:8090/](http://127.0.0.1:8090/) (or the printed port) in your browser.

## 6. Starting again

After a reboot simply rerun the documentation server in the project folder.

## Takeaway

A few commands give you access to all business and marketing docs. Keep these steps handy and start browsing.
