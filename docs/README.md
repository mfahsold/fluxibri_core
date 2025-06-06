# Dokumentation

Dieses Verzeichnis dient als **Single Point of Truth** für die Projektdokumentation. Testbezogene Informationen liegen separat unter [tests](tests/README.md).
Im Code kann der Pfad über `Settings().DOCS_ROOT` abgerufen werden.

Diese Bibliothek bündelt alle weiterführenden Texte und Konzepte rund um **Fluxibri**. Die Dateien sind thematisch sortiert.

## Inhalt

### Business
- [Marketing-Ideen](business/MarketingIdeas.md)
- [Support- und Beratungspakete](business/Support.md)
- [Alpha Evolve Naming Plan](concepts/AlphaEvolveNamingPlan.md)

### Konzepte
- [Workshop-Konzept](concepts/WorkshopConcept.md)
- [Alpha Evolve Workshop](concepts/AlphaEvolveWorkshop.md)
- [Future Features](concepts/FutureFeatures.md)
- [Deployment-Überblick](concepts/DeploymentSetup.md)


### Guides
- [Testdokumentation](tests/README.md)
- [CLI Quickstart](guides/CLI_Quickstart.md)
- [Smoke-Tests](guides/SmokeTests.md)
- [LLM-freundliche Dokumentation](guides/LLM_Friendly_Docs.md)

### Archive
- [Roadmap-Archiv](archive/roadmap_archive.md)
- [Status-Archiv](archive/status_archive.md)
- [Projektstatus 2025-06-05](status/status_update_2025-06-05.md)

### Konfiguration

Auf dem **Raspberry Pi 5** hat sich `--threads 6` (oder
`WORKER_THREADS=6`) für den kleinen Worker als guter Kompromiss
zwischen Geschwindigkeit und Energieverbrauch erwiesen.
