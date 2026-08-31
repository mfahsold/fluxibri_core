---
title: "T14s Local Pi Core Implementation Plan"
summary: "TDD-Plan für den kanonischen nativen Fluxibri-Workstation-Stack, sicheren Pi-Betrieb und belegten Rückbau ersetzter lokaler Artefakte."
updated: 2026-08-31
status: in-progress
checkpoint: "2026-08-31 – Tasks 0–8 und 14 auf origin/main integriert; Task 5 Commit b84b9b99b (User-Service-Schicht, Process-Receipt-Vertrag, gehärtete D-Bus-Verifikation). systemd-analyze-Tempdatei-Bug behoben (23344ef6e). Task 9 Quellvertrag implementiert: install-deps und build-llama mit Fake-Command-Suite (8acef89f6), test-local-pi.sh build exit 0. make local-pi-preflight auf dem T14s X1E grün nach Installation von ninja-build. Der eigentliche Host-Build (llama.cpp Clone/Vulkan-Build) sowie Tasks 10–13 bleiben Operatorentscheidungen; runtime.lock.json verifiedAt weiterhin null."
---

# T14s Local Pi Core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Every behavior change follows superpowers:test-driven-development.

**Goal:** Einen reproduzierbaren, loopbackgebundenen lokalen Agent- und Inferenzpfad aus offiziellem Pi, aktuellem llama.cpp und Qwen3.8-27B auf dem Snapdragon-X1E-Laptop bereitstellen, ihn als kanonischen lokalen Fluxibri-Inferenzpfad dokumentieren und eindeutig tote oder ersetzte lokale Artefakte sicher zurückbauen.

**Architecture:** Fluxibri behält zwei Runtime-Familien: `Local` und `Cluster`. `Local` besitzt das native Workstation-Profil (`Pi -> llama.cpp Router -> Qwen3.8`) sowie einen optionalen Compose-App-/Integrationsadapter; `Cluster` bleibt K3s/LiteLLM. Pi und llama.cpp umgehen lokal LiteLLM und Docker. Ein idempotentes, konfigurationsgetriebenes Operationsskript erzeugt XDG-konformen Hostzustand aus versionierten Templates. Das vertrauenswürdige Profil nutzt Hostwerkzeuge; das Safe-Profil lädt ausschließlich die gepinnte Gondolin-Extension und fällt bei fehlender Isolation geschlossen aus.

**Tech Stack:** Bash 5, systemd user units, CMake/Ninja, llama.cpp CPU+Vulkan, Node.js >=23.6 (Host: 24.19), neueste durch einen Extension-Smoke bestandene Version von `@earendil-works/pi-coding-agent` (aktuell 0.84.2), `@earendil-works/gondolin` 0.12.0, Qwen3.8-27B UD-Q4_K_M GGUF, JSON/JQ, Docker Compose nur für optionale Apps, Markdown/Diátaxis.

---

## Fest gepinnte Ausgangsdaten

Diese Werte werden vor jedem Download nochmals gegen die jeweilige Primärquelle geprüft. Eine Abweichung aktualisiert zuerst Lockdatei, Prüftest und Dokumentation; sie darf nicht still über `latest` einfließen.

| Komponente | Pin |
|---|---|
| Pi selected npm | `@earendil-works/pi-coding-agent@0.84.2` (neueste Version mit bekannt funktionierenden Extension-Imports; durch lokalen Smoke erneut zu beweisen) |
| Pi selected integrity / gitHead | `sha512-l4E+B7hgXKWddRo8bC/eSue2aWZjEgJ9xIpf5p0Og+lq8a2TArCwJ0HCoCPCgaBP/tN4zbYH/wOwvx9pJpeLCA==` / `914cf1472e715297caa30db4b9535d534a9eb718` |
| Pi rejected candidate | `0.84.3`, solange der reproduzierbare Extension-Import-Smoke gemäß upstream Issue `earendil-works/pi#8620` fehlschlägt |
| Pi Git tag / Gondolin source | `v0.84.2` / `914cf1472e715297caa30db4b9535d534a9eb718` |
| Gondolin npm | `@earendil-works/gondolin@0.12.0` / `sha512-BXbvzQKb5QmxY5NtthRDONJTu7+IDKbzqWGrJyyNXMP7N681Tx0Q9TK8pK1ba8nUvYQTipNJyGZOsJfYiZll1A==` |
| Gondolin npm gitHead | `628369764fcd2c987b4b99e5159ec90d4febe53a` |
| Gondolin ARM64 guest | `alpine-base:0.2.0`, build `108a1836-bdf3-53f1-a4f1-7c65988152d1`, SHA-256 `153f4994409c250ef80ee5c8ca1be194591fe9adf2ece1c2846027cbc188bdfd` |
| Gondolin registry manifest | Commit `628369764fcd2c987b4b99e5159ec90d4febe53a`, SHA-256 `773fb07170789ebed362b0d9b5037e710750a294d6cdfd2d7476bf777afbd737` |
| llama.cpp baseline | `deae5ee133a3c4c56fbd46c17c8c2103af3bd643` (local upstream checkout; fast-forward only after the same verification) |
| Model ID | `unsloth/Qwen3.8-27B-GGUF:UD-Q4_K_M` |
| GGUF file | `Qwen3.8-27B-UD-Q4_K_M.gguf` |
| Hugging Face revision | `4ca720788d1e01f1bff70c033e0d0028fd02e502` |
| GGUF bytes | `16464440224` |
| GGUF SHA-256/LFS oid | `322e194ff79741c7baa497c240f677f54b201b0efab44ca8e50f122b39123482` |

## Änderungsgrenzen

- `rosts_services`/Configula bleibt unverändert.
- Kein produktives K3s-Manifest und keine laufende Clusterressource wird in diesem Plan gelöscht oder mutiert.
- `images/llama-cpp/build` ist eine vorhandene ungetrackte Benutzerdatei und wird weder verändert noch gestaged.
- Der alte Host-Harness `/home/codeai/pi-agent` bleibt bis nach erfolgreicher Neuabnahme verfügbar. Nur nach Nachweis wird sein Autostart deaktiviert; Dateien werden in diesem Plan nicht gelöscht.
- Compose-LiteLLM bleibt vorläufig als App-Kompatibilitätsschicht, bis UI- und Cognee-Smokes gegen einen sicheren Hostadapter bestehen. Der kaputte Compose-llama-box-Pfad wird als Legacy gekennzeichnet, aber nicht vorzeitig aus einer noch referenzierenden Appkette gerissen.

## Exakte Pfad- und Prozessableitungen

Das Operationsskript leitet alle Laufzeitpfade deterministisch ab:

```text
CONFIG_FILE=${XDG_CONFIG_HOME:-$HOME/.config}/fluxibri/pi-agent.env
RUNTIME_ENV_FILE=${XDG_CONFIG_HOME:-$HOME/.config}/fluxibri/pi-agent-runtime.env
DATA_ROOT=${XDG_DATA_HOME:-$HOME/.local/share}/fluxibri/pi
CACHE_ROOT=${XDG_CACHE_HOME:-$HOME/.cache}/fluxibri/pi
STATE_ROOT=${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri/pi
BASELINE_ROOT=${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri/local-pi-baselines/088f418ee340a41bd9298902de9af458ae8cac40
BASELINE_ANCHOR=${BASELINE_ROOT}.manifest.sha256
LLAMA_SRC=${CACHE_ROOT}/sources/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643
BUILD_DIR=${CACHE_ROOT}/build/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643-vulkan
LLAMA_INSTALL=${DATA_ROOT}/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643
LLAMA_SERVER=${LLAMA_INSTALL}/bin/llama-server
MODELS_DIR=${DATA_ROOT}/models/llama.cpp
LLAMA_CACHE=${CACHE_ROOT}/llama.cpp/model-cache
PI_PREFIX=${DATA_ROOT}/pi/0.84.2
PI_BIN=${PI_PREFIX}/bin/pi
USER_BIN=${HOME}/.local/bin
LLAMA_LAUNCHER=${USER_BIN}/fluxibri-local-llama
PI_LOCAL_LAUNCHER=${USER_BIN}/pi-local
PI_SAFE_LAUNCHER=${USER_BIN}/pi-safe
LOCAL_AGENT_DIR=${HOME}/.pi/agent
LOCAL_SETTINGS=${LOCAL_AGENT_DIR}/settings.json
LOCAL_MODELS=${LOCAL_AGENT_DIR}/models.json
LOCAL_PROMPT=${LOCAL_AGENT_DIR}/APPEND_SYSTEM.md
SAFE_AGENT_DIR=${DATA_ROOT}/safe-agent
SAFE_SETTINGS=${SAFE_AGENT_DIR}/settings.json
SAFE_MODELS=${SAFE_AGENT_DIR}/models.json
GONDOLIN_ROOT=${DATA_ROOT}/gondolin
GONDOLIN_RELEASES=${GONDOLIN_ROOT}/releases
GONDOLIN_CURRENT=${GONDOLIN_ROOT}/current
GONDOLIN_ENTRYPOINT=${GONDOLIN_CURRENT}/index.ts
SAFE_ACTIVATION_RECEIPTS=${STATE_ROOT}/safe/activation-receipts
USER_UNIT=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/fluxibri-local-llama.service
LLAMA_BASE_URL=http://127.0.0.1:8080
```

Bei `install` werden `DATA_ROOT`, `CACHE_ROOT` und `STATE_ROOT` nach Prüfung aller vorhandenen Pfadkomponenten einmal kanonisch als absolute, symlinkfreie Pfade aufgelöst. Die sanitierte Runtime-Env bindet genau diese Bytes als `FLUXIBRI_LOCAL_DATA_ROOT`, `FLUXIBRI_LOCAL_CACHE_ROOT` und `FLUXIBRI_LOCAL_STATE_ROOT`. Launcher und Unit leiten sie im User-Manager weder aus `HOME` noch aus `XDG_*` neu ab.

`FLUXIBRI_LOCAL_LLAMA_HOST=127.0.0.1` und `FLUXIBRI_LOCAL_LLAMA_PORT=8080` sind harte Phase-A-Invarianten; jeder abweichende Wert wird vor einem Prozessstart verworfen. `FLUXIBRI_LOCAL_BUILD_JOBS=12`, `FLUXIBRI_LOCAL_DEVICE=none`, `FLUXIBRI_LOCAL_GPU_LAYERS=0`, `FLUXIBRI_LOCAL_BATCH_SIZE=2048` und `FLUXIBRI_LOCAL_UBATCH_SIZE=512` sind explizite Stable-Defaults. CPU ist die aktive Referenz; Vulkanwerte werden erst nach dem Sweep in die Hostkonfiguration geschrieben. Stable und Extended liegen typisiert in `config/local/pi-agent-profiles.json`; Phase A akzeptiert ausschließlich Stable mit 16.384 Tokens. Extended bleibt `enabled: false` und ist bis zu einer separaten, atomaren, profilbezogenen Renderung und Verifikation des `models.json`-Katalogs außerhalb dieser Iteration deferred.

## Commit- und Indexprotokoll

Vor jedem Commit werden ausschließlich die im Task genannten Pfade mit exakten Pathspecs gestaged, `git diff --cached --name-only` auf fremde Dateien geprüft, `images/llama-cpp/build` explizit ausgeschlossen, `git diff --cached --check` ausgeführt und die Pre-commit-Hooks auf genau diesen Pfaden gestartet. Zusätzlich werden die neun in Task 0 erfassten Pflichtgates erneut ausgeführt: Ein grünes Baselinegate muss grün bleiben; ein zuvor rotes Gate muss entweder grün werden oder `scripts/checks/compare-local-pi-baseline.sh "${BASELINE_ROOT}" NAME -- COMMAND...` ohne neuen normalisierten Fehlerfingerprint bestehen. Der Comparator validiert vor jedem Lauf Starting-SHA, internes Manifest, externen Anchor, Eigentümer und Versiegelungsmodi. Exitcodes und aktuelle Logs werden am Commit vermerkt. Breite Befehle wie `git add -A`, `git add .` oder ein Verzeichnis-Pathspec sind verboten. Automatische Hook-Fixes werden erneut mit denselben exakten Dateipfaden gestaged.

## Task 0: Unveränderliche Repository-Baseline vor der ersten Implementierungsänderung erfassen

**Files:**
- Generate outside Git: `${BASELINE_ROOT}/starting-sha`
- Generate outside Git: `${BASELINE_ROOT}/{make-validate,make-diff,make-precommit,k3s-validate,k3s-diff,gdpr,mkdocs,go-local,compose-config}.{command,exit,log,sha256}`
- Generate outside Git: `${BASELINE_ROOT}/manifest.sha256`
- Generate outside Git: `${BASELINE_ANCHOR}`

**Step 1: Assert the isolated worktree starts clean**

Run: `git status --porcelain=v1`

Expected: keine Ausgabe. Die Benutzerdatei `images/llama-cpp/build` befindet sich nur im ursprünglichen Checkout und nicht im isolierten Worktree.

**Step 2: Capture exact commands, exit codes, raw logs and hashes**

Historischer Ausführungshinweis: Die erste Erfassung lag flüchtig unter `/tmp/fluxibri-local-pi-baseline` und wurde später gelöscht. Sie wird nicht als weiterhin vorhandenes Original dargestellt. Der dauerhafte Beleg wurde deterministisch aus einem sauberen Checkout des unveränderlichen Startcommits `088f418ee340a41bd9298902de9af458ae8cac40` mit denselben neun Befehlen rekonstruiert und als rekonstruierte Baseline gekennzeichnet.

Eine Bash mit `set -euo pipefail` erzeugt zunächst einen privaten Stagingbaum neben `${BASELINE_ROOT}`. Existieren `${BASELINE_ROOT}` oder `${BASELINE_ANCHOR}` bereits, werden sie ausschließlich validiert und niemals ersetzt. Eine `capture_gate NAME COMMAND...`-Funktion speichert die mit `%q` serialisierte Commandline, Exitcode, vollständiges `stdout+stderr` und `sha256sum` des Logs. Jeder Prozess erhält `timeout --foreground 300s`. Nach der Erfassung enthält `manifest.sha256` den kanonisch sortierten Digest jedes Belegs; `${BASELINE_ANCHOR}` bindet außerhalb des Baselinebaums dessen Manifestdigest und Startcommit. Der vollständige Baum wird create-exclusive publiziert. Der Baseline-Elternpfad gehört explizit dem aufrufenden Benutzer und bleibt `0700`; `${BASELINE_ROOT}` sowie jedes darin angelegte Verzeichnis einschließlich `mkdocs-site` sind benutzereigen und danach `0555`. Alle Evidenzdateien, Starting-SHA, internes Manifest und externer Anchor sind benutzereigen und `0444`.

Exakt diese Gates werden erfasst:

```text
make-validate              make validate
make-diff                  make diff
make-precommit             make precommit
k3s-validate               make -C deploy/k3s validate
k3s-diff                   make -C deploy/k3s diff
gdpr                       bash scripts/ops/audit_gdpr.sh
mkdocs                     mkdocs build --strict --site-dir ${BASELINE_ROOT}/mkdocs-site
go-local                   go test ./pkg/envcompose ./cmd/fluxibri/commands/...
compose-config             docker compose -f deploy/compose/docker-compose.yml config --quiet
```

Expected: der rekonstruierte, create-exclusive Snapshot bleibt dauerhaft außerhalb Git. Nicht-grüne bekannte Baselines werden mit ihrem wirklichen Exitcode festgehalten, nie in Erfolg umgedeutet. Ein anderer Eigentümer, Modus, Startcommit, Manifest- oder Anchordigest macht den Beleg unbrauchbar und wird nicht automatisch repariert.

**Step 3: Record known observations without weakening comparison**

Zum Ausgangsstand werden voraussichtlich fehlende Root-Make-Ziele `validate`/`diff`, Performance-Registrydrift, bestehende Kustomize-/Helmfehler und ein nicht erreichbarer Cluster im GDPR-Audit sichtbar. Das sind Beobachtungen, keine Allowlist: Task 1s Comparator akzeptiert später nur Exit 0 oder eine Teilmenge derselben normalisierten Fehlerfingerprints bei identischer Commandline.

## Task 1: Baseline und Rückbauinventar als ausführbaren Vertrag festhalten

**Files:**
- Create: `docs/3_reference/Local_Runtime_Consolidation_Inventory.md`
- Create: `scripts/checks/check-local-runtime-consolidation.sh`
- Create: `scripts/checks/compare-local-pi-baseline.sh`
- Test: `tests/ops/test-local-runtime-consolidation.sh`
- Test: `tests/ops/test-local-pi-baseline.sh`

**Step 1: Write the failing test**

Der Test erstellt eine temporäre Kopie der relevanten Compose-Dateien und prüft:

```bash
assert_not_referenced "deploy/compose/entrypoint-openwebui.sh"
assert_not_referenced "deploy/compose/init-models.py"
assert_compose_has_no_volume "n8n-data"
assert_compose_port_binding "llama-box" "127.0.0.1:18080:8080"
assert_file_contains "docs/3_reference/Local_Runtime_Consolidation_Inventory.md" "replacement: native-workstation"
assert_file_contains "docs/3_reference/Local_Runtime_Consolidation_Inventory.md" "cluster-action: none"
```

Ein zweiter Test erzeugt Fixture-Baselines und beweist für `compare-local-pi-baseline.sh`: identischer Fehler besteht, weggefallener Fehler besteht, neue Fehlerzeile scheitert, geänderte Commandline scheitert, ursprünglich grünes Gate muss grün bleiben und fehlendes/anders gehashtes Starting-SHA, Manifest, externer Anchor, falscher Eigentümer oder abweichende `0444`-/`0555`-Modi scheitern.

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-runtime-consolidation.sh && bash tests/ops/test-local-pi-baseline.sh`

Expected: FAIL, weil Checkskript, Inventar und Comparator fehlen und `n8n-data` noch deklariert ist. Beide Tests werden anschließend einzeln ausgeführt, damit für beide das erwartete RED protokolliert ist.

**Step 3: Implement the minimum contract**

`check-local-runtime-consolidation.sh` muss ohne Clusterzugriff rein aus dem Repository prüfen:

```bash
rg -n 'entrypoint-openwebui|init-models' deploy/compose/docker-compose.yml deploy/compose/*.yml
docker compose -f deploy/compose/docker-compose.yml config --volumes
docker compose -f deploy/compose/docker-compose.yml config --services
docker compose -f deploy/compose/docker-compose.yml config --profiles
```

Das Inventar enthält für jeden Kandidaten `status`, `evidence`, `replacement`, `rollback`, `verification` und `cluster-action`. Belegte Entscheidungen:

- remove now: `deploy/compose/entrypoint-openwebui.sh`, `deploy/compose/init-models.py`, ungenutztes `n8n-data`-Volume;
- archive now: `docs/5_development/Development_Environment_Setup.md` nach Linkprüfung;
- retain/mark compatibility: Compose `llama-box` und `litellm-config.yaml` bis App-Smokes migriert sind;
- retain: K3s llama-box, Multiarch-Dockerfiles, `deploy/config/backends.yaml`;
- defer separate cleanup: `deploy/configs/backends.yaml`, `deploy/config/backends.yaml.example`, widersprüchliche `llama_env.sh`-Pfade und Watchdog nach Hostzustandsprüfung;
- never touch in this task: untracked `images/llama-cpp/build`.

Der Comparator entfernt ausschließlich ANSI-Sequenzen sowie exakt definierte volatile Tokens (ISO-8601-Zeitstempel, `duration=[0-9]+(?:ms|s|m)`, temporäre `/tmp/`-Pfade bis zum nächsten Leerzeichen und Kubernetes-Request-IDs), extrahiert danach sortiert-eindeutig nur Zeilen mit `error|failed|fatal|timed out|no rule to make target`, und verlangt, dass die aktuelle Fehlermenge eine Teilmenge der Baseline ist. Er vergleicht außerdem gespeicherte Commandline und Ausgangs-SHA; beliebige neue Fehler oder ein anderer Befehl brechen ab.

**Step 4: Verify GREEN**

Run: `bash tests/ops/test-local-runtime-consolidation.sh && bash tests/ops/test-local-pi-baseline.sh`

Expected: PASS in der Testfixture; der echte Repositorycheck darf vor Task 6 weiterhin konkrete, dokumentierte Pending-Kandidaten melden.

**Step 5: Commit**

```bash
git add docs/3_reference/Local_Runtime_Consolidation_Inventory.md scripts/checks/check-local-runtime-consolidation.sh scripts/checks/compare-local-pi-baseline.sh tests/ops/test-local-runtime-consolidation.sh tests/ops/test-local-pi-baseline.sh
git commit -m "test: define local runtime consolidation contract"
```

## Task 2: Gepinnten Runtime-Lock und konfigurationsgetriebenen Assetvertrag anlegen

**Files:**
- Create: `integrations/pi/runtime.lock.json`
- Create: `config/local/pi-agent.env.example`
- Create: `config/local/pi-agent-profiles.json`
- Create: `integrations/pi/settings/local.json`
- Create: `integrations/pi/settings/safe.json`
- Create: `integrations/pi/APPEND_SYSTEM.md`
- Create: `integrations/pi/README.md`
- Create: `scripts/checks/check-local-pi-assets.sh`
- Test: `tests/ops/test-local-pi-assets.sh`

**Step 1: Write the failing asset test**

Der Test fordert unter anderem:

```bash
jq -e '.schemaVersion == 1' integrations/pi/runtime.lock.json
jq -e '.pi.selected.version == "0.84.2" and .model.bytes == 16464440224' integrations/pi/runtime.lock.json
jq -e '.pi.rejectedCandidates[0].version == "0.84.3"' integrations/pi/runtime.lock.json
jq -e '.model.sha256 == "322e194ff79741c7baa497c240f677f54b201b0efab44ca8e50f122b39123482"' integrations/pi/runtime.lock.json
jq -e '.defaultProjectTrust == "ask"' integrations/pi/settings/local.json
jq -e '.defaultProjectTrust == "never" and ((.packages // []) | length == 0)' integrations/pi/settings/safe.json
```

Zusätzlich müssen alle in Launchern konsumierten Environmentkeys genau einmal im Beispiel vorkommen, unbekannte Keys einen Fehler liefern und Secrets/absolute Homepfade fehlen.

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-pi-assets.sh`

Expected: FAIL, alle Zielartefakte fehlen.

**Step 3: Add the lock and configuration**

`runtime.lock.json` speichert ausgewählte und abgelehnte Pi-Kandidaten samt Smokeergebnis, package/name/version/integrity/gitHead, Pi-Tag/Commit/Gondolin-Unterpfad, llama.cpp Repo/Commit, Modellrepo/Revision/Datei/Bytes/SHA-256/Lizenz und `verifiedAt`.

`pi-agent.env.example` enthält exakt folgende Stable-Werte:

```bash
FLUXIBRI_LOCAL_PI_PROFILE=stable
FLUXIBRI_LOCAL_LLAMA_HOST=127.0.0.1
FLUXIBRI_LOCAL_LLAMA_PORT=8080
FLUXIBRI_LOCAL_CONTEXT_SIZE=16384
FLUXIBRI_LOCAL_CONTEXT_RESERVE=4096
FLUXIBRI_LOCAL_CONTEXT_KEEP=8192
FLUXIBRI_LOCAL_THREADS=10
FLUXIBRI_LOCAL_BUILD_JOBS=12
FLUXIBRI_LOCAL_PARALLEL=1
FLUXIBRI_LOCAL_DEVICE=none
FLUXIBRI_LOCAL_GPU_LAYERS=0
FLUXIBRI_LOCAL_FLASH_ATTN=off
FLUXIBRI_LOCAL_K_CACHE=f16
FLUXIBRI_LOCAL_V_CACHE=f16
FLUXIBRI_LOCAL_BATCH_SIZE=2048
FLUXIBRI_LOCAL_UBATCH_SIZE=512
FLUXIBRI_LOCAL_MODEL_SOURCE_ID=unsloth/Qwen3.8-27B-GGUF:UD-Q4_K_M
FLUXIBRI_LOCAL_MODEL_ID=Qwen3.8-27B-UD-Q4_K_M
FLUXIBRI_LOCAL_MODEL_FILE=Qwen3.8-27B-UD-Q4_K_M.gguf
FLUXIBRI_LOCAL_MIN_MEM_AVAILABLE_MIB=1536
FLUXIBRI_LOCAL_MAX_SWAP_GROWTH_MIB=512
```

XDG-Pfade werden im Skript aus `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME` und `HOME` abgeleitet und nicht in dieser Datei fest verdrahtet.

Die Pi-Settings halten nur Upstream-Felder. Das lokale Profil setzt `defaultProvider: "llama.cpp"`, `defaultModel: "Qwen3.8-27B-UD-Q4_K_M"`, alle sieben `defaultTools`, Trust `ask`, `enableInstallTelemetry: false`, Provider-Retries `0` und Compaction 4096/8192. Das Safe-Profil setzt dieselben Provider-/Modell-/Toolwerte, Trust `never`, keine Packages/Extensions/Themes/Skills und dieselben Compactionwerte. Beide Launcher exportieren `LLAMA_BASE_URL=http://127.0.0.1:8080`, `PI_OFFLINE=1` und `PI_TELEMETRY=0`. Task 4 ergänzt die statische, versionierte `models.json`-Quelle; Task 5 verwaltet ihre beiden Hostkopien als eine transaktionale Gruppe. So hängt Pis nativer llama.cpp-Provider beim allerersten Offline-Start nicht von einem zuvor online persistierten dynamischen Katalog ab; `/props` bleibt der Laufzeitbeweis für die tatsächlich geladene Kontextgröße.

**Step 4: Implement the static validator**

`check-local-pi-assets.sh` prüft JSON, Lock/Env-Konsistenz, 16K-Compactioninvarianten, den exakt einzigen Host/Port `127.0.0.1:8080`, `parallel=1`, `V cache=f16`, keine `latest`-Pins, keine Lifecycle-Skripte und die Safe-Allowlist.

**Step 5: Verify GREEN**

Run: `bash tests/ops/test-local-pi-assets.sh && bash scripts/checks/check-local-pi-assets.sh`

Expected: PASS.

**Step 6: Commit**

```bash
git add config/local/pi-agent.env.example config/local/pi-agent-profiles.json integrations/pi/runtime.lock.json integrations/pi/settings/local.json integrations/pi/settings/safe.json integrations/pi/APPEND_SYSTEM.md integrations/pi/README.md scripts/checks/check-local-pi-assets.sh tests/ops/test-local-pi-assets.sh
git commit -m "feat: pin local Pi runtime assets"
```

## Task 3: Operationsskript test-first aufbauen

**Files:**
- Create: `scripts/ops/local-pi.sh`
- Test: `tests/ops/test-local-pi.sh`

**Step 1: Write failing config and command tests**

Mit temporärem `HOME` und Fake-`PATH` werden zunächst diese beobachtbaren Verträge getestet:

```text
local-pi.sh help                         -> listet alle Subcommands, exit 0
local-pi.sh preflight                    -> read-only, konkrete Missing-Tools, kein sudo
local-pi.sh install --dry-run            -> zeigt Zielpfade, schreibt nichts
local-pi.sh install                      -> atomare Managed-Dateien, idempotent
local-pi.sh start                        -> systemctl --user start fluxibri-local-llama
local-pi.sh stop                         -> systemctl --user stop, idempotent
local-pi.sh status --json                -> valides JSON mit router/model/pi/safe/legacy
local-pi.sh inventory-legacy             -> erzeugt einmalig valides Snapshot-JSON, zweiter Lauf ändert keinen Byte
local-pi.sh rollback --dry-run           -> benötigt vorhandenes valides Inventar, zeigt Managed-/Origin- und Legacy-Evidenz, schreibt nichts
unbekannte Variable / ungültige Zahl     -> exit 2 vor Mutation
```

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-pi.sh`

Expected: FAIL, `scripts/ops/local-pi.sh` fehlt.

**Step 3: Implement only config/loading/preflight/install shell**

Das Skript startet mit:

```bash
#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd -- "${SCRIPT_DIR}/../.." && pwd -P)"
CONFIG_HOME="${XDG_CONFIG_HOME:-${HOME}/.config}"
DATA_HOME="${XDG_DATA_HOME:-${HOME}/.local/share}"
CACHE_HOME="${XDG_CACHE_HOME:-${HOME}/.cache}"
STATE_HOME="${XDG_STATE_HOME:-${HOME}/.local/state}"
```

Öffentliche Subcommands: `preflight`, `inventory-legacy`, `resolve-lock`, `install-deps`, `build-llama`, `download-model`, `install`, `start`, `stop`, `status`, `benchmark`, `test`, `retire-legacy`, `rollback`. Task 12 ergänzt `install-safe` und `activate-safe`. Die bereits implementierten Dry-runs sind befehlsspezifisch: `install`, `start`, `stop`, `inventory-legacy` und `rollback` bleiben dabei read-only. `inventory-legacy` ohne Flag erzeugt die einzige private Inventarevidenz; `rollback --dry-run` verlangt sie vorher und erzeugt sie nicht selbst. Weitere mutierende Befehle erhalten erst bei ihrer Implementierung eine explizite Dry-run-/Apply-Semantik; nur `install-deps --apply` darf Root über `sudo apt-get` verlangen.

`inventory-legacy` erfasst systemd-User-Units, User-Crontab und Desktop-Autostart mit Schema 2 `{schemaVersion,capturedAt,host,entries:[{type,id,source,launchCommand,enabled,active,contentPath,contentSha256}]}`. Die vollständige Ausgabe von `systemctl --user cat` einschließlich Basis-Unit und Drop-ins wird unmittelbar vor und nach der maßgeblichen effektiven `ExecStart`-Abfrage aufgenommen und muss bytegleich bleiben; auch die vorgelagerte effektive Probe muss dieselbe eindeutig aufgelöste Kommandozeile liefern. Diese muss exakt als `launchCommand` aus dem versiegelten Snapshot auflösbar sein. Desktop-`Exec` und Crontab-`@reboot` werden entsprechend an einen stabilen, inhaltsadressierten Snapshot gebunden. Alle `contentPath`-Sidecars und `${STATE_ROOT}/legacy-autostart.json` werden Create-exclusive publiziert; ein vorhandenes Inventar wird vollständig gegen Host, exaktes Schema, Sidecar-Hash und Kommando-/Enablement-Bindung validiert und niemals umgeschrieben. `retire-legacy` kennt keine geratenen Unitnamen: Es darf ausschließlich einen inventarisierten, aktuell noch byteidentischen Eintrag deaktivieren. Dateien unter `/home/codeai/pi-agent` werden nie gelöscht. Für den aktuellen Task-5-Stand stoppt oder deaktiviert `rollback --apply` keinen User-Service, restauriert keine Managed Assets und reaktiviert keinen Legacy-Autostart. Es entfernt ausschließlich unveränderte, nachweislich von Fluxibri angelegte Enable-Links. Eine spätere Retirement- oder Safe-Release-Rückkehr braucht ihren eigenen belegten Vertrag; sie darf nie aus internen Releasedateien eine Operatorquittung ableiten.

Jedes Managed Target wird unter einem zielbezogenen `flock` serialisiert; nach dem Öffnen werden Lockpfad und Dateideskriptor erneut auf dieselbe Inode-Identität gebunden. Quell- und Zielstand werden vor der Publikation über stabile Identitäts-, Modus-, Hash- und `cmp`-Prüfungen gebunden. Noch vor der ersten Target-Publikation versiegelt ein Create-exclusive Origin-Intent den Zustand `installer-created` oder `preexisting`; bei vorbestehenden Targets wird selbst bei bereits byteidentischem Inhalt ein inhalts- und modusgebundenes Backup samt Metadaten erhalten. Der finale Ownership-Ledger verwendet Schema 2 mit unveränderlicher Origin-Provenienz, wird beim ersten Mal Create-exclusive publiziert und bei Updates nur per atomarem Exchange-CAS ersetzt; konkurrierend verdrängte Bytes werden geprüft, wiederhergestellt oder für eine konkrete Recovery erhalten. Ein Wiederanlauf nach Abbruch akzeptiert nur den versiegelten Ursprung oder den bereits geplanten Managed-Stand. Symlinkpfade, manipulierte Intents, Ledger oder Backups sowie nicht auflösbare Rennen brechen geschlossen ab; eine vorbestehende hardverlinkte Konfiguration wird vor einer Modusverschärfung atomisch neu materialisiert, damit kein fremder Inode-Name mitverändert wird. Kein `eval`, kein `source` beliebiger Projektdateien, keine unbekannten Konfigurationskeys.

**Step 4: Verify GREEN and refactor**

Run: `bash tests/ops/test-local-pi.sh`

Expected: PASS für Config, Preflight, Install und Dispatch; noch nicht implementierte Download-/Buildpfade antworten eindeutig `not installed` statt erfolgreich zu tun.

**Step 5: Commit**

```bash
git add scripts/ops/local-pi.sh tests/ops/test-local-pi.sh
git commit -m "feat: add idempotent local Pi operator"
```

## Task 4: Router- und Pi-Launcher mit deterministischem Modelllebenszyklus

**Files:**
- Create: `integrations/pi/models.json`
- Create: `integrations/pi/bin/fluxibri-local-llama`
- Create: `integrations/pi/bin/pi-local`
- Create: `integrations/pi/bin/pi-safe`
- Create: `tests/ops/local-pi-router-fixture.sh`
- Modify: `scripts/checks/check-local-pi-assets.sh`
- Modify: `scripts/ops/local-pi.sh`
- Modify: `tests/ops/test-local-pi-assets.sh`
- Modify: `tests/ops/test-local-pi.sh`

**Step 1: Write failing router lifecycle tests**

Fake-`curl`, Fake-`systemctl` und ein argv-protokollierendes Fake-Pi bilden einen vollständig kalten ersten Offline-Start ab. Assertions:

1. Router wird nur direkt über `http://127.0.0.1:8080` mit `curl --noproxy '*'` angesprochen; jeder andere effektive Host oder eine geerbte Proxyroute wird vor dem Serviceaufruf verworfen.
2. `/models?reload=1` wird vor Load abgefragt.
3. Ein fremdes geladenes, schlafendes, ladendes oder herunterladendes Modell wird nach seinem unmittelbar zugeordneten unadressierten `/props`-Beweis über `/models/unload` angehalten; nach der erfolgreichen POST-Antwort wird `/models` bis `unloaded` beziehungsweise zum Verschwinden der ID gepollt.
4. Exakt die Router-ID `Qwen3.8-27B-UD-Q4_K_M` wird über `/models/load` geladen; weder Source-ID noch Dateiendung sind als Inferenz-ID zulässig.
5. Nach der erfolgreichen POST-Antwort wird weiter gepollt, bis ausschließlich diese ID `status.value == "loaded"` meldet. `status.failed == true`, `exit_code`, unerwartete Zustände, Timeout oder ein währenddessen fehlgeschlagener User-Service brechen konkret ab.
6. Unmittelbar vor **jedem einzelnen** `POST /models/unload` und `POST /models/load` muss ein eigenes unadressiertes `GET /props` exakt die Routerrolle `role == "router"`, `max_instances == 1` und `models_autoload == false` belegen; dazwischen darf kein weiterer Routeraufruf liegen. Ein einmaliger Check pro Lifecycle genügt nicht. Der Fake-Call-Log prüft diese Paarung für mehrere fremde Unload-Ziele und den anschließenden Load. Single-Model-Server, abweichende Instanzgrenze oder Autoload brechen vor der jeweiligen Mutation ab.
7. `GET /props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false` muss nach dem Lifecycle separat den exakten Modellpfad und `n_ctx == 16384` belegen; ein bloß grünes `/health` genügt nicht als Router-/Modellbeweis.
8. `LLAMA_CACHE` zeigt ausschließlich auf `${CACHE_ROOT}/llama.cpp/model-cache`; llama.cpp erhält `--offline` und den am gepinnten Commit unterstützten kanonischen Alias `--no-ui`.
9. Nach der Task-5-Publikation des geprüft committed Katalogpaars findet `PI_OFFLINE=1 pi --list-models` ohne vorherigen `models-store.json` genau `llama.cpp/Qwen3.8-27B-UD-Q4_K_M`. Task 4 versieht ausschließlich die dafür nötige Repositoryquelle mit einem Contract.
10. Pis Parser kennt keinen `--`-Sentinel. Ausschließlich `pi-local` entfernt deshalb seinen eigenen Trenner, übergibt seine Benutzerargumente zuerst und hängt `--offline --provider llama.cpp --model Qwen3.8-27B-UD-Q4_K_M` zuletzt an. Ein literales `--` erreicht Pi nie.
11. `PI_TELEMETRY=0` und `PI_OFFLINE=1` stehen im protokollierten Pi-Prozessenvironment.
12. Der bisherige Credential-Key-Gate bleibt fail-closed: Nur `providers["llama.cpp"].apiKey == "local"` in genau diesem versionierten `integrations/pi/models.json` ist als notwendiger, nicht geheimer Verfügbarkeitsmarker zulässig. Jeder andere Wert, ein weiteres `apiKey`-/`headers`-/`authHeader`-Feld, Credentialfelder an einem anderen JSON-Pfad oder credentialartige Felder in allen übrigen verwalteten Assets müssen den Test weiterhin fehlschlagen lassen.
13. Der öffentliche Phase-A-Launcher `pi-safe` akzeptiert ausschließlich einen interaktiven Aufruf mit null Argumenten. Jedes Argument – insbesondere `-e`/`--extension`, Provider/Modell, Agent-Verzeichnis sowie Package-, Skill-, Theme-, Session- oder Trust-Override – scheitert vor Receiptprüfung und bevor Fake-Pi irgendeinen Aufruf protokolliert.

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-pi-assets.sh && bash tests/ops/test-local-pi.sh router`

Expected: beide einzeln ausgeführt FAIL: statischer Modellkatalog und Launcher fehlen.

**Step 3: Implement `fluxibri-local-llama`**

Der Launcher validiert die drei beim Installieren gebundenen absoluten Roots, leitet Server, Modelldirectory und Cache ausschließlich daraus ab, prüft das exakt gepinnte aktive GGUF, erzeugt den isolierten `LLAMA_CACHE` mit privaten Rechten und führt ohne `--model` ausschließlich den Router aus. `HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME` und `XDG_STATE_HOME` werden nicht ausgewertet:

```bash
LLAMA_SERVER="${FLUXIBRI_LOCAL_DATA_ROOT}/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/bin/llama-server"
MODELS_DIR="${FLUXIBRI_LOCAL_DATA_ROOT}/models/llama.cpp"
LLAMA_CACHE="${FLUXIBRI_LOCAL_CACHE_ROOT}/llama.cpp/model-cache"
export LLAMA_CACHE
exec "${LLAMA_SERVER}" \
  --host "${FLUXIBRI_LOCAL_LLAMA_HOST}" \
  --port "${FLUXIBRI_LOCAL_LLAMA_PORT}" \
  --models-dir "${MODELS_DIR}" \
  --no-models-autoload \
  --models-max 1 \
  --offline \
  --no-ui \
  --parallel 1 \
  --jinja \
  --ctx-size "${FLUXIBRI_LOCAL_CONTEXT_SIZE}" \
  --cache-type-k "${FLUXIBRI_LOCAL_K_CACHE}" \
  --cache-type-v "${FLUXIBRI_LOCAL_V_CACHE}" \
  --flash-attn "${FLUXIBRI_LOCAL_FLASH_ATTN}" \
  --device "${FLUXIBRI_LOCAL_DEVICE}" \
  --n-gpu-layers "${FLUXIBRI_LOCAL_GPU_LAYERS}"
```

Das lokale Router-Modell ist exakt der Dateiname ohne `.gguf`: `Qwen3.8-27B-UD-Q4_K_M`. Die Download-Source-ID `unsloth/Qwen3.8-27B-GGUF:UD-Q4_K_M` darf an dieser Stelle nicht verwendet werden. Threads, Batch/Ubatch und Backendwerte kommen aus derselben validierten Environment-Konfiguration. Kein `--server-tools all`; Pi steuert Tool-Calls. Die Flags und die Router-API entsprechen dem [gepinnten offiziellen llama.cpp-Serververtrag](https://github.com/ggml-org/llama.cpp/blob/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/tools/server/README.md#using-multiple-models).

**Step 4: Add the tracked static Pi model catalog source**

`integrations/pi/models.json` ist die secret-freie, statische Erststartquelle. Task 4 prüft und versioniert ausschließlich diesen Quellartefakt; der generische Task-3-`install` erzeugt weder `${LOCAL_MODELS}` noch `${SAFE_MODELS}` oder deren Owner-Ledger. Zwei getrennte Zielpfade lassen sich nicht durch eine einzelne Umbenennung atomisch veröffentlichen. Task 5 veröffentlicht deshalb beide Hostkopien als eine wiederherstellbare Gruppe mit Sperren in stabiler Reihenfolge, einem privaten `prepared`-Journal, Hash-/Modus-/Ledgerprüfung beider Ziele und genau einem `committed`-Marker erst nach vollständigem Erfolg. Ein Fehler oder konkurrierender Eingriff wird nicht durch geratenes Löschen oder eine unbewiesene Gruppenkorrektur kaschiert: Es bleibt ein versiegelter, nicht startbarer `prepared`-Zustand. Ein Retry akzeptiert ihn nur bei weiterhin byteidentischer Quellkatalog-Datei; bei Quell- oder Ownership-Drift bleibt er fail-closed, bis eine spätere explizite Recovery-Operation mit ausreichender Herkunftsevidenz implementiert ist. `pi-local` akzeptiert später nur ein geprüftes `committed`-Paar und ruft vorher weder Service noch Pi auf.

```json
{
  "providers": {
    "llama.cpp": {
      "baseUrl": "http://127.0.0.1:8080/v1",
      "api": "openai-completions",
      "apiKey": "local",
      "models": [
        {
          "id": "Qwen3.8-27B-UD-Q4_K_M",
          "name": "Qwen3.8 27B UD-Q4_K_M (local)",
          "reasoning": false,
          "input": ["text"],
          "contextWindow": 16384,
          "maxTokens": 4096,
          "cost": { "input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0 },
          "compat": {
            "supportsDeveloperRole": false,
            "supportsReasoningEffort": false,
            "supportsUsageInStreaming": true
          }
        }
      ]
    }
  }
}
```

Der Assetchecker verlangt genau einen Provider, genau eine Modell-ID, Loopback `/v1`, Stable-Kontext/Reserve und Übereinstimmung mit Lock, Profilen und Settings. Pis Verfügbarkeitsprüfung verlangt für einen statischen lokalen Provider einen konfigurierten Schlüsselwert. Deshalb wird die bisher pauschale Credential-Key-Sperre nicht global gelockert, sondern um genau eine pfad- und wertgebundene Ausnahme erweitert: `integrations/pi/models.json` darf ausschließlich an `providers["llama.cpp"].apiKey` den Literalwert `local` enthalten. Dieser Dummywert ist kein Secret und darf weder interpoliert noch als Shellkommando ausgedrückt werden. Negative Fixtures beweisen, dass `secret`, `$ENV`, `!command`, zusätzliche `apiKey`-, `headers`- oder `authHeader`-Felder und derselbe Dummywert an jedem anderen Ort weiter scheitern. Das folgt Pis [offiziellem `models.json`-Vertrag](https://github.com/earendil-works/pi/blob/914cf1472e715297caa30db4b9535d534a9eb718/packages/coding-agent/docs/models.md) und verhindert zugleich, dass der [im Offline-Modus unterbundene Katalogrefresh](https://github.com/earendil-works/pi/blob/914cf1472e715297caa30db4b9535d534a9eb718/packages/coding-agent/docs/environment-variables.md) einen leeren ersten Start erzeugt.

**Step 5: Implement `pi-local`**

Der User-Service besitzt den Routerprozess. Nach der Task-5-Prüfung des committed Katalogpaars startet `pi-local` ihn bei Bedarf über `systemctl --user start`, prüft Unitzustand und den tatsächlichen Socket ausschließlich auf genau einem `127.0.0.1:8080`-Listener, wartet auf Router-Health und verarbeitet danach den Modelllebenszyklus als asynchronen Zustandsautomaten:

```text
GET /models?reload=1
for each other active ID:
  GET /props -> exact router role, max_instances=1, models_autoload=false
  immediately POST /models/unload -> poll GET /models until unloaded/absent
if target is unloaded:
  GET /props -> exact router role, max_instances=1, models_autoload=false
  immediately POST /models/load -> poll GET /models until loaded
GET /props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false -> exact path and n_ctx
assert exactly one loaded/sleeping model and exact target ID
```

Der unadressierte Props-Check wird für jede einzelne Mutation neu ausgeführt; sein direkt nächster Routeraufruf ist genau der zugehörige POST. Er ist vom späteren modelladressierten Pfad-/Kontextbeweis getrennt. Jeder Poll prüft zugleich `status.failed`, `exit_code`, HTTP-/JSON-Schemafehler, Deadline und `systemctl --user is-active`. Erst danach startet das gepinnte Pi-Binary. Weil Pis [Argumentparser keinen `--`-Zweig besitzt](https://github.com/earendil-works/pi/blob/914cf1472e715297caa30db4b9535d534a9eb718/packages/coding-agent/src/cli/args.ts), lautet die effektive Reihenfolge für `pi-local`:

```bash
exec env \
  LLAMA_BASE_URL=http://127.0.0.1:8080 \
  PI_OFFLINE=1 \
  PI_TELEMETRY=0 \
  PI_CODING_AGENT_DIR="${PI_CODING_AGENT_DIR}" \
  "${PI_BIN}" "${forwarded_argv[@]}" \
  --offline --provider llama.cpp --model Qwen3.8-27B-UD-Q4_K_M
```

Der Launcher-Trenner selbst wird nicht weitergereicht. Project Trust bleibt im lokalen Profil aktiv.

**Step 6: Implement fail-closed `pi-safe`**

In diesem Task ist `pi-safe` absichtlich nur ein fail-closed Gate. Noch vor jeder Receipt- oder Releaseprüfung verlangt es exakt `"$#" == 0`; Phase A erlaubt nur den interaktiven Aufruf ohne Argumente und leitet keinerlei Benutzerargument an Pi weiter. Danach prüft es sein eigenes `PI_CODING_AGENT_DIR`, löst `current` ohne Symlinkescape ausschließlich auf einen direkten Release unter `${GONDOLIN_RELEASES}` auf und berechnet dessen kanonischen Tree-Digest neu. Die NUL-getrennte Dateiliste wird dabei mit `LC_ALL=C sort -z` byteweise sortiert. Für jede Datei wird ihr Inhalt via `sha256sum < "$entry"` gelesen und als eindeutiger Datensatz `DIGEST NUL MODE NUL RELATIVE_PATH NUL` serialisiert, bevor der Gesamtdigest entsteht; damit liefern auch Tabs oder Zeilenumbrüche in Dateinamen und unterschiedliche Aufruferlocales keine mehrdeutige Eingabe. Jede fehlgeschlagene Symlink- oder Dateibaumtraversierung bricht fail closed ab; ein partieller Tree-Digest ist niemals zulässig. Ein Manifest oder `verification.json` innerhalb dieses vom Release selbst kontrollierten Baums ist niemals eine Aktivierungsberechtigung. Der spätere Release enthält außerdem zwei reguläre, nicht verlinkte Locks unter `locks/runtime.lock.json` und `locks/image-registry.lock.json`; beide liegen im Tree-Digest. Zusätzlich muss `${SAFE_ACTIVATION_RECEIPTS}/${TREE_DIGEST}.json` als reguläre, nicht verlinkte Datei außerhalb des Releasebaums existieren, dem aufrufenden Benutzer gehören, Modus `0600` besitzen und Releasepfad, Tree-Digest, Manifest- und tatsächliche Lock-Digests sowie den Hash eines bestandenen Abnahmeberichts binden. Receipt und Bericht sind jeweils exakt ein JSON-Objekt; ihre UTC-Zeitstempel sind semantisch gültiges RFC3339 (einschließlich optionaler Nachkommasekunden mit mindestens einer Ziffer). Der externe Bericht muss bereits einen stabilen Kern mit `status: "passed"`, Release-/Tree-/Manifest-/Lock-Digests, Zeitstempel und Objekt `checks` gegen die gerade berechneten Werte belegen. Elternverzeichnisse müssen benutzereigen und höchstens `0700` sein. Fehlender, falsch platzierter, zu offener, fremder oder inhaltlich abweichender Beleg beendet sich mit `safe profile is not activated`. Erst Task 12 besitzt den expliziten Operatorbefehl, der nach vollständiger Abnahme eine solche Quittung atomisch erzeugt und die eigentliche Aktivierung durchführt; bis dahin bleibt `pi-safe` auch bei vollständig gebundenem Beleg geschlossen. Eine spätere sichere Extensionoberfläche bleibt in GitHub-Issue `#3367` zurückgestellt.

Der Test beweist insbesondere, dass ein Release mit selbst erzeugtem `verification.json`, aber ohne externe Quittung nicht startet. Auch eine Quittung innerhalb des Releasebaums, für einen anderen Digest, mit falschem Reporthash, mehreren JSON-Dokumenten, unmöglichem Zeitstempel, fehlerhafter Baumtraversierung oder unsicheren Besitz-/Modusdaten bleibt geschlossen. Separate Injectionfixtures reichen einzeln `-e`, `--extension`, Provider-/Modell-, Agentverzeichnis-, Package-/Skill-/Theme-, Session- und Trust-Overrides ein und verlangen jeweils Exit vor dem ersten Fake-Pi-Aufruf.

**Step 7: Verify GREEN**

Run: `bash tests/ops/test-local-pi-assets.sh && bash scripts/checks/check-local-pi-assets.sh && bash tests/ops/test-local-pi.sh router && bash tests/ops/test-local-pi.sh safe`

Expected: PASS inklusive Offline-Erststart, explizitem Proxybypass, exakter argv-/Call-Reihenfolge mit je einem unmittelbar benachbarten unadressierten `/props` vor jedem POST, asynchroner Fehlerzustände, `pi-safe`-Zero-Args-/Injectiongrenze und externer Receipt-Grenze.

**Step 8: Commit**

```bash
git add integrations/pi/models.json integrations/pi/bin/fluxibri-local-llama integrations/pi/bin/pi-local integrations/pi/bin/pi-safe scripts/checks/check-local-pi-assets.sh scripts/ops/local-pi.sh tests/ops/test-local-pi-assets.sh tests/ops/test-local-pi.sh tests/ops/local-pi-router-fixture.sh
git commit -m "feat: add deterministic local Pi launchers"
```

## Task 5: User-Service und Make-Schnittstelle integrieren

**Files:**
- Create: `infra/systemd/fluxibri-local-llama.service.in`
- Modify: `AGENTS.md`, `CLAUDE.md`, `DEVELOPER_QUICKSTART.md`, `llms.txt`
- Modify: `Makefile`
- Modify: `docs/2_how-to/dev/LLM_API_USAGE.md`, `docs/2_how-to/dev/README.md`, `docs/2_how-to/guides/SmokeTests.md`
- Modify: `docs/3_reference/Local_Workstation_Inference.md`
- Modify: `docs/superpowers/plans/2026-08-28-t14s-local-pi-core.md`
- Modify: `integrations/pi/README.md`
- Modify: `scripts/ops/README.md`
- Modify: `scripts/ops/local-pi.sh`
- Modify: `scripts/checks/check-local-pi-assets.sh`
- Modify: `integrations/pi/bin/pi-local`
- Create: `tests/ops/local-pi-service-fixture.sh`
- Modify: `tests/ops/test-local-pi.sh`
- Modify: `tests/ops/test-local-pi-assets.sh`
- Modify: `tests/ops/local-pi-router-fixture.sh`

**Step 1: Write failing integration tests**

Die `service`-Suite beginnt mit RED-Fixtures für die tatsächlichen systemd-259-Grenzen:

1. Das Template enthält `@RUNTIME_ENV_FILE@` exakt in `EnvironmentFile=` und `ReadOnlyPaths=`; `@LLAMA_LAUNCHER@` steht genau einmal in `ExecStart=`, `@DATA_ROOT@` und `@STATE_ROOT@` stehen je genau einmal in `ReadOnlyPaths=`, `@CACHE_ROOT@` genau einmal in `ReadWritePaths=`. Jede andere Kardinalität, ein unbekannter Token oder ein Token im falschen Kontext scheitert.
2. Der Renderer tokenisiert das Originaltemplate einmal und ersetzt nicht rekursiv. Eingefügte Werte mit Leerzeichen, `\`, `"`, `$`, `%` oder einer tokenartig aussehenden Zeichenfolge bleiben genau ein Pfadargument; `%` wird gegen systemd-Specifierexpansion und `$` im `ExecStart=`-Kontext gegen Environmentexpansion escaped. Newline, NUL, sonstige Steuerzeichen, relative Pfade und Symlinkkomponenten scheitern vor dem Schreiben.
3. Die rohe `${CONFIG_FILE}` darf nie als `EnvironmentFile=` erscheinen. Stattdessen entsteht atomisch die benutzereigene `0600`-Datei `${RUNTIME_ENV_FILE}` mit ausschließlich `FLUXIBRI_LOCAL_DATA_ROOT`, `FLUXIBRI_LOCAL_CACHE_ROOT`, `FLUXIBRI_LOCAL_STATE_ROOT`, `FLUXIBRI_LOCAL_LLAMA_HOST`, `FLUXIBRI_LOCAL_LLAMA_PORT`, `FLUXIBRI_LOCAL_CONTEXT_SIZE`, `FLUXIBRI_LOCAL_THREADS`, `FLUXIBRI_LOCAL_PARALLEL`, `FLUXIBRI_LOCAL_DEVICE`, `FLUXIBRI_LOCAL_GPU_LAYERS`, `FLUXIBRI_LOCAL_FLASH_ATTN`, `FLUXIBRI_LOCAL_K_CACHE`, `FLUXIBRI_LOCAL_V_CACHE`, `FLUXIBRI_LOCAL_BATCH_SIZE`, `FLUXIBRI_LOCAL_UBATCH_SIZE` und `FLUXIBRI_LOCAL_MODEL_FILE`. Die drei Rootwerte sind die einmal beim Installieren kanonisch aufgelösten absoluten Pfade. Werte werden nach den `EnvironmentFile=`-Regeln für doppelt quotierte Einzeiler escaped; Build-, Download-, Compaction- und Abnahmefelder sowie unbekannte Variablen gelangen nicht in den Serviceprozess.
4. Vor der ersten Dateimutation prüft eine read-only Vorstufe `systemd-analyze --user verify` auf der temporär gerenderten Datei, den tatsächlichen `UnitPath` des laufenden User-Managers sowie `LoadState`, `FragmentPath` und `DropInPaths` der gleichnamigen User-Unit. Das kanonische Elternverzeichnis von `${USER_UNIT}` muss im Manager-Unit-Suchpfad liegen und der Name nach Reload genau dorthin auflösbar sein; ein nur im aufrufenden Shell-`XDG_CONFIG_HOME` sichtbarer Pfad ist unzulässig. `not-found` ist zulässig; eine bereits geladene Unit ist nur dann zulässig, wenn ihr Fragment exakt `${USER_UNIT}` ist, keine Drop-ins wirken und der vorhandene Owner-Ledger diese Datei als aktuellen Fluxibri-Managed-Stand belegt. Fremdes Fragment, fremde gleichnamige Unit, Drop-in, Manager-Suchpfadabweichung oder nicht belegter Bestand brechen ab, bevor Runtime-Env, Unit, Ledger oder andere Targets geschrieben werden. Nach atomischer Installation und `daemon-reload` prüft die Implementierung zusätzlich die exakten typisierten D-Bus-Werte des `org.freedesktop.systemd1.Service`: `ExecStart` als vollständiges argv, das nicht optionale Environmentfile, die Read-only-/Read-write-Arrays sowie Restart-, Terminierungs-, Ressourcen-, Hardening-, Syscallfilter-, Output- und `PrivateDevices=no`-Eigenschaften. `systemctl --user show` bleibt für eindeutige Manageridentität (`LoadState`, `FragmentPath`, `DropInPaths`) zuständig, nicht für unscharfe String-Containmentprüfungen. `pi-local` wiederholt dieselbe Ledger-, Manageridentitäts- und typisierte Effektivvertragsprüfung unmittelbar vor `systemctl --user start` und danach erneut, bevor Pi aufgerufen wird; diese beiden Beobachtungen verhindern Pi-Ausführung bei festgestellter Abweichung, sind aber nicht atomar gegen eine bösartige Manager-Mutation durch einen Prozess derselben User-ID.
5. Ohne `--enable` bleibt jeder vorgefundene Enable-Zustand unverändert. Mit `--enable` ist `systemctl --user enable` die einzige zusätzliche Aktion; `--now`, `start`, `restart`, `try-restart`, `reenable` sowie jede `loginctl`- oder Linger-Abfrage/-Mutation sind in Installationspfaden verboten. Ein bereits laufender Dienst wird nicht neu gestartet; diese Implementierung gibt keine Restart-Aufforderung aus.
6. Vor einer Enable-Mutation werden `UnitFileState` und die vorhandenen benutzerspezifischen Enable-Symlinks stabil erfasst. Die unveränderliche Installationsprovenienz unterscheidet vorbestehende Aktivierung von exakt den durch Fluxibri neu erzeugten Links. Rollback erhält Vorbestehendes und entfernt nur protokollierte, noch zielidentische Fluxibri-Links; ein pauschales `systemctl --user disable` ist verboten, weil es auch manuelle Links entfernen kann.
7. Die Unit erlaubt unter `ProtectSystem=strict` und `ProtectHome=read-only` exakt `ReadOnlyPaths=${RUNTIME_ENV_FILE} ${DATA_ROOT} ${STATE_ROOT}` sowie ausschließlich `ReadWritePaths=${CACHE_ROOT}`. Der Installer erzeugt und prüft `${CACHE_ROOT}` privat, bevor er eine Unit mit dieser einzigen Schreibfreigabe veröffentlicht. Weder `${CONFIG_FILE}`, `${HOME}`, `${DATA_ROOT}`, `${STATE_ROOT}` noch ein Elternpfad wird schreibbar freigegeben.
8. Template und effektive Unit setzen zusätzlich exakt `CapabilityBoundingSet=` (leer), `RestrictSUIDSGID=yes`, `SystemCallFilter=~@mount`, `UMask=0077`, `StandardOutput=journal` und `StandardError=journal`. `PrivateDevices` darf weder im Template noch in Drop-ins gesetzt sein und bleibt effektiv `no`, weil llama.cpp für Vulkan/DRM die Hostgeräte benötigt. Weitere spekulative Sandboxoptionen gehören nicht in diesen Task.
9. Ein RED- und späterer Host-Smoke leert die `XDG_*`-Werte des User-Managers beziehungsweise setzt sie absichtlich abweichend, während dessen `UnitPath` weiterhin die kanonische Unit enthält. Effektives `EnvironmentFiles`, `ReadOnlyPaths`, `ReadWritePaths` und der argv-/Environment-Mitschnitt des Launchers müssen bytegleich dieselben drei gebundenen Roots verwenden und denselben Installationsbaum starten. Ein Manager-`UnitPath`, der `${USER_UNIT}` nicht auflösen kann, muss dagegen vor jeder Mutation scheitern.
10. Make deklariert alle Ziele `.PHONY`, delegiert exakt einen dokumentierten Operatorbefehl und hängt keine versteckten Flags an. Insbesondere mutiert `local-pi-check` keinen Hostzustand und `local-pi-install` aktiviert oder startet den Dienst nicht.
11. Der statische Katalog wird als lokales/sicheres Zielpaar gruppentransaktional installiert. Der Journal- und Quellsnapshot entstehen zunächst in einem privaten Stagingverzeichnis; erst der vollständig geprüfte Baum wird create-exclusiv als endgültiger `prepared`-Zustand veröffentlicht. Ein Fehler vor dieser Publikation hinterlässt keinen unvollständigen finalen `prepared`-Baum. Nach einer veröffentlichten Vorbereitung lässt ein Fehler beim zweiten Ziel, seinem Ledger, `daemon-reload` oder einer Nachprüfung entweder beide Ziele/Owner-Ledger auf ihrer nachweislich unveränderten Vorversion oder diesen privaten versiegelten Zustand zurück; es existiert nie ein `committed`-Marker für ein Teilpaar. Startet ein Launcher bei einem `prepared`- oder fremdveränderten Zustand, scheitert er vor `systemctl` und Pi. Erfolg verlangt identische reguläre `0644`-Kopien, aktuelle individuelle Owner-Ledger und exakt einen Hash-/Ziel-gebundenen `committed`-Marker. Ändert sich die getrackte Katalogquelle bei einem bestehenden committed Marker, bleibt die Installation bewusst fail-closed; ein kontrolliertes Katalogupgrade ist nicht Teil dieses Tasks.

Make muss diese Ziele bereitstellen:

```text
local-pi-preflight local-pi-install local-pi-start local-pi-stop
local-pi-status local-pi-benchmark local-pi-test local-pi-check
```

**Step 2: Verify RED**

Run:

```bash
bash tests/ops/test-local-pi.sh service
make -n local-pi-preflight local-pi-install local-pi-start local-pi-stop local-pi-status local-pi-benchmark local-pi-test local-pi-check
```

Expected: `service` FAIL auf fehlendem Template/Renderer; Make FAIL auf mindestens einem noch fehlenden Ziel.

**Step 3: Implement one-pass rendering and the sanitized runtime environment**

`local-pi.sh` parst die Userkonfiguration weiterhin selbst ohne `source` oder `eval`, validiert Profil-/Lockinvarianten und rendert danach zwei getrennte Kontexte:

- `render_unit_path` erzeugt genau ein systemd-gequotetes absolutes Pfadargument, escaped `%` als `%%` und im `ExecStart=`-Kontext zusätzlich `$` als `$$`.
- `render_environment_value` erzeugt genau einen doppelt quotierten `EnvironmentFile=`-Wert und escaped `\`, `"`, `$` und Backtick gemäß systemd 259.
- `render_unit_template` liest das Template in Text-/Tokenabschnitte, ordnet jeden Token genau einer Direktive und einem Renderer zu und schreibt eingefügte Bytes niemals erneut durch die Tokensuche.

`${RUNTIME_ENV_FILE}` wird aus einer festen Launcher-Allowlist sortiert gerendert und wie andere Managed Files atomisch installiert. Die kanonischen Rootwerte werden einmal erzeugt und sowohl in diese Datei als auch in die Unit-Sandboxdirektiven eingesetzt; ein Bytevergleich verhindert divergierende Pfade. Die Unit referenziert diese abgeleitete Datei ohne optionales `-`-Präfix; die rohe, auch für Build/Operatoraufgaben verwendete `${CONFIG_FILE}` bleibt außerhalb des Serviceenvironments.

**Step 4: Add and verify the effective user unit**

Die User-Unit verwendet `Restart=on-failure`, `KillSignal=SIGINT`, `TimeoutStopSec=90s`, `TasksMax=128`, `TasksAccounting=yes`, `NoNewPrivileges=yes`, `PrivateTmp=yes`, `ProtectSystem=strict`, `ProtectHome=read-only`, `CapabilityBoundingSet=` (leer), `RestrictSUIDSGID=yes`, `SystemCallFilter=~@mount`, `UMask=0077`, `StandardOutput=journal`, `StandardError=journal`, die exakten `ReadOnlyPaths`/`ReadWritePaths` und `WantedBy=default.target`. `PrivateDevices` bleibt ausdrücklich ungesetzt und effektiv `no`, damit Vulkan/DRM erreichbar ist. Unter systemd 259 können die Mount-Sandboxoptionen für einen User-Service jedoch implizit User-Namespaces aktivieren und damit die DRM-Rendergruppenabbildung beeinflussen; dieser Task behauptet deshalb weder ihre Hostwirksamkeit noch Vulkan unter der Unit. Das wird erst mit einem außerhalb der Agent-Sandbox ausgeführten Unit-/Vulkan-Smoke belegt. Kein Systemservice, kein LAN-Bind, keine Secrets und keine weiteren spekulativen Sandboxoptionen. Alle Pfade sind vollständig gerendert; Unitdirektiven versuchen nicht, Werte aus der Environmentdatei in Pfadoptionen zu interpolieren.

Vor jeder Publikation prüft `local-pi.sh install` read-only den temporären Render, den tatsächlichen `UnitPath` des laufenden User-Managers und den bereits geladenen Namensraum. Der Manager muss den kanonischen Zielpfad auflösen können; nur eine nicht vorhandene Unit oder das unveränderte eigene Fragment ohne Drop-ins darf fortfahren. Jede Suchpfad-, Fragment- oder Drop-in-Abweichung scheitert vor der ersten Dateimutation. Danach installiert es Runtime-Env, Unit, Launcher, Settings, Prompt und den statischen Katalog als versiegelte Gruppe und führt `systemctl --user daemon-reload` aus. Das Paar `${LOCAL_MODELS}`/`${SAFE_MODELS}` erhält dabei zusätzlich zu den individuellen Ledgers einen privaten Gruppenjournal-/Commitnachweis. Anschließend wird der **effektiv geladene** Vertrag über `FragmentPath`, `DropInPaths` und typisierte D-Bus-Werte für das exakte `ExecStart`-argv, `EnvironmentFiles`, `ReadOnlyPaths`, `ReadWritePaths`, Restart/Stop/Task-Accounting, `NoNewPrivileges`, `PrivateTmp`, `ProtectSystem`, `ProtectHome`, Capability-Grenze, SUID/SGID-Sperre, Mount-Syscallfilter, UMask, Journalausgabe und `PrivateDevices=no` erneut vollständig verifiziert; die drei Rootwerte müssen dabei bytegleich Runtime-Env, Sandboxpfade und Launcher-Environment binden. `pi-local` prüft seinen Katalognachweis, beide Hashes und Modi sowie Runtime-, Unit- und Launcher-Ledger zusammen mit derselben Manageridentität und dem typisierten Effektivvertrag unmittelbar vor seinem `systemctl --user start` und erneut danach, bevor Pi aufgerufen wird. Bei einer festgestellten Abweichung wird Pi nicht gestartet; die zwei Prüfungen beanspruchen jedoch keine Atomarität gegen eine bösartige Manager-Mutation durch einen Prozess derselben User-ID. Erst ein ausdrückliches `--enable` darf `systemctl --user enable fluxibri-local-llama.service` ausführen; auch dann erfolgen weder Start noch Restart. Diese Implementierung liest oder verändert Linger nicht.

Die Enable-Provenienz wird vor und nach dieser optionalen Mutation create-exclusiv gebunden. Bei vorbestehendem `enabled` übernimmt Fluxibri keine Eigentümerschaft. Bei vorbestehendem `disabled` protokolliert es nur neu hinzugekommene Symlinks mit Pfad und Linkziel. Rollback verlangt unveränderte Provenienz und Zielidentität, entfernt ausschließlich diese Links und lässt konkurrierend geänderte oder fremde Links unangetastet mit konkreter Diagnose. Eine Wiederholung darf den ersten Ursprungszustand nicht umschreiben.

**Step 5: Add exact Make delegation**

Die `.PHONY`-Rezepte delegieren ohne Nebenwirkung oder implizite Flags:

```make
.PHONY: local-pi-preflight local-pi-install local-pi-start local-pi-stop local-pi-status local-pi-benchmark local-pi-test local-pi-check
local-pi-preflight: ; @bash scripts/ops/local-pi.sh preflight
local-pi-install: ; @bash scripts/ops/local-pi.sh install
local-pi-start: ; @bash scripts/ops/local-pi.sh start
local-pi-stop: ; @bash scripts/ops/local-pi.sh stop
local-pi-status: ; @bash scripts/ops/local-pi.sh status
local-pi-benchmark: ; @bash scripts/ops/local-pi.sh benchmark
local-pi-test: ; @bash scripts/ops/local-pi.sh test
local-pi-check:
	@bash -n scripts/ops/local-pi.sh
	@bash -n integrations/pi/bin/fluxibri-local-llama
	@bash -n integrations/pi/bin/pi-local
	@bash -n integrations/pi/bin/pi-safe
	@bash tests/ops/test-local-pi-assets.sh
	@bash scripts/checks/check-local-pi-assets.sh
	@bash tests/ops/test-local-pi.sh
```

Die ersten sieben Ziele bleiben feste 1:1-Delegationen ohne frei interpolierte `ARGS`. `local-pi-check` ist bewusst die einzige Aggregation: vier getrennte `bash -n`-Aufrufe für Operator und drei Launcher, Assettest und realer Assetchecker sowie die vollständigen Operator-Fixturetests. Deren `service`-Fall rendert die Unit mit isolierten XDG-Pfaden und lässt sie durch `systemd-analyze --user verify` prüfen; Fake-`systemctl` verhindert Hostmutationen.

**Step 6: Verify GREEN**

Run:

```bash
case_root="$(mktemp -d)"
XDG_CONFIG_HOME="${case_root}/config" XDG_DATA_HOME="${case_root}/data" XDG_CACHE_HOME="${case_root}/cache" XDG_STATE_HOME="${case_root}/state" bash tests/ops/test-local-pi.sh service
make local-pi-check
git diff --check
```

Expected: Unit und effektive Eigenschaften valide; Escape-, Injection-, Pre-publication-Fremdunit-/Drop-in-, typisierte-D-Bus-Kardinalitäts-, `pi-local`-Vor-/Nachstart-Effektivvertrags-, Enable-/Rollback-, Katalog-Staging-/Fail-closed- und No-auto-start-Fixtures sowie alle statischen Tests PASS. Jedes Vorprüfungs-Fixture belegt einen byteidentischen Dateisystemzustand vor und nach dem erwarteten Fehler. Der Test prüft mit Fake-`systemctl`, Fake-`systemd-analyze`, Fake-`busctl` und temporären XDG-Pfaden; er aktiviert, startet, stoppt oder verändert keinen echten User-Service.

**Step 7: Commit**

```bash
git add AGENTS.md CLAUDE.md DEVELOPER_QUICKSTART.md Makefile docs/2_how-to/dev/LLM_API_USAGE.md docs/2_how-to/dev/README.md docs/2_how-to/guides/SmokeTests.md docs/3_reference/Local_Workstation_Inference.md docs/superpowers/plans/2026-08-28-t14s-local-pi-core.md infra/systemd/fluxibri-local-llama.service.in integrations/pi/README.md integrations/pi/bin/pi-local llms.txt scripts/checks/check-local-pi-assets.sh scripts/ops/README.md scripts/ops/local-pi.sh tests/ops/local-pi-router-fixture.sh tests/ops/local-pi-service-fixture.sh tests/ops/test-local-pi-assets.sh tests/ops/test-local-pi.sh
git commit -m "feat: integrate local Pi user service"
```

## Task 6: Belegt tote lokale Artefakte entfernen und Compose korrekt einordnen

**Files:**
- Delete: `deploy/compose/entrypoint-openwebui.sh`
- Delete: `deploy/compose/init-models.py`
- Modify: `deploy/compose/docker-compose.yml`
- Modify: `deploy/compose/README.md`
- Modify: `deploy/compose/models/README.md`
- Archive: `docs/5_development/Development_Environment_Setup.md` -> `docs/7_archive/2026-08-28-Development_Environment_Setup.md`
- Modify: `tests/ops/test-local-runtime-consolidation.sh`

**Step 1: Prove exact targets before deletion**

Run:

```bash
rg -n 'entrypoint-openwebui|init-models' --glob '!docs/7_archive/**' .
docker compose -f deploy/compose/docker-compose.yml config | rg 'entrypoint-openwebui|init-models'
rg -n 'Development_Environment_Setup.md' --glob '!docs/7_archive/**' .
docker compose -f deploy/compose/docker-compose.yml config --volumes
```

Expected: beide Scripts werden von keinem Manifest verwendet; `n8n-data` wird von keinem Service gemountet; Archivlinks sind vollständig bekannt. Bei abweichendem Befund stoppen und Inventarentscheidung ändern.

**Step 2: Keep the test RED against the real tree**

Run: `bash scripts/checks/check-local-runtime-consolidation.sh`

Expected: FAIL auf exakt den drei Removal-Kandidaten.

**Step 3: Apply the bounded cleanup**

- Tote Scripts löschen.
- Nur das ungenutzte `n8n-data`-Volume löschen; keine named volumes mit Nutzdaten löschen.
- Den beibehaltenen Legacy-Compose-llama-box ausschließlich auf `127.0.0.1:${LEGACY_LLAMA_BOX_PORT:-18080}:8080` veröffentlichen. Port 8080 gehört damit eindeutig der nativen Runtime; der interne Compose-DNS-Pfad `llama-box:8080` bleibt für LiteLLM unverändert.
- Den nachweislich aktiv unverlinkten Development-Setup-Snapshot unter Beibehaltung seiner Git-Historie archivieren. Falls die unmittelbar davor ausgeführte Referenzsuche wider Erwarten einen aktiven Link findet, wird der Task angehalten und der konkrete Linkpfad erst in den Plan aufgenommen.
- Compose README als `Local App/Integration Profile` beschreiben. `llama-box`/LiteLLM explizit als zeitlich begrenzten Kompatibilitätspfad kennzeichnen; Pi nutzt sie nicht.
- Das Modell-README warnt, dass Qwen2.5-3B nicht der kanonische lokale Qualitätsstack ist und verweist auf den Runtime-Lock. Keine manuelle YAML-Edit-Anweisung als Standard.

**Step 4: Verify GREEN**

Run:

```bash
bash tests/ops/test-local-runtime-consolidation.sh
docker compose -f deploy/compose/docker-compose.yml config --quiet
git diff --check
```

Expected: PASS. Kein Containerstart und keine Volume-Löschung erfolgen.

**Step 5: Commit**

```bash
git add deploy/compose/docker-compose.yml deploy/compose/README.md deploy/compose/models/README.md docs/3_reference/Local_Runtime_Consolidation_Inventory.md scripts/checks/check-local-runtime-consolidation.sh tests/ops/test-local-runtime-consolidation.sh
git add -u deploy/compose/entrypoint-openwebui.sh deploy/compose/init-models.py docs/5_development/Development_Environment_Setup.md
git add docs/7_archive/2026-08-28-Development_Environment_Setup.md
git commit -m "refactor: consolidate local runtime infrastructure"
```

## Task 7: Kanonische Local/Cluster-Dokumentationsarchitektur aktualisieren

**Files:**
- Create: `docs/3_reference/Local_Workstation_Inference.md`
- Rewrite: `docs/3_reference/Supported_Runtimes.md`
- Rewrite: `docs/3_reference/LLM_Inference_Stack_Guide.md`
- Rewrite: `docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md`
- Modify: `docs/5_development/Documentation_Sources.md`
- Modify: `docs/index.md`
- Modify: `docs/3_reference/LLM_Performance_Tuning.md`
- Modify: `docs/2_how-to/dev/LLM_API_USAGE.md`
- Modify: `docs/4_explanation/Why_Local_First.md`

**Step 1: Add a failing documentation contract**

Erweitere `scripts/checks/check-local-pi-assets.sh` um Assertions:

```text
Supported_Runtimes enthält exakt die Familien Local und Cluster
Local enthält die Profile native-workstation und compose-apps
Local_Workstation_Inference enthält loopback, stable, extended-deferred-disabled, pi-local, pi-safe, rollback
LLM_Inference_Stack_Guide verlinkt Local, Compose und Cluster
aktive Doku enthält keine statische Cluster-Nodezahl
aktive Doku behauptet nicht mehr, native systemd-Runtimes seien unsupported
```

Task 0 hat MkDocs bereits vor Task 1 und damit vor jeder Implementierungs-/Dokuänderung mit Ausgangs-SHA, Exitcode und Rohlog erfasst. Der Comparator wird vor diesem Task und vor seinem Commit auf `mkdocs` angewendet; damit kann kein Fehler aus Task 1 oder Task 6 nachträglich als Baseline gelten.

Run: `bash scripts/checks/check-local-pi-assets.sh`

Expected: FAIL auf den alten Dokumenten.

**Step 2: Write canonical reference and how-to**

- Reference: stabiler Runtimevertrag, Configkeys/XDG, API/Port, Locks, Backendprofile, Trust-/Egressgrenzen, Status-/Test-/Rollback-Semantik; keine duplizierte Schrittfolge.
- How-to: `preflight -> resolve-lock -> install-deps -> build-llama -> download-model -> install -> start -> test`; Auswahl native/Compose/Cluster; Safe-Profil; Fehlersuche.
- Runtime-Matrix: zwei Familien, drei Profile, Status und Zuständigkeit. Compose ist App-/Integrationsebene; Clusterstatus wird nur aus `deploy/k3s/CLUSTER_STATE.md` bezogen.
- Performance: X1E CPU/Vulkan-Matrix, F16 V cache, Phase A ausschließlich Stable 16K, Extended deaktiviert/deferred, keine ungeprüften Clusterwerte übertragen.
- Local-first: Daten lokal-by-default; explizite Websuche ist kontrollierter Egress und kein Offlineversprechen.

**Step 3: Verify GREEN**

Run:

```bash
bash scripts/checks/check-local-pi-assets.sh
mkdocs build --strict --site-dir /tmp/fluxibri-local-pi-mkdocs-site
git diff --check
```

Expected: lokaler Dokumentationsvertrag PASS. Falls der vor Task 7 mit demselben SHA protokollierte MkDocs-Baselinebuild bereits fehlschlug, darf nur dieselbe Fehlerklasse bestehen; jeder neue Link-/Nav-Fehler aus den geänderten Dateien muss behoben werden.

**Step 4: Commit**

```bash
git add docs/3_reference/Local_Workstation_Inference.md docs/3_reference/Supported_Runtimes.md docs/3_reference/LLM_Inference_Stack_Guide.md docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md docs/5_development/Documentation_Sources.md docs/index.md docs/3_reference/LLM_Performance_Tuning.md docs/2_how-to/dev/LLM_API_USAGE.md docs/4_explanation/Why_Local_First.md scripts/checks/check-local-pi-assets.sh
git commit -m "docs: define native local inference runtime"
```

## Task 8: Projektbeschreibung und Entwicklerpfade umfassend harmonisieren

**Files:**
- Modify: `README.md`
- Modify: `ARCHITECTURE.md`
- Modify: `DEVELOPER_QUICKSTART.md`
- Modify: `AGENTS.md`
- Modify: `CLAUDE.md`
- Modify: `.github/copilot-instructions.md`
- Modify: `docs/6_business/Product_Requirements_Document.md`
- Modify: `docs/2_how-to/dev/DX_Quick_Reference.md`
- Modify: `docs/2_how-to/deploy/Open_WebUI_Deployment.md`
- Modify: `docs/5_development/Project_Definition_of_Done.md`
- Modify: `.env.example`
- Modify: `CHANGELOG.md`

**Step 1: Add failing stale-claim checks**

Der Dokuvertrag sucht nur klar definierte alte Claims, nicht generisch jede historische Erwähnung:

```text
README/ARCHITECTURE: keine feste 7-/8-Node-Zahl
Quickstart: nativer Agentpfad vor Compose
AGENTS: Qwen3-Verbot auf den historischen Cognee/Qwen3-30B-Fall eingeschränkt
CLAUDE: claude-local eindeutig Cluster-LiteLLM, pi-local nativ lokal
PRD: Local nicht ausschließlich Compose
OpenWebUI: UI-Profil verspricht RAG/Search/Memory nur mit cognee-Profil
```

Run: `bash scripts/checks/check-local-pi-assets.sh docs`

Expected: FAIL.

**Step 2: Rewrite around two interaction paths**

Architekturdiagramm:

```text
Developer -> pi-local/pi-safe -> 127.0.0.1 llama.cpp -> Qwen3.8
End user -> OpenWebUI -> optional Compose adapter OR Cluster LiteLLM -> app/RAG fleet
```

README führt Outcome zuerst auf, bietet drei klar bezeichnete Einstiege (native local, local apps, cluster) und markiert noch nicht hostverifizierte Features nicht als fertig. AGENTS, CLAUDE und Copilot erhalten die neue Operator-Schnittstelle ohne sich bewegende Versionsnummern zu duplizieren. Die in AGENTS derzeit nicht existierenden Rootbefehle `make validate`/`make diff` werden auf die realen kanonischen Befehle `make -C deploy/k3s validate`/`make -C deploy/k3s diff` korrigiert; für native lokale Änderungen kommt `make local-pi-check` hinzu. PRD unterscheidet Agent-UX (Pi) und Enduser-UX (OpenWebUI); die `<15 min`-Aussage nimmt großen Modelldownload/Build aus.

**Step 3: Verify GREEN**

Run:

```bash
bash scripts/checks/check-local-pi-assets.sh docs
git diff --check
pre-commit run --files README.md ARCHITECTURE.md DEVELOPER_QUICKSTART.md AGENTS.md CLAUDE.md .github/copilot-instructions.md docs/6_business/Product_Requirements_Document.md docs/2_how-to/dev/DX_Quick_Reference.md docs/2_how-to/deploy/Open_WebUI_Deployment.md docs/5_development/Project_Definition_of_Done.md .env.example CHANGELOG.md
```

Expected: PASS oder ausschließlich bereits belegte Repo-Baselinefehler, die mit exakten Logs festgehalten werden.

**Step 4: Commit**

```bash
git add README.md ARCHITECTURE.md DEVELOPER_QUICKSTART.md AGENTS.md CLAUDE.md .github/copilot-instructions.md docs/6_business/Product_Requirements_Document.md docs/2_how-to/dev/DX_Quick_Reference.md docs/2_how-to/deploy/Open_WebUI_Deployment.md docs/5_development/Project_Definition_of_Done.md .env.example CHANGELOG.md
git commit -m "docs: align Fluxibri local and cluster inference"
```

## Task 9: Hostabhängigkeiten und aktuellen llama.cpp-Build installieren

**Files:**
- Modify: `scripts/ops/local-pi.sh`
- Modify: `tests/ops/test-local-pi.sh`
- Generated outside Git: `${CACHE_ROOT}/sources/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/`
- Generated outside Git: `${CACHE_ROOT}/build/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643-vulkan/`
- Generated outside Git: `${DATA_ROOT}/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/bin/`

**Step 1: Write failing fake-command tests**

Testet Paketliste, `--apply`-Gate, explizites `/usr/bin/glslc`, atomare Materialisierung des gepinnten Quellbaums, frischen Buildbaum, Commitcheck, CMakeflags und Artefaktprüfung. Ein Fake-Git beweist: Staging wird nur bei exakt passendem Repo/Commit aktiviert, ein vorhandener falscher oder schmutziger Quellbaum bricht ab, und ein Clone-/Checkoutfehler lässt einen vorhandenen korrekten Baum unverändert. Der defekte `/usr/local/bin/glslc` darf niemals gewählt oder entfernt werden.

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-pi.sh build`

Expected: FAIL.

**Step 3: Implement dependency and build commands**

`install-deps --apply` installiert mindestens `build-essential`, `cmake`, `ninja-build`, `git`, `curl`, `jq`, `glslc`, `libvulkan-dev`, `vulkan-tools`, `glslang-tools`, `qemu-system-arm`, `qemu-utils`. Vor Build kompiliert `/usr/bin/glslc` einen minimalen Shader mit denselben Zielargumenten wie llama.cpp.

`build-llama` liest Repo und Commit ausschließlich aus `runtime.lock.json`. Fehlt `${LLAMA_SRC}`, klont es das offizielle Repo ohne beweglichen Branch in `${CACHE_ROOT}/sources/llama.cpp/.staging-deae5ee133a3c4c56fbd46c17c8c2103af3bd643-${BASHPID}`, checkt den exakten Commit detached aus, verifiziert Remote-URL, `HEAD`, sauberen Status und das Fehlen unerwarteter Submodule und benennt den vollständigen Stagingbaum erst danach atomisch nach `${LLAMA_SRC}` um. Ein bereits vorhandener Baum wird nur wiederverwendet, wenn dieselben Prüfungen bestehen; er wird nie still aktualisiert oder überschrieben. Jeder Fehler entfernt nur das neue Staging und lässt einen vorhandenen verifizierten Quellbaum sowie Build/Installation unberührt.

CMake:

```bash
cmake -S "${LLAMA_SRC}" -B "${BUILD_DIR}" -G Ninja \
  -DCMAKE_BUILD_TYPE=Release \
  -DGGML_NATIVE=ON \
  -DGGML_VULKAN=ON \
  -DVulkan_GLSLC_EXECUTABLE=/usr/bin/glslc \
  -DLLAMA_BUILD_SERVER=ON \
  -DLLAMA_BUILD_TOOLS=ON \
  -DLLAMA_BUILD_TESTS=ON
cmake --build "${BUILD_DIR}" --target llama-server llama-cli llama-bench test-backend-ops -j "${BUILD_JOBS}"
```

Danach Versionsausgabe, Backendliste, `ldd`, Shadercompilerpfad im CMakeCache und `test-backend-ops` CPU/Vulkan prüfen. Installation erfolgt atomisch in den commitbenannten XDG-Datenpfad.

**Step 4: Verify fake tests, then apply on host**

Run:

```bash
bash tests/ops/test-local-pi.sh build
./scripts/ops/local-pi.sh inventory-legacy
./scripts/ops/local-pi.sh install-deps --apply
./scripts/ops/local-pi.sh build-llama
```

Expected: CPU und Vulkan werden erkannt; alle vier Binaries existieren; Backendtest PASS. Bei Vulkan-Korrektheitsfehler bleibt das aktive Profil CPU-only und der Befund wird dokumentiert.

**Step 5: Commit only repository changes**

```bash
git add scripts/ops/local-pi.sh tests/ops/test-local-pi.sh
git commit -m "feat: automate native llama.cpp Vulkan build"
```

## Task 10: Pi und Modell atomar installieren

**Files:**
- Modify: `scripts/ops/local-pi.sh`
- Modify: `tests/ops/test-local-pi.sh`
- Create: `tests/fixtures/local-pi/minimal-import-extension.ts`
- Generated outside Git: XDG Pi installation, GGUF `.part` and final model

**Step 1: Write failing supply-chain and download tests**

Fake npm/Git/HF responses prüfen:

- Die aktuelle Registryversion wird als Kandidat erfasst; jede Kandidatenversion muss den echten Minimal-Extension-Import-Smoke bestehen.
- `0.84.3` muss bis zu einem Upstreamfix reproduzierbar am Extension-Smoke scheitern; `0.84.2` muss bestehen.
- `npm install --ignore-scripts` verwendet exakt die ausgewählte Version und ein versioniertes Prefix.
- Download schreibt `.part`, unterstützt Resume, prüft Bytes und SHA-256 und benennt erst danach um.
- Falsche Prüfsumme lässt vorhandenes korrektes Modell unberührt.

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-pi.sh supply-chain`

Expected: FAIL.

**Step 3: Implement resolve/install/download**

`resolve-lock` vergleicht npm version/integrity/gitHead, Git-Tagcommit und Hugging-Face-Metadaten mit `runtime.lock.json`. Für jeden temporär installierten Kandidaten startet der Test exakt dessen veröffentlichtes `bin/pi` mit `--no-extensions -e tests/fixtures/local-pi/minimal-import-extension.ts --print "extension-smoke"`; die Extension importiert aus `@earendil-works/pi-coding-agent` und schreibt einen Marker in ein temporäres Verzeichnis. Nur Exit 0 plus Marker erlaubt die Auswahl. Damit kann der bei 0.84.3 nicht betroffene modulare `dist/cli.js`-Pfad den Regressionstest nicht fälschlich bestehen. Jede Metadatenabweichung ist ein harter Fehler mit Updateanweisung.

Pi wird in einen staging Prefix installiert und erst nach `pi --version`, `pi --help`, dem gebündelten-CLI-Extension-Smoke sowie einem Erststart-Smoke mit leerem Agentverzeichnis, verwaltetem `models.json`, `PI_OFFLINE=1` und `--list-models` atomisch aktiviert. Der Smoke muss exakt `llama.cpp/Qwen3.8-27B-UD-Q4_K_M` auflösen, ohne `models-store.json` oder Netzwerkzugriff vorauszusetzen. Gondolin wird in diesem Task weder installiert noch aktiviert; `pi-safe` bleibt ohne externe Operatorquittung unter `${SAFE_ACTIVATION_RECEIPTS}` geschlossen. Keine Lifecycle-Skripte laufen ohne explizite, quellengeprüfte Ausnahme.

Das GGUF wird aus der offiziellen Revision mit `curl --continue-at - --fail --location` geladen. Bytes und SHA-256 müssen exakt passen.

**Step 4: Verify fake tests, then apply**

Run:

```bash
bash tests/ops/test-local-pi.sh supply-chain
./scripts/ops/local-pi.sh resolve-lock
./scripts/ops/local-pi.sh download-model
./scripts/ops/local-pi.sh install
```

Expected: gepinnte Artefakte aktiv, keine Secrets, Modell exakt inventarisiert.

**Step 5: Commit repository changes**

```bash
git add scripts/ops/local-pi.sh tests/ops/test-local-pi.sh tests/fixtures/local-pi/minimal-import-extension.ts
git commit -m "feat: install pinned Pi and Qwen runtime"
```

## Task 11: Kernabnahme für API, Tool-Calls, Sessions und Compaction

**Files:**
- Create: `scripts/checks/check-local-pi-runtime.sh`
- Create: `tests/fixtures/local-pi/README.md`
- Modify: `scripts/ops/local-pi.sh`
- Modify: `Makefile`
- Generated outside Git: timestamped acceptance report under XDG state/data

**Step 1: Write failing runtime-check contract**

Der Check benötigt explizite Teiltests und JSON-Ergebnisfelder:

```text
router_loopback health router_props exact_model_id offline_first_start model_count cold_load chat_completion
tool_read tool_write tool_edit tool_bash tool_grep tool_find tool_ls
tool_roundtrip no_tool_response session_resume session_tree manual_compaction auto_compaction
memory_floor swap_growth warm_runtime
```

**Step 2: Verify RED**

Run: `bash scripts/checks/check-local-pi-runtime.sh --contract-only`

Expected: FAIL oder Script fehlt.

**Step 3: Implement API and Pi acceptance harness**

Der Test arbeitet in einem temporären Gitrepo mit eindeutigem Marker und erzwingt jeden Tooltyp. Er liest Pi-JSON/JSONL statt Terminalfarben zu parsen. Ein Kaltstart stoppt den Dienst, leert ausschließlich ein testlokales Pi-Agentverzeichnis, startet den Router offline, lädt exakt `Qwen3.8-27B-UD-Q4_K_M` und misst Zeit/RSS. Vor dem Chat beweisen `PI_OFFLINE=1 pi --list-models` aus dem statischen `models.json` sowie `/props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false` Providerauflösung, exakten Modellpfad und den aktiven 16K-Kontext. Eine 12K-Input/1K-Output-Probe sowie ein 20-Turn-Agentlauf prüfen Auto-Compaction vor `contextWindow-reserveTokens`.

Akzeptanzgrenzen: mindestens 1.5 GiB `MemAvailable`, maximal 512 MiB zusätzliche Swapbelegung, nach Warmup im Mittel <1 MiB/s Swap-I/O, kein Exit 137, kein NaN/Parsermarker. Phase A akzeptiert ausschließlich Stable 16K. Extended/32K bleibt deaktiviert und außerhalb dieser Iteration, bis ein separater Arbeitsumfang den profilabhängigen `models.json`-Katalog atomisch rendert und dessen Konsistenz und Umschaltung eigenständig testet.

**Step 4: Run acceptance**

```bash
./scripts/ops/local-pi.sh start
./scripts/ops/local-pi.sh test
./scripts/ops/local-pi.sh benchmark --profile cpu-reference
./scripts/ops/local-pi.sh benchmark --profile vulkan-f16
```

Expected: 16K CPU-Referenz korrekt. Vulkan wird nur aktiviert, wenn Backend-, Antwort- und Tool-Call-Vergleich bestehen. GPU-Layer und Flash Attention werden einzeln verändert; V cache bleibt F16.

**Step 5: Commit**

```bash
git add scripts/checks/check-local-pi-runtime.sh tests/fixtures/local-pi/README.md scripts/ops/local-pi.sh Makefile
git commit -m "test: verify local Pi agent runtime"
```

## Task 12: Source-matched Gondolin härten und Safe-Profil vollständig abnehmen

**Files:**
- Create: `scripts/checks/check-pi-safe.sh`
- Create: `tests/ops/test-gondolin-upstream.sh`
- Create: `tests/fixtures/local-pi/malicious-extension.ts`
- Create: `integrations/pi/gondolin/index.ts`
- Create: `integrations/pi/gondolin/package.json`
- Create: `integrations/pi/gondolin/package-lock.json`
- Create: `integrations/pi/gondolin/image-registry.lock.json`
- Create: `integrations/pi/gondolin/path-policy.ts`
- Create: `integrations/pi/gondolin/path-policy.test.ts`
- Modify: `scripts/ops/local-pi.sh`
- Modify: `tests/ops/test-local-pi.sh`
- Generated outside Git: `${STATE_ROOT}/safe/reports/<TREE_DIGEST>.json`
- Generated outside Git: `${SAFE_ACTIVATION_RECEIPTS}/<TREE_DIGEST>.json`

**Step 1: Write failing escape tests**

Zuerst wird das offizielle Beispiel aus Pi-Tag `v0.84.2` in ein temporäres Verzeichnis extrahiert. Ein statischer Reproduktionstest muss am Upstreamcode zeigen, dass `sandbox.netEnabled` fehlt und `toGuestPath()` absolute/`..`-Pfade nicht strikt ablehnt. Danach werden Tests gegen den noch fehlenden Repo-Fork geschrieben. Je ein Test für `read`, `write`, `edit`, `bash`, `grep`, `find`, `ls` versucht Zugriff außerhalb `/workspace`, darunter absoluter Pfad, relatives `..` und Symlinkescape. Zusätzlich liegen eine Marker-Extension im normalen Agentverzeichnis und eine in Projekt-`.pi`; beide dürfen nicht geladen werden. Das normale Tool `bash` und Pis `!`/`user_bash`-Pfad müssen beide VM-backed sein. DNS, UDP, TCP, HTTP(S), Redirects, SSH, LAN und Hostloopback müssen aus dem Gast scheitern.

**Step 2: Verify RED**

Run: `node --test integrations/pi/gondolin/path-policy.test.ts && bash scripts/checks/check-pi-safe.sh --contract-only`

Expected: FAIL oder Script fehlt.

**Step 3: Implement safe candidate build and acceptance**

Prüfe `qemu-system-aarch64`, Version und KVM-Schreibbarkeit. Auf diesem Host fehlt `/dev/kvm`, daher muss TCG als explizit protokollierter Modus praktisch booten; es darf keine KVM-Erfolgsmeldung geben. Der gehärtete Fork setzt zugleich `sandbox: { netEnabled: false }` und `createHttpHooks({ allowedHosts: [] })` in `VM.create`, behält eine VM-eigene `grep`-Implementierung und verwirft absolute Pfade außerhalb des Host-CWD, relative `..`-Escapes sowie Symlinkescapes. `image-registry.lock.json` pinnt das Registry-Manifest und das ARM64-Guestasset `alpine-base:0.2.0` mit den oben genannten Hashes; der Installer lädt und prüft beide vor dem ersten Offline-Boot.

`install-safe` baut den vollständigen Fork samt Dependencies und Assets unter `${GONDOLIN_ROOT}/.staging-0.12.0-${BASHPID}`. Vor dem Manifest kopiert es die bereits geprüften, versionierten Locks als reguläre nicht verlinkte Dateien nach `locks/runtime.lock.json` und `locks/image-registry.lock.json`; beide Bytes sind Teil des Tree-Digests und werden später durch Receipt und Bericht einzeln gebunden. Es erzeugt zuletzt ein internes `release-manifest.json` mit Package-, Lock-, Guestasset- und kanonischen Nutzdateihashes; der Tree-Digest umfasst alle Release-Nutzdateien, aber nicht dieses beschreibende Manifest. Seine NUL-getrennte Pfadliste wird mit `LC_ALL=C sort -z` byteweise geordnet; jede Datei wird per `sha256sum < "$entry"` gelesen und als `DIGEST NUL MODE NUL RELATIVE_PATH NUL` serialisiert. Jedes Task-12-Subcommand und `pi-safe` verwenden genau diesen Algorithmus. Aus Version und Digest entsteht der unveränderliche Releasepfad `${GONDOLIN_RELEASES}/0.12.0-${TREE_DIGEST}`. Der vollständige Stagingbaum wird atomisch dorthin umbenannt; ein identischer vorhandener Release muss bytegleich sein, sonst wird abgebrochen. Weder das interne Manifest noch ein vom Release mitgeliefertes `verification.json` dürfen `current` umschalten oder `pi-safe` freigeben.

`test --safe-candidate RELEASE` löst `RELEASE` ohne Symlinkescape direkt unter `${GONDOLIN_RELEASES}` auf, rechnet Tree-/Manifest-/Lock-/Guesthashes neu und testet exakt diesen Entry-Point. Der Operator startet dafür ausschließlich fest codierte interne Candidate-Invocations; er ruft nicht den öffentlichen `pi-safe`-Launcher mit Argumenten auf und übernimmt keine zusätzlichen Benutzerargumente in Pi-argv. Der Test beweist alle sieben Tools innerhalb `/workspace`, blockierte absolute, `..`- und Symlinkescapes, geblocktes Gastnetz sowie nicht geladene globale/projektlokale Extensions. Nur bei vollständig grünen Tests veröffentlicht er atomisch einen benutzereigenen Abnahmebericht `${STATE_ROOT}/safe/reports/${TREE_DIGEST}.json` mit Modus `0600`. Sein Kern besitzt exakt `schemaVersion: 1`, `status: "passed"`, `releasePath`, `treeSha256`, `releaseManifestSha256`, `runtimeLockSha256`, `imageRegistryLockSha256`, RFC3339-`completedAt` und Objekt `checks`; diese Werte binden den aktuellen Release und seine zwei Lockdateien, während die detaillierten Testergebnisse in `checks` verbleiben.

**Step 4: Add the explicit external activation receipt**

`activate-safe --apply --release RELEASE --report REPORT` ist eine separate, ausdrückliche Operatoraktion. Sie akzeptiert nur einen unveränderten direkten Release und einen benutzereigenen, privaten, bestandenen Bericht außerhalb des Releasebaums, prüft Tree, Manifest, die beiden Release-Lockdateien und sämtliche Berichtsdigests erneut und schreibt dann `${SAFE_ACTIVATION_RECEIPTS}/${TREE_DIGEST}.json` atomisch als reguläre Datei mit Modus `0600` in ein benutzereigenes `0700`-Verzeichnis. Die Quittung besitzt exakt diese bindenden Felder:

```json
{
  "schemaVersion": 1,
  "releasePath": "<resolved direct release path>",
  "treeSha256": "<64 lowercase hex>",
  "releaseManifestSha256": "<64 lowercase hex>",
  "runtimeLockSha256": "<64 lowercase hex>",
  "imageRegistryLockSha256": "<64 lowercase hex>",
  "acceptanceReportSha256": "<64 lowercase hex>",
  "acceptedByUid": 1000,
  "acceptedAt": "<UTC RFC3339>"
}
```

Die Platzhalter oben bezeichnen validierte Laufzeitwerte, keine im Repository zu speichernden Literale. Erst nachdem die Quittung dauerhaft geschrieben und erneut gelesen wurde, ersetzt ein relativer temporärer Symlink im selben `${GONDOLIN_ROOT}` `${GONDOLIN_CURRENT}` mit genau einem atomaren `rename(2)`/`mv -T`. Ein Crash davor lässt `current` unverändert; ein Crash danach trifft bereits auf die passende externe Quittung. Die vorherige Linkauflösung wird als Rollbackpointer protokolliert. Releases und Quittungen werden in diesem Task nicht gelöscht.

`pi-safe` verwirft jedes öffentliche Argument vor allen weiteren Prüfungen, löst bei argumentlosem interaktivem Aufruf `current` unter `${GONDOLIN_RELEASES}` auf, berechnet Tree- und Manifestsdigest bei jedem Start neu, prüft Besitz, Modus und alle Felder der externen Quittung und führt erst dann die feste interne Invocation `--no-approve --no-extensions -e ${GONDOLIN_ENTRYPOINT}` aus. Bei Release-, Receipt-, Gondolin- oder Policyfehler darf keine Hostoperation erfolgen. `rollback` darf den früheren `current`-Link nur wiederherstellen, wenn für dessen unveränderten Digest bereits eine passende externe Quittung existiert; es erzeugt niemals aus einem internen Manifest nachträglich Vertrauen. Weitere sichere Extensions oder argumentgesteuerte Safe-Aufrufe bleiben `#3367` vorbehalten.

**Step 5: Verify candidate, activate explicitly, then verify the active profile**

Run:

```bash
release="$(./scripts/ops/local-pi.sh install-safe --print-release)"
report="$(./scripts/ops/local-pi.sh test --safe-candidate "${release}" --print-report)"
./scripts/ops/local-pi.sh activate-safe --apply --release "${release}" --report "${report}"
./scripts/ops/local-pi.sh test --safe
```

`test --safe` verwendet ebenfalls nur die kontrollierte feste interne Invocation und gibt keine Operatorargumente an den öffentlichen Launcher weiter. Expected: alle Escape-, Netzwerk-, Receipt-, Zero-Args-/Injection- und Extension-Allowlisttests PASS. Vor `activate-safe` muss `pi-safe` trotz internem Manifest geschlossen bleiben. Andernfalls bleibt `pi-safe` deaktiviert und Phase A wird als teilweise blockiert dokumentiert; `pi-local` darf separat weiter funktionieren.

**Step 6: Commit**

```bash
git add integrations/pi/gondolin/index.ts integrations/pi/gondolin/package.json integrations/pi/gondolin/package-lock.json integrations/pi/gondolin/image-registry.lock.json integrations/pi/gondolin/path-policy.ts integrations/pi/gondolin/path-policy.test.ts scripts/checks/check-pi-safe.sh tests/ops/test-gondolin-upstream.sh tests/fixtures/local-pi/malicious-extension.ts tests/ops/test-local-pi.sh scripts/ops/local-pi.sh
git commit -m "test: enforce fail-closed Pi isolation"
```

## Task 13: Vollständige Verifikation, Review, Dokumentationsstatus und Push

**Files:**
- Modify: `integrations/pi/runtime.lock.json` (`verifiedAt`, tatsächlich aktiver llama commit, keine beweglichen Pins)
- Modify: `docs/3_reference/Local_Workstation_Inference.md` (gemessene Matrix/Status)
- Modify: `docs/3_reference/Local_Runtime_Consolidation_Inventory.md` (finale Entscheidungen)
- Modify: `CHANGELOG.md`

**Step 1: Run focused verification**

```bash
make local-pi-check
./scripts/ops/local-pi.sh status --json | jq -e '.safe.activationReceipt.status == "valid" or .safe.status == "not-activated"'
./scripts/ops/local-pi.sh test
./scripts/ops/local-pi.sh test --safe
docker compose -f deploy/compose/docker-compose.yml config --quiet
bash scripts/checks/check-local-runtime-consolidation.sh
git diff --check
```

**Step 2: Run proportional repository gates**

```bash
BASELINE_ROOT=${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri/local-pi-baselines/088f418ee340a41bd9298902de9af458ae8cac40
go test ./pkg/envcompose ./cmd/fluxibri/commands/...
make validate
make diff
make precommit
make -C deploy/k3s validate
make -C deploy/k3s diff
bash scripts/ops/audit_gdpr.sh
mkdocs build --strict --site-dir /tmp/fluxibri-local-pi-mkdocs-site
docker compose -f deploy/compose/docker-compose.yml config --quiet
```

Bekannte Baselinefehler werden nicht als neue Erfolge ausgegeben: Für jedes nicht-grüne Gate muss `scripts/checks/compare-local-pi-baseline.sh "${BASELINE_ROOT}" NAME -- COMMAND...` bei identischer Commandline und Task-0-Ausgangs-SHA beweisen, dass kein neuer normalisierter Fehlerfingerprint hinzugekommen ist. Der Comparator-MkDocs-Befehl bleibt dabei exakt `mkdocs build --strict --site-dir ${BASELINE_ROOT}/mkdocs-site`; der direkte, unabhängige MkDocs-Qualitätslauf oben schreibt ausschließlich nach `/tmp/fluxibri-local-pi-mkdocs-site` und niemals in den versiegelten Baum. Performance-Modell-Registry/Manifest-Drift, bereits fehlerhafte Kustomizations, Helm-Flag-Diff und nicht erreichbarer Cluster bleiben so klar getrennt. Neue lokale Prüfungen müssen vollständig grün sein.

**Step 3: Two-stage review**

Ein frischer Spec-Reviewer prüft die Umsetzung gegen Design und diesen Plan; offene Abweichungen gehen zurück an den Implementer. Danach prüft ein frischer Quality-Reviewer Shellsicherheit, Supply Chain, Idempotenz, Cleanup-Belege, Doku-DRY und Schutz vorhandener Änderungen. Nach Fixes jeweils erneut reviewen.

**Step 4: Update measured documentation and rerun gates after review fixes**

Nur tatsächlich bestandene Profile werden als `verified` markiert. CPU/Vulkan t/s, Prompt t/s, Cold-load, Peak RSS, MemAvailable, Swap und Safe-Modus werden mit Datum/Commit notiert. Blockierte Gondolin- oder Vulkanpfade bleiben sichtbar `blocked`, nicht implizit erfolgreich.

Danach werden sämtliche Befehle aus Step 1 und Step 2 erneut ausgeführt; nur dieser letzte Lauf ist der Abschlussnachweis.

**Step 5: Prove legacy retirement and rollback round-trip on the host**

Erst nach allen Gates und Reviews wird Host-Autostart konsolidiert:

```bash
./scripts/ops/local-pi.sh inventory-legacy
./scripts/ops/local-pi.sh retire-legacy --dry-run
./scripts/ops/local-pi.sh retire-legacy --apply
./scripts/ops/local-pi.sh status --json | jq -e '.legacy.retired == true or .legacy.detected == false'
./scripts/ops/local-pi.sh rollback --apply
./scripts/ops/local-pi.sh status --json | jq -e '.legacy.matchesOriginal == true'
./scripts/ops/local-pi.sh retire-legacy --apply
./scripts/ops/local-pi.sh start
./scripts/ops/local-pi.sh status --json | jq -e '.router.healthy == true and (.legacy.retired == true or .legacy.detected == false)'
```

Dabei wird nur ein inventarisierter, unverändert wiedergefundener Autostarteintrag deaktiviert. Der Alt-Harness selbst bleibt als Rückweg erhalten. Falls ein Safe-Release aktiv ist, umfasst der Round-trip zusätzlich `current`: Der vorherige Release darf nur bei bereits vorhandener, weiterhin gültiger externer Operatorquittung wieder aktiviert werden; fehlt sie, muss `pi-safe` sichtbar `not-activated` bleiben. `rollback` darf weder ein internes `release-manifest.json` noch ein `verification.json` in eine Quittung umdeuten. Scheitert ein Round-trip-Schritt, wird der ursprüngliche Autostartzustand wiederhergestellt und nicht committed/pushed, bis die Ursache geklärt ist.

**Step 6: Final commit and push**

```bash
git status --short
git add integrations/pi/runtime.lock.json docs/3_reference/Local_Workstation_Inference.md docs/3_reference/Local_Runtime_Consolidation_Inventory.md CHANGELOG.md
git diff --cached --name-only
git diff --cached --check
pre-commit run --files integrations/pi/runtime.lock.json docs/3_reference/Local_Workstation_Inference.md docs/3_reference/Local_Runtime_Consolidation_Inventory.md CHANGELOG.md
git commit -m "feat: deliver native local Pi inference stack"
git push origin feat/t14s-local-pi-stack
```

Vor dem Commit beweisen, dass `images/llama-cpp/build` nicht im Index steht. Keine Secrets, Modellbinärdateien, Session-JSONL oder hostgenerierten Settings committen.

## Separate Follow-on-Pläne

Diese Funktionen gehören ausdrücklich nicht in Phase A und erhalten nach Kernabnahme eigene Pläne:

1. Lokale SearXNG-Webextension mit JSON-Vertrag, Quellen und kontrolliertem Egress.
2. `pi-local-rag` und eingeschränktes `pi-sessions` nach Source Review/Versionpinning.
3. Lokale STT/TTS-Audiointegration mit eigenem Speicherlebenszyklus.
4. Migration des Compose-Appstacks vom Legacy-llama-box auf einen sicher erreichbaren nativen Adapter; erst danach Entfernung von Compose llama-box/LiteLLM.
5. Separater Cluster-/Backend-Konfigurations-Cleanup nur mit erreichbarem Cluster und Manifest-/Laufzeitbeleg.

## Plan-Selbstprüfung

- Jede neue ausführbare Funktion beginnt mit einem beobachteten RED-Test.
- Konfigurationsdateien werden durch statische Vertragsprüfungen abgedeckt.
- Alle Versionen, Integritäten, Größen und Checksummen sind konkret; kein Platzhalter und kein `latest` im Inferenzpfad.
- Local/Cluster, Agent/App und Host/Safe sind typkonsistent getrennt.
- Cleanup enthält Evidenz, Ersatz, Rückweg und Verifikation; keine aktive Clusterlöschung.
- Dokumente haben genau einen kanonischen Owner pro Thema und verlinken statt Defaults zu kopieren.
- Hostmutationen sind idempotent, XDG-basiert, secret-frei und rückrollbar.
- Der vorhandene ungetrackte Benutzerpfad und Configula bleiben außerhalb des Changesets.
