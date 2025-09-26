---
title: Business Onboarding Step-by-Step
summary: Short walkthrough for your first moves in Fluxibri.
updated: 2025-07-15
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
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```
`scripts/quickstart.sh` baut `fluxibri` automatisch. Siehe [die Quickstart-Notiz](../snippets/quickstart_commands.md#redis-password), falls ein Redis-Passwort gesetzt ist oder Redis manuell gestartet wird.
Sieh nur bei eigenen Builds ins [Onboarding Overview](README.md).

You can also download the ZIP via **Code → Download ZIP**.

## 3. Install VS Code

- [Download Visual Studio Code](https://code.visualstudio.com/download).
- After installation open the `fluxibri_core` folder (**Open Folder**).

## 4. Install Go

- [Download Go](https://golang.org/dl/) and install it, then check with `go version`.
- Python is no longer required.

## 5. Dokumentation aufrufen

```bash
./fluxibri install --yes
mkdocs serve
```

Dann öffne [http://127.0.0.1:8000/](http://127.0.0.1:8000/) im Browser.

## 6. Starting again

After a reboot simply run `mkdocs serve` again.

## Takeaway

A few commands give you access to all business and marketing docs. Keep these steps handy and start browsing.
