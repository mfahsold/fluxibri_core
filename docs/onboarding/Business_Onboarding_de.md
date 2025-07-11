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
# Abhängigkeiten installieren und dann die Vorschau starten
./fluxibri install --yes
bash scripts/run_doc_server.sh mkdocs
```
When `go.work` references missing modules prefix the command with `GOWORK=off`.

Then open [http://127.0.0.1:8000/](http://127.0.0.1:8000/) (or the printed port) in your browser.

## 6. Starting again

After a reboot simply rerun the documentation server in the project folder.

## Takeaway

A few commands give you access to all business and marketing docs. Keep these steps handy and start browsing.
