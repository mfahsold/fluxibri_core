---
title: "User Roles & Personas"
summary: "Die 3 grundlegenden Userarten in Fluxibri: Admins, Devs und fachliche Enduser."
updated: 2026-08-30
---

# User Roles & Personas

Wir unterscheiden in Fluxibri drei grundlegende Zielgruppen (Userarten). Diese Unterscheidung durchzieht die UI-Konzeption, Anleitungen/Dokumentation und unsere operativen Prozesse.

## 1. Admins (Administratoren & Operations)
**Fokus:** Infrastruktur, Stabilität, Sicherheit und Ressourcen-Effizienz (K3s, Hardware, Energie).
- **Ziele:** Das System am Laufen halten, Updates einspielen, Cluster überwachen, Ressourcen-Budgets verwalten und Backups ausführen.
- **Tools/UI:**
  - `fluxibri` CLI (Commands für Hardware, Nodes, Energy).
  - Grafana Dashboards (Monitoring, Kepler Energy-Metrics).
  - Cluster State Docs & Kubernetes Configs (`deploy/k3s/`).
- **Anleitungen:** Operations-Handbücher, Notfall-Prozeduren (z.B. in `AGENTS.md` und `docs/2_how-to/ops/`).
- **Operativ:** Zugriff via SSH und `kubectl`, Monitoring Alerts.

## 2. Devs (Entwickler & AI-Agents)
**Fokus:** Entwicklung von Features, System-Architektur, Agent-Integrationen (MCP) und Custom Tools.
- **Ziele:** Code schreiben, neue MCP-Server integrieren, System-Architektur anpassen, LLM-Workloads optimieren.
- **Tools/UI:**
  - GitHub Copilot / Cline / Cursor.
  - Development Environments (VS Code).
  - Terminal automation (`make -C deploy/k3s deploy-core`, GitOps).
- **Anleitungen:** `DEVELOPER_QUICKSTART.md`, `AGENTS.md`, `CLAUDE.md`, `.github/copilot-instructions.md`.
- **Operativ:** Workflow über PRs, Commit-Regeln, lokale Deployments und Testing.

## 3. Fachliche Enduser (Endanwender)
**Fokus:** Nutzung der AI-Capabilities (Chat, RAG, File-Upload) zur Lösung von Geschäfts- und Fachproblemen.
- **Ziele:** Dokumente hochladen, Fragen stellen, Arbeitsabläufe optimieren, Insights generieren – ohne technisches Vorwissen.
- **Tools/UI:**
  - Open-WebUI (Web-Interface).
  - Chat-Interface für RAG-Queries.
  - Einfache File-Upload-Masken (z.B. für PDFs).
- **Anleitungen:** Einfache Tutorials (in `docs/1_tutorials/`), Nutzerhandbücher, Tooltips in der WebUI.
- **Operativ:** Login über das Web-Interface, Nutzung von vordefinierten Modellen und Prompts, klare Fehlermeldungen bei Überlast statt technischer Logs.

---

## Verankerungs-Strategie

Um diese Rollen im gesamten Projekt zu verankern, gelten ab sofort folgende Prinzipien:

### 1. UI & Interfaces
- **WebUI (Enduser):** Muss komplett ohne Kommandozeilenkenntnisse bedienbar sein. Technische Fehlermeldungen werden nutzerfreundlich übersetzt.
- **CLI & Dashboards (Admins):** Volle Transparenz, Fokus auf Metriken und operative Kontrollmöglichkeiten.
- **Agent-/IDE-Integration (Devs):** Schnelles Feedback, DRY-Prinzipien und standardisierte Code-Strukturen.

### 2. Anleitungen & Dokumentation
- Dokumentation folgt dem Diátaxis-Framework und wird nach Zielgruppen getrennt:
  - `docs/1_tutorials/` (primär Enduser / neue Devs)
  - `docs/2_how-to/` (Devs / Admins)
  - `docs/3_reference/` (Devs / Admins)
  - `docs/4_explanation/` (alle)
- Jedes Dokument sollte idealerweise angeben, für welche Zielgruppe es primär gedacht ist (im Frontmatter oder Einleitungssatz).

### 3. Operative Prozesse
- **Deployments:** Trennung zwischen "Core-Infrastructure" (Admins), "Custom Modules" (Devs) und "User Content" (Enduser).
- **Support-Level:** Feedback-Schleifen für Enduser via UI, Issue-Tracking für Devs, System-Alerts für Admins.
