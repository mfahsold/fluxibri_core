---
title: Software Requirements Specification
summary: High-level functional requirements for Fluxibri.
updated: 2026-10-07
---

# Software Requirements Specification

*A tiny hummingbird sketches what our system must achieve.*

This document summarises the essential capabilities Fluxibri provides to deliver local, energy-aware AI.

## Purpose

*A steady beat keeps the focus clear.*

Fluxibri aims to offer privacy-friendly language models that run efficiently on modest hardware. The SRS ensures every component aligns with that goal.

## System Overview

*Each wingbeat ties services together.*

Fluxibri consists of a CLI, orchestrator, retriever and workers. Users interact via the CLI or optional web interface while models stay on local storage. The energy manager regulates workload to keep power use predictable.

## Functional Requirements

*A brief flit across what must work.*

- Start and stop the stack through a single command.
- Queue prompts and stream token responses.
- Retrieve context snippets from a local Redis index.
- Support multiple workers with load balancing.
- Verify models and dependencies before startup.
- Allow offline use once models are cached.

## Constraints

*The hummingbird stays within safe winds.*

- Designed for Ubuntu 22.04 or newer.
- Runs on CPUs and small GPUs without mandatory cloud services.
- External network calls happen only during setup or updates.

**Takeaway:** Meeting these requirements keeps Fluxibri lightweight yet capable enough for daily language tasks.
