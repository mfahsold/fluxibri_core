# DOKUMENTATIONS-ORGANISATION UND ARCHIVIERUNG

# # Übersicht

Dieses Dokument beschreibt die systematische Organisation und
Konsolidierung aller Markdown-Dateien im Fluxibri Core Projekt. Die
Bereinigung erfolgte am 15. Oktober 2025 und reduzierte die Anzahl der
Root-Dateien von 15 auf 3 essentielle Dateien.

# # Aktuelle Root-Dateien (ESSENTIELL)

Nur diese 3 Dateien verbleiben im Projekt-Root:

  ----------------------------------------------------------------------------
  Datei            Zweck                        Warum im Root
  ---------------- ---------------------------- ------------------------------
  `README.md`      Hauptprojekt-Dokumentation   Erster Anlaufpunkt für
                                                Entwickler

  `CHANGELOG.md`   Konsolidierte                Zentrale Release-Informationen
                   Änderungshistorie            

  `AGENTS.md`      Projekt-Organisation         Wichtige
                                                Entwicklungsrichtlinien
  ----------------------------------------------------------------------------

# # Archivierte und Organisierte Dateien

# ## 1. CHANGELOG-Fragmentierung → Konsolidierung

**Ursprung:** 15 fragmentierte CHANGELOG-\*.md Dateien (185KB+)
**Ziel:** `docs/archive/changelogs/` **Grund:** Vermeidung von
Informationsfragmentierung und doppelter Pflege

**Archivierte Dateien:** - CHANGELOG_cli_orchestrator_resolution.md -
CHANGELOG_config_management_fix.md -
CHANGELOG_cpp_stdlib_linking_fix.md - CHANGELOG_docker_tagging_fix.md -
CHANGELOG_env_runtime_elimination.md -
CHANGELOG_latent_reasoner_quality_refactoring.md -
CHANGELOG_latent_reasoner_threshold_config.md -
CHANGELOG_monitoring.md - CHANGELOG_redis_retry.md -
CHANGELOG_stack_resilience.md - CHANGELOG_STOP_SEQUENCES.md -
CHANGELOG_timeout_configuration_fix.md -
CHANGELOG_tls_orchestrator_retriever_fix.md -
CHANGELOG_vulkan_openmp_complete_fix.md

# ## 2. Bugfix-Dokumentation → Technische Dokumentation

**Ursprung:** Root-Verzeichnis **Ziel:** `docs/technical/bugfixes/`
**Grund:** Bessere Auffindbarkeit und Kontextualisierung

**Verschobene Dateien:** - BUGFIX_docker_tag_mismatch.md -
BUGFIX_orchestrator_pkg_config.md

# ## 3. Implementation-Berichte → Technische Berichte

**Ursprung:** Root-Verzeichnis **Ziel:** `docs/technical/reports/`
**Grund:** Strukturierte Ablage von Implementierungsberichten

**Verschobene Dateien:** -
IMPLEMENTATION_SUMMARY_prompt_engineering.md -
IMPLEMENTATION_warp_duplicate_detection.md

# ## 4. Analyse-Dokumente → Technische Analyse

**Ursprung:** Root-Verzeichnis **Ziel:** `docs/technical/analysis/`
**Grund:** Zentrale Ablage für Systemanalysen

**Verschobene Dateien:** - ANALYSIS_error_propagation_and_backends.md -
INTEGRATION_TESTS_SUMMARY.md

# ## 5. Community-Standards → Community-Dokumentation

**Ursprung:** Root-Verzeichnis **Ziel:** `docs/community/` **Grund:**
Bessere Organisation von Community-Richtlinien

**Verschobene Dateien:** - CODE_OF_CONDUCT.md - CONTRIBUTING.md -
SECURITY.md - THIRD_PARTY_NOTICES.md

# ## 6. Temporäre/Arbeitsdateien → Archiv

**Ursprung:** Root-Verzeichnis **Ziel:** `docs/archive/temp/` **Grund:**
Temporäre Dateien gehören nicht ins Root

**Verschobene Dateien:** - FIX_SUMMARY.md - todo_task.md

# # Organisationsprinzipien

# ## 1. Root-Minimalismus

-   **Maximal 3 Dateien** im Root-Verzeichnis
-   Nur **essentielle, projektweite Dokumentation**
-   **Keine** temporären oder spezialisierten Dokumente

# ## 2. Semantische Verschachtelung

    docs/
    ├── technical/           # Technische Dokumentation
    │   ├── bugfixes/       # Bugfix-Berichte
    │   ├── reports/        # Implementierungsberichte
    │   ├── analysis/       # Systemanalysen
    │   └── guides/         # Anleitungen (bereits vorhanden)
    ├── community/          # Community-Standards
    ├── general/           # Allgemeine Projekt-Dokumentation
    └── archive/           # Archivierte Dokumente
        ├── changelogs/    # Fragmentierte CHANGELOGs
        └── temp/          # Temporäre Dateien

# ## 3. Konsolidierungsstrategie

-   **CHANGELOG:** Einzelne fragmentierte Dateien → Eine Hauptdatei
-   **Environment:** Mehrfache Varianten → 3 Standard-Dateien
-   **Dokumentation:** Dezentrale Ablage → Strukturierte Organisation

# # Pflegehinweise

# ## Monatliche Überprüfung

-   Überprüfung der Archive auf Relevanz
-   Konsolidierung neuer fragmentierter Dokumente
-   Aktualisierung dieser Organisationsanweisung

# ## Bei neuen Dokumenten

1.  **Prüfung:** Gehört die Datei wirklich ins Root?
2.  **Kategorisierung:** In welche Unterkategorie passt sie?
3.  **Platzierung:** An den entsprechenden Ort verschieben
4.  **Dokumentation:** Diese Anweisung aktualisieren

# ## Backup-Strategie

-   **Archive** werden bei Git-Commits automatisch gesichert
-   **Wichtige** historische Dokumente bleiben erhalten
-   **Temporäre** Dateien können bei Bedarf regeneriert werden

# # Geschätzte Verbesserungen

-   **📁 Dateianzahl:** 15 → 3 im Root (80% Reduktion)
-   **🔍 Auffindbarkeit:** Strukturierte vs. chaotische Ablage
-   **🛠️ Wartbarkeit:** Klare Zuständigkeiten und Orte
-   **📚 Übersichtlichkeit:** Semantische Organisation statt Alphabet

# # Nächste Schritte

1.  **Automatisierung:** Script für monatliche Bereinigung
2.  **Dokumentation:** Link-Update in README.md
3.  **Standards:** Etablierung als Projekt-Norm

------------------------------------------------------------------------

*Letzte Aktualisierung: 15. Oktober 2025* *Verantwortlich: Systematische
Projektbereinigung*
