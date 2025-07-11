---
title: "Use Case: SMB Automation Service"
summary: Automate support tasks and lead flow for small businesses.
updated: 2026-07-15
---

A nimble hummingbird hovers over a storefront, ready to handle each query with a flick of its wings. Fluxibri runs a local node that fields customer emails, qualifies leads and schedules meetings – all while keeping data on site.

## Workflow

1. Prepare a knowledge base with common questions and product details.
2. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
3. Connect the inbox and CRM via the API server.
4. Schedule heavy updates or retraining for quiet hours when solar output peaks.
5. Monitor feedback and iterate on prompt templates.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `SUPPORT_INBOX` | IMAP/SMTP credentials for email integration |
| `CRM_ENDPOINT` | URL of the lead or appointment system |
| `CTX_DOC_DIR` | Local directory with the knowledge base |

This scenario targets small and medium businesses that want a revenue‑generating AI service without relying on external clouds. Pairing the system with rooftop solar keeps running costs predictable.

## Success Metrics

- Tickets resolved per day
- Leads automatically qualified
- Portion of tasks run on solar power

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
