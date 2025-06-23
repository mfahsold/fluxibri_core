---
title: Business Onboarding (Deutsch)
summary: Kurzleitfaden für die ersten Schritte in Fluxibri.
updated: 2026-05-21
---

[English version](Business_Onboarding.md)

# Business Onboarding (DE)

Ein quirliger Kolibri führt dich durch die ersten Schritte.

## 1. GitHub-Account anlegen

- Besuche [github.com](https://github.com) und klicke **Sign up**.
- E-Mail, Passwort und Benutzernamen wählen, Code aus der Bestätigungs-Mail eingeben.
- Den kostenlosen **Free Plan** bestätigen.

## 2. Repository klonen

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
```

Alternativ lässt sich das ZIP über **Code → Download ZIP** laden.

## 3. VS Code installieren

- [Visual Studio Code herunterladen](https://code.visualstudio.com/download).
- Nach der Installation den Ordner `llm_local` öffnen (**Open Folder**).

## 4. Go und Python installieren

- [Go herunterladen](https://golang.org/dl/) und installieren, danach `go version` prüfen.
- Python ist optional, aber nützlich. Unter Windows beim Installer **Add Python to PATH** anhaken.

## 5. Dokumentenserver starten

```bash
# Index erstellen und Server starten
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
```
Bei fehlenden Modulen in `go.work` den Server mit `GOWORK=off` starten:

```bash
GOWORK=off go run ./cmd/internal_doc_server
```

Unter macOS/Linux können beide Schritte auch per

```bash
scripts/run_internal_doc_server.sh
```

ausgeführt werden. Anschließend [http://127.0.0.1:8090/](http://127.0.0.1:8090/) im Browser öffnen.

## 6. Erneuter Start

Nach einem Neustart genügt es, im Projektordner erneut den Dokumentenserver zu starten.

## Takeaway

Mit wenigen Befehlen hast du Zugriff auf alle Business- und Marketing-Dokumente. Halte diese Schritte griffbereit und stöbere los.
