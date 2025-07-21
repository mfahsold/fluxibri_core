---
title: Prompt Planner Integration
summary: Steps to tie multi-tier prompt sets into the orchestrator.
updated: 2027-09-23
---

*Our tiniest bird threads each tier together.*

The planner design outlines how a finite state machine walks through Draft, Critic and Refiner stages. This note focuses on the integration work so the orchestrator can execute those tiers automatically.

## 1. Load prompt sets

Store tier templates in YAML files under `configs/prompts/`. A small `LoadPromptSet` helper parses the file into a slice of `deepresearch.Tier` structs. Each entry specifies its role, template text and optional defaults like `temperature` or `max_tokens`.

## 2. Planner hook inside the orchestrator

Extend the gRPC server with a `runPromptSet` method. It loads the requested YAML, then calls `planner.Run(ctx, tiers)` with the user parameters. The method streams the final answer back to the client. For now tiers run sequentially; later revisions may support concurrent or pipelined strategies.

## 3. Configuration

Expose a `--prompt-set` flag in the CLI so users can select which YAML file to execute. Defaults live in `config.yaml` but can be overridden per request.

## Takeaway

Tying YAML-driven tiers into the orchestrator keeps the workflow flexible while minimising code changes. Future work can build upon this foundation for branching or self-check loops.
