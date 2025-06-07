---
title: Zwei Routen
summary: Leichtgewichtige Q&A-Pipeline vs. LangChain-Agent für komplexe Aufgaben
updated: 2025-06-11
---

# Zweigleisiges Routing

Fluxibri kann Anfragen über zwei Pfade verarbeiten:

1. **Simple Q&A** – Standardweg für kurze Fragen. Die Funktion
   `orchestrator.core.generate_response` ruft dazu den Retriever
   (`llama_index_retriever.get_retriever`) auf und erstellt ein Prompt mit
   maximal `CTX_TOP_K` Snippets. Es gibt keinen persistenten
   Gesprächskontext.
2. **LangChain-Agent** – für mehrschrittige Tasks. Ein geplanter
   `AgentExecutor` nutzt Tools wie Shell-Commands oder Websuche und
   speichert den Verlauf in Redis. Dieser Pfad aktiviert typischerweise
   den großen Worker, sobald der Energie-Manager den Modus
   "performance" meldet.

Der aktuelle Code enthält nur die einfache Route, die optional mit
`--langchain` zusätzliche Reasoning-Schritte erlaubt. Ein vollwertiges
Agent-Subsystem ist in Backlog-Einträgen wie **CTX-14** skizziert.

## Energie-Aware Routing

Der [Energy Manager](EnergyManager.md) entscheidet, ob der stromsparende
Worker (Phi-3 Mini) ausreicht oder der leistungsfähigere Worker geweckt
werden darf. Index-Rebuilds finden nur statt, wenn `ctx_rebuild_allowed`
`True` ist. Im Performance-Modus aktualisiert der Memvid-Adapter den
MP4-Index automatisch (siehe **CTX-20**).

---
