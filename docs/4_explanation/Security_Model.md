---
title: "Security & Privacy Model"
summary: "Summary of the security model, RBAC, pod security policies, and GDPR compliance"
updated: 2026-01-09
---

# Security & Privacy Model

Key aspects:
- Pod Security Standards: `restricted` (PSP-like checks)
- Secrets management: Kubernetes secrets + rotation tooling
- Network Policies: Namespace isolation for tenants
- Audit logging: Loki + Promtail for infra audits

Compliance: Follow GDPR best practices and document data flows in `docs/6_business/`.
