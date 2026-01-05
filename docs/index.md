---
title: "Fluxibri Documentation Hub"
summary: "Official documentation for the Fluxibri project"
updated: 2025-12-19
---

# Fluxibri Documentation Hub

Welcome to the official documentation for **Fluxibri**, the distributed, energy-aware AI platform.

## 🚀 Getting Started

If you are new to Fluxibri, start here:

1.  **[Quickstart (TL;DR)](1_tutorials/quickstart_tldr.txt)**: Get up and running in minutes.
2.  **[Complete Setup Guide (Archived)](../archive/docs/complete_setup_guide_2025-12-19.md)**: Legacy v1 installation instructions.

## 📖 Browse by Type

| Section | Description |
| :--- | :--- |
| **[Tutorials](1_tutorials/)** | **Learn by doing**. Step-by-step lessons for beginners. |
| **[How-To Guides](2_how-to/)** | **Solve problems**. Recipes for specific tasks (Deploy, Configure, Monitor). |
| **[Reference](3_reference/)** | **Look it up**. APIs, CLI commands, and configuration specs. |
| **[Explanation](4_explanation/)** | **Understand why**. Architecture, design choices, and concepts. |

## 🎯 Popular Guides

### For Developers
- **[Developer Deployment Guide](2_how-to/deploy/Developer_Deployment_Guide.md)** - 📘 Complete workflow: build multi-arch images → deploy to K3s cluster (SOTA 2026)
- **[Distributed Multi-Arch Build Guide](2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md)** - 🔨 Setup buildkit cluster for native compilation (no emulation)
- **[Application Deployment Guide](2_how-to/deploy/Application_Deployment_Guide.md)** - Deploy apps with frontend access via Traefik Ingress

### For Operators
- **[Production Readiness Audit](5_development/PRODUCTION_READINESS_AUDIT.md)** - ✅ 92/100 CIS Kubernetes Benchmark compliance
- **[Security Hardening Guide](5_development/SECURITY_HARDENING_GUIDE.md)** - Production-ready security configuration
- **[Resource Management Audit](5_development/RESOURCE_MANAGEMENT_AUDIT.md)** - CPU/memory optimization strategies
- **[Hetzner Backup Integration](5_development/HETZNER_BACKUP_INTEGRATION.md)** - Backup to Hetzner Cloud (€5-7/month)

## 🤝 For Contributors & Partners

- **[Development](5_development/)**: Contributing guidelines, testing, and architecture plans.
- **[Business & Strategy](6_business/)**: PRD, use cases, and legal information.

## 📦 Archives

- **[Archive](7_archive/)**: Historical reports and deprecated docs.

## 🧭 Additional Navigation

- [CHANGELOG](../CHANGELOG.md)
- [AGENTS.md](../AGENTS.md) – contributor guidelines

Need something else? Use `rg <term> docs` in the repository or open an issue. Please mention `AGENTS.md` in PRs to confirm you followed the doc guidelines.
