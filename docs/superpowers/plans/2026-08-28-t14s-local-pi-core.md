---
title: "T14s Local Pi Core Implementation Plan"
summary: "TDD-Plan für den kanonischen nativen Fluxibri-Workstation-Stack, sicheren Pi-Betrieb und belegten Rückbau ersetzter lokaler Artefakte."
updated: 2026-08-28
status: approved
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
DATA_ROOT=${XDG_DATA_HOME:-$HOME/.local/share}/fluxibri/pi
CACHE_ROOT=${XDG_CACHE_HOME:-$HOME/.cache}/fluxibri/pi
STATE_ROOT=${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri/pi
LLAMA_SRC=${CACHE_ROOT}/sources/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643
BUILD_DIR=${CACHE_ROOT}/build/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643-vulkan
LLAMA_INSTALL=${DATA_ROOT}/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643
LLAMA_SERVER=${LLAMA_INSTALL}/bin/llama-server
MODELS_DIR=${DATA_ROOT}/models/llama.cpp
PI_PREFIX=${DATA_ROOT}/pi/0.84.2
PI_BIN=${PI_PREFIX}/bin/pi
USER_BIN=${HOME}/.local/bin
LLAMA_LAUNCHER=${USER_BIN}/fluxibri-local-llama
PI_LOCAL_LAUNCHER=${USER_BIN}/pi-local
PI_SAFE_LAUNCHER=${USER_BIN}/pi-safe
LOCAL_AGENT_DIR=${HOME}/.pi/agent
LOCAL_SETTINGS=${LOCAL_AGENT_DIR}/settings.json
LOCAL_PROMPT=${LOCAL_AGENT_DIR}/APPEND_SYSTEM.md
SAFE_AGENT_DIR=${DATA_ROOT}/safe-agent
SAFE_SETTINGS=${SAFE_AGENT_DIR}/settings.json
GONDOLIN_ROOT=${DATA_ROOT}/gondolin
GONDOLIN_RELEASES=${GONDOLIN_ROOT}/releases
GONDOLIN_CURRENT=${GONDOLIN_ROOT}/current
GONDOLIN_ENTRYPOINT=${GONDOLIN_CURRENT}/index.ts
USER_UNIT=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/fluxibri-local-llama.service
LLAMA_BASE_URL=http://127.0.0.1:8080
```

`FLUXIBRI_LOCAL_LLAMA_HOST=127.0.0.1` und `FLUXIBRI_LOCAL_LLAMA_PORT=8080` sind harte Phase-A-Invarianten; jeder abweichende Wert wird vor einem Prozessstart verworfen. `FLUXIBRI_LOCAL_BUILD_JOBS=12`, `FLUXIBRI_LOCAL_DEVICE=none`, `FLUXIBRI_LOCAL_GPU_LAYERS=0`, `FLUXIBRI_LOCAL_BATCH_SIZE=2048` und `FLUXIBRI_LOCAL_UBATCH_SIZE=512` sind explizite Stable-Defaults. CPU ist die aktive Referenz; Vulkanwerte werden erst nach dem Sweep in die Hostkonfiguration geschrieben. Stable und Extended liegen typisiert in `config/local/pi-agent-profiles.json`; Extended ist bis zur bestandenen Lastprobe `enabled: false`.

## Commit- und Indexprotokoll

Vor jedem Commit werden ausschließlich die im Task genannten Pfade mit exakten Pathspecs gestaged, `git diff --cached --name-only` auf fremde Dateien geprüft, `images/llama-cpp/build` explizit ausgeschlossen, `git diff --cached --check` ausgeführt und die Pre-commit-Hooks auf genau diesen Pfaden gestartet. Zusätzlich werden die neun in Task 0 erfassten Pflichtgates erneut ausgeführt: Ein grünes Baselinegate muss grün bleiben; ein zuvor rotes Gate muss entweder grün werden oder `scripts/checks/compare-local-pi-baseline.sh /tmp/fluxibri-local-pi-baseline NAME -- COMMAND...` ohne neuen normalisierten Fehlerfingerprint bestehen. Exitcodes und aktuelle Logs werden am Commit vermerkt. Breite Befehle wie `git add -A`, `git add .` oder ein Verzeichnis-Pathspec sind verboten. Automatische Hook-Fixes werden erneut mit denselben exakten Dateipfaden gestaged.

## Task 0: Unveränderliche Repository-Baseline vor der ersten Implementierungsänderung erfassen

**Files:**
- Generate outside Git: `/tmp/fluxibri-local-pi-baseline/starting-sha`
- Generate outside Git: `/tmp/fluxibri-local-pi-baseline/{make-validate,make-diff,make-precommit,k3s-validate,k3s-diff,gdpr,mkdocs,go-local,compose-config}.{command,exit,log,sha256}`

**Step 1: Assert the isolated worktree starts clean**

Run: `git status --porcelain=v1`

Expected: keine Ausgabe. Die Benutzerdatei `images/llama-cpp/build` befindet sich nur im ursprünglichen Checkout und nicht im isolierten Worktree.

**Step 2: Capture exact commands, exit codes, raw logs and hashes**

In einer Bash mit `set -euo pipefail` wird `/tmp/fluxibri-local-pi-baseline` ausschließlich mit `mkdir` erzeugt; existiert es bereits, muss `starting-sha` exakt dem aktuellen `git rev-parse HEAD` entsprechen, andernfalls wird abgebrochen. Eine `capture_gate NAME COMMAND...`-Funktion speichert die mit `%q` serialisierte Commandline, Exitcode, vollständiges `stdout+stderr` und `sha256sum` des Logs. Jeder Prozess erhält `timeout --foreground 300s`.

Exakt diese Gates werden erfasst:

```text
make-validate              make validate
make-diff                  make diff
make-precommit             make precommit
k3s-validate               make -C deploy/k3s validate
k3s-diff                   make -C deploy/k3s diff
gdpr                       bash scripts/ops/audit_gdpr.sh
mkdocs                     mkdocs build --strict --site-dir /tmp/fluxibri-local-pi-baseline/mkdocs-site
go-local                   go test ./pkg/envcompose ./cmd/fluxibri/commands/...
compose-config             docker compose -f deploy/compose/docker-compose.yml config --quiet
```

Expected: der Snapshot bleibt außerhalb Git. Nicht-grüne bekannte Baselines werden mit ihrem wirklichen Exitcode festgehalten, nie in Erfolg umgedeutet.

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

Ein zweiter Test erzeugt Fixture-Baselines und beweist für `compare-local-pi-baseline.sh`: identischer Fehler besteht, weggefallener Fehler besteht, neue Fehlerzeile scheitert, geänderte Commandline scheitert, ursprünglich grünes Gate muss grün bleiben und fehlendes/anders gehashtes Starting-SHA scheitert.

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

Die Pi-Settings halten nur Upstream-Felder. Das lokale Profil setzt `defaultProvider: "llama.cpp"`, `defaultModel: "Qwen3.8-27B-UD-Q4_K_M"`, alle sieben `defaultTools`, Trust `ask`, `enableInstallTelemetry: false`, Provider-Retries `0` und Compaction 4096/8192. Das Safe-Profil setzt dieselben Provider-/Modell-/Toolwerte, Trust `never`, keine Packages/Extensions/Themes/Skills und dieselben Compactionwerte. Beide Launcher exportieren `LLAMA_BASE_URL=http://127.0.0.1:8080`, `PI_OFFLINE=1` und `PI_TELEMETRY=0`. Ein eigener Providerfallback wird nur ergänzt, wenn `/props` und `pi --list-models` die effektive Kontextgröße nachweislich falsch melden.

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
local-pi.sh rollback --dry-run           -> zeigt exakt Managed-Dateien und vorherigen Autostartzustand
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

Öffentliche Subcommands: `preflight`, `inventory-legacy`, `resolve-lock`, `install-deps`, `build-llama`, `download-model`, `install`, `start`, `stop`, `status`, `benchmark`, `test`, `retire-legacy`, `rollback`. Mutierende Befehle unterstützen `--dry-run`; nur `install-deps --apply` darf Root über `sudo apt-get` verlangen. `inventory-legacy` erfasst systemd-User-Units, User-Crontab und Desktop-Autostart mit Schema `{schemaVersion,capturedAt,host,entries:[{type,id,source,enabled,active,contentSha256}]}`. Es erzeugt `${STATE_ROOT}/legacy-autostart.json` atomisch mit Create-exclusive-Semantik und überschreibt bei späteren Läufen niemals den Originalzustand; es validiert nur dessen Host und Schema. `retire-legacy` kennt keine geratenen Unitnamen: Es darf ausschließlich einen inventarisierten, aktuell noch byteidentischen Eintrag deaktivieren. Dateien unter `/home/codeai/pi-agent` werden nie gelöscht. `rollback` stoppt/deaktiviert den neuen User-Service, restauriert nur eigene Backups, setzt einen von Fluxibri verwalteten Gondolin-`current`-Link auf den zuvor protokollierten verifizierten Release zurück und reaktiviert exakt den inventarisierten früheren Autostart.

Managed Files werden über temporäre Datei im Zielverzeichnis, `cmp`, Backup fremder Datei und atomisches `mv` installiert. Kein `eval`, kein `source` beliebiger Projektdateien, keine unbekannten Konfigurationskeys.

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
- Create: `integrations/pi/bin/fluxibri-local-llama`
- Create: `integrations/pi/bin/pi-local`
- Create: `integrations/pi/bin/pi-safe`
- Modify: `scripts/ops/local-pi.sh`
- Modify: `tests/ops/test-local-pi.sh`

**Step 1: Write failing router lifecycle tests**

Fake-`curl` liefert nacheinander `starting`, Modellliste, anderes geladenes Modell, `loading`, `loaded`. Assertions:

1. Router wird nur über `http://127.0.0.1:8080` angesprochen; jeder andere effektive Host wird vor dem Serviceaufruf verworfen.
2. `/models?reload=1` wird vor Load abgefragt.
3. Ein fremdes geladenes Modell wird zuerst über `/models/unload` entladen.
4. Exakt die gepinnte ID wird über `/models/load` geladen.
5. Pi startet erst nach `status.value == loaded`.
6. Timeout, inaktiver/fehlgeschlagener systemd-User-Service, fehlende ID und zweites geladenes Modell brechen mit unterschiedlicher Diagnose ab.

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-pi.sh router`

Expected: FAIL, Launcher fehlen.

**Step 3: Implement `fluxibri-local-llama`**

Der Launcher validiert, dass das Modelldirectory exakt das gepinnte aktive GGUF enthält, und führt ohne `--model` ausschließlich den Router aus:

```bash
exec "${LLAMA_SERVER}" \
  --host "${FLUXIBRI_LOCAL_LLAMA_HOST}" \
  --port "${FLUXIBRI_LOCAL_LLAMA_PORT}" \
  --models-dir "${MODELS_DIR}" \
  --no-models-autoload \
  --models-max 1 \
  --parallel 1 \
  --jinja \
  --ctx-size "${FLUXIBRI_LOCAL_CONTEXT_SIZE}" \
  --cache-type-k "${FLUXIBRI_LOCAL_K_CACHE}" \
  --cache-type-v "${FLUXIBRI_LOCAL_V_CACHE}" \
  --flash-attn "${FLUXIBRI_LOCAL_FLASH_ATTN}" \
  --device "${FLUXIBRI_LOCAL_DEVICE}" \
  --n-gpu-layers "${FLUXIBRI_LOCAL_GPU_LAYERS}"
```

Das lokale Router-Modell ist der Dateiname ohne `.gguf`: `Qwen3.8-27B-UD-Q4_K_M`. Threads, Batch/Ubatch und Backendwerte kommen aus derselben validierten Environment-Konfiguration. Kein `--server-tools all`; Pi steuert Tool-Calls.

**Step 4: Implement `pi-local`**

Der User-Service besitzt den Routerprozess. `pi-local` startet ihn bei Bedarf über `systemctl --user start`, prüft den Unitzustand und den tatsächlichen Socket ausschließlich auf `127.0.0.1:8080`, wartet auf Router-Health, führt Reload/Unload/Load/Poll aus und startet das gepinnte Pi-Binary mit `LLAMA_BASE_URL`, llama.cpp Provider/Modell sowie `PI_OFFLINE=1`. Project Trust bleibt aktiv. Argumente nach `--` werden bytegenau an Pi weitergereicht.

**Step 5: Implement fail-closed `pi-safe`**

In diesem Task ist `pi-safe` absichtlich nur ein fail-closed Gate: Es prüft eigenes leeres `PI_CODING_AGENT_DIR` und verlangt `${GONDOLIN_CURRENT}/verification.json`. Vor jedem Start löst es `current` ohne Symlinkescape auf, akzeptiert nur einen direkten Release unter `${GONDOLIN_RELEASES}` und prüft dort den Beleg. Dieser enthält Package-/Lock-/Guestasset-Hashes sowie den SHA-256 eines kanonisch sortierten Manifests aller übrigen Dateien im installierten Baum. `pi-safe` berechnet diesen Tree-Digest neu und vergleicht ihn konstantzeitnah; fehlender, fremd platzierter oder abweichender Beleg beendet sich mit `safe profile is not verified`. Erst Task 12 erzeugt und aktiviert einen vollständig geprüften Release. Zu keinem Zeitpunkt kann der noch ungehärtete Upstreamcode als Safe-Profil starten.

**Step 6: Verify GREEN**

Run: `bash tests/ops/test-local-pi.sh router && bash tests/ops/test-local-pi.sh safe`

Expected: PASS inklusive Call-Reihenfolge und No-Fallback-Nachweis.

**Step 7: Commit**

```bash
git add integrations/pi/bin/fluxibri-local-llama integrations/pi/bin/pi-local integrations/pi/bin/pi-safe scripts/ops/local-pi.sh tests/ops/test-local-pi.sh
git commit -m "feat: add deterministic local Pi launchers"
```

## Task 5: User-Service und Make-Schnittstelle integrieren

**Files:**
- Create: `infra/systemd/fluxibri-local-llama.service.in`
- Modify: `Makefile`
- Modify: `scripts/ops/README.md`
- Modify: `scripts/ops/local-pi.sh`
- Modify: `tests/ops/test-local-pi.sh`

**Step 1: Write failing integration tests**

Prüfen, dass das Unit-Template nur die Tokens `@CONFIG_FILE@`, `@LLAMA_LAUNCHER@`, `@DATA_ROOT@`, `@CACHE_ROOT@` und `@STATE_ROOT@` enthält. Der Installer ersetzt sie mit den vollständig aufgelösten XDG-Pfaden und lehnt Zeilenumbrüche/Steuerzeichen ab. Die gerenderte Unit liest exakt die aktive Configdatei, überschreibt Loopback nicht, stoppt sauber und erlaubt nur die notwendigen Schreibpfade. Make muss diese Ziele delegieren:

```text
local-pi-preflight local-pi-install local-pi-start local-pi-stop
local-pi-status local-pi-benchmark local-pi-test local-pi-check
```

**Step 2: Verify RED**

Run: `bash tests/ops/test-local-pi.sh service`

Expected: FAIL.

**Step 3: Add the unit and Make targets**

Die User-Unit verwendet `Restart=on-failure`, `KillSignal=SIGINT`, `TimeoutStopSec`, `NoNewPrivileges`, `PrivateTmp`, `ProtectSystem=strict`, `ProtectHome=read-only`, eine begrenzte `TasksMax` und gerenderte `ReadWritePaths`. Kein Systemservice, kein LAN-Bind, keine Secrets.

`local-pi.sh install` installiert Unit, Launcher, Settings und Prompt, führt `systemctl --user daemon-reload` aus und aktiviert den Dienst nur mit explizitem `--enable`.

**Step 4: Verify GREEN**

Run:

```bash
XDG_CONFIG_HOME="$(mktemp -d)/config" XDG_DATA_HOME="$(mktemp -d)/data" XDG_CACHE_HOME="$(mktemp -d)/cache" bash tests/ops/test-local-pi.sh service
make local-pi-check
```

Expected: Unit valide; alle statischen und Fixturetests PASS.

**Step 5: Commit**

```bash
git add infra/systemd/fluxibri-local-llama.service.in Makefile scripts/ops/README.md scripts/ops/local-pi.sh tests/ops/test-local-pi.sh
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
Local_Workstation_Inference enthält loopback, stable, extended, pi-local, pi-safe, rollback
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
- Performance: X1E CPU/Vulkan-Matrix, F16 V cache, 16K zuerst, keine ungeprüften Clusterwerte übertragen.
- Local-first: Daten lokal-by-default; explizite Websuche ist kontrollierter Egress und kein Offlineversprechen.

**Step 3: Verify GREEN**

Run:

```bash
bash scripts/checks/check-local-pi-assets.sh
mkdocs build --strict --site-dir /tmp/fluxibri-local-pi-baseline/mkdocs-site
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

Pi wird in einen staging Prefix installiert und erst nach `pi --version`, `pi --help` und dem gebündelten-CLI-Extension-Smoke atomisch aktiviert. Gondolin wird in diesem Task weder installiert noch aktiviert; `pi-safe` bleibt durch seinen fehlenden `.verified`-Marker geschlossen. Keine Lifecycle-Skripte laufen ohne explizite, quellengeprüfte Ausnahme.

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
router_loopback health model_count cold_load chat_completion
tool_read tool_write tool_edit tool_bash tool_grep tool_find tool_ls
tool_roundtrip no_tool_response session_resume session_tree manual_compaction auto_compaction
memory_floor swap_growth warm_runtime
```

**Step 2: Verify RED**

Run: `bash scripts/checks/check-local-pi-runtime.sh --contract-only`

Expected: FAIL oder Script fehlt.

**Step 3: Implement API and Pi acceptance harness**

Der Test arbeitet in einem temporären Gitrepo mit eindeutigem Marker und erzwingt jeden Tooltyp. Er liest Pi-JSON/JSONL statt Terminalfarben zu parsen. Ein Kaltstart stoppt den Dienst, startet Router, lädt exakt ein Modell und misst Zeit/RSS. Eine 12K-Input/1K-Output-Probe sowie ein 20-Turn-Agentlauf prüfen Auto-Compaction vor `contextWindow-reserveTokens`.

Akzeptanzgrenzen: mindestens 1.5 GiB `MemAvailable`, maximal 512 MiB zusätzliche Swapbelegung, nach Warmup im Mittel <1 MiB/s Swap-I/O, kein Exit 137, kein NaN/Parsermarker. 32K bleibt gesperrt, bis dieselben Grenzen separat bestehen.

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

**Step 1: Write failing escape tests**

Zuerst wird das offizielle Beispiel aus Pi-Tag `v0.84.2` in ein temporäres Verzeichnis extrahiert. Ein statischer Reproduktionstest muss am Upstreamcode zeigen, dass `sandbox.netEnabled` fehlt und `toGuestPath()` absolute/`..`-Pfade nicht strikt ablehnt. Danach werden Tests gegen den noch fehlenden Repo-Fork geschrieben. Je ein Test für `read`, `write`, `edit`, `bash`, `grep`, `find`, `ls` versucht Zugriff außerhalb `/workspace`, darunter absoluter Pfad, relatives `..` und Symlinkescape. Zusätzlich liegen eine Marker-Extension im normalen Agentverzeichnis und eine in Projekt-`.pi`; beide dürfen nicht geladen werden. Das normale Tool `bash` und Pis `!`/`user_bash`-Pfad müssen beide VM-backed sein. DNS, UDP, TCP, HTTP(S), Redirects, SSH, LAN und Hostloopback müssen aus dem Gast scheitern.

**Step 2: Verify RED**

Run: `node --test integrations/pi/gondolin/path-policy.test.ts && bash scripts/checks/check-pi-safe.sh --contract-only`

Expected: FAIL oder Script fehlt.

**Step 3: Implement safe acceptance**

Prüfe `qemu-system-aarch64`, Version und KVM-Schreibbarkeit. Auf diesem Host fehlt `/dev/kvm`, daher muss TCG als explizit protokollierter Modus praktisch booten; es darf keine KVM-Erfolgsmeldung geben. Der gehärtete Fork setzt zugleich `sandbox: { netEnabled: false }` und `createHttpHooks({ allowedHosts: [] })` in `VM.create`, behält eine VM-eigene `grep`-Implementierung und verwirft absolute Pfade außerhalb des Host-CWD, relative `..`-Escapes sowie Symlinkescapes. `image-registry.lock.json` pinnt das Registry-Manifest und das ARM64-Guestasset `alpine-base:0.2.0` mit den oben genannten Hashes; der Installer lädt und prüft beide vor dem ersten Offline-Boot.

Der Installer baut den vollständigen Fork samt Dependencies und Assets unter `${GONDOLIN_ROOT}/.staging-0.12.0-${BASHPID}`, testet exakt diesen Staging-Entry-Point und erzeugt darin zuletzt `verification.json` mit Package-/Lock-/Guest-/Testreport- und Tree-Digest. Aus Version und Digest entsteht ein unveränderlicher Releasepfad `${GONDOLIN_RELEASES}/0.12.0-${TREE_DIGEST}`. Erst wird der geprüfte Stagingbaum atomisch dorthin umbenannt; ein identischer vorhandener Release muss bytegleich sein, sonst wird abgebrochen. Danach erzeugt der Installer einen relativen temporären Symlink im selben `${GONDOLIN_ROOT}` und ersetzt `${GONDOLIN_CURRENT}` mit genau einem atomaren `rename(2)`/`mv -T` dieses Symlinks. Bis zu diesem letzten Rename zeigt `current` ohne Unterbrechung auf den vorigen verifizierten Release; ein Crash davor hinterlässt höchstens einen unreferenzierten neuen Release, nie einen fehlenden aktiven Baum. Die vorherige Linkauflösung wird als Rollbackpointer protokolliert, Releases werden in diesem Task nicht gelöscht. `pi-safe` löst `current` unter `${GONDOLIN_RELEASES}` auf, verifiziert denselben Digest bei jedem Start und führt dann `--no-approve --no-extensions -e ${GONDOLIN_ENTRYPOINT}` aus. Beweise, dass alle sieben Tools innerhalb `/workspace` funktionieren und außerhalb blockieren. Bei Gondolinfehler darf keine Hostoperation erfolgen.

**Step 4: Verify**

Run: `./scripts/ops/local-pi.sh test --safe`

Expected: alle Escape- und Extension-Allowlisttests PASS. Andernfalls bleibt `pi-safe` deaktiviert und Phase A wird als teilweise blockiert dokumentiert; `pi-local` darf separat weiter funktionieren.

**Step 5: Commit**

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
./scripts/ops/local-pi.sh status --json | jq -e .
./scripts/ops/local-pi.sh test
./scripts/ops/local-pi.sh test --safe
docker compose -f deploy/compose/docker-compose.yml config --quiet
bash scripts/checks/check-local-runtime-consolidation.sh
git diff --check
```

**Step 2: Run proportional repository gates**

```bash
go test ./pkg/envcompose ./cmd/fluxibri/commands/...
make validate
make diff
make precommit
make -C deploy/k3s validate
make -C deploy/k3s diff
bash scripts/ops/audit_gdpr.sh
mkdocs build --strict --site-dir /tmp/fluxibri-local-pi-baseline/mkdocs-site
docker compose -f deploy/compose/docker-compose.yml config --quiet
```

Bekannte Baselinefehler werden nicht als neue Erfolge ausgegeben: Für jedes nicht-grüne Gate muss der Task-1-Comparator bei identischer Commandline und Task-0-Ausgangs-SHA beweisen, dass kein neuer normalisierter Fehlerfingerprint hinzugekommen ist. Performance-Modell-Registry/Manifest-Drift, bereits fehlerhafte Kustomizations, Helm-Flag-Diff und nicht erreichbarer Cluster bleiben so klar getrennt. Neue lokale Prüfungen müssen vollständig grün sein.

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

Dabei wird nur ein inventarisierter, unverändert wiedergefundener Autostarteintrag deaktiviert. Der Alt-Harness selbst bleibt als Rückweg erhalten. Scheitert ein Round-trip-Schritt, wird der ursprüngliche Autostartzustand wiederhergestellt und nicht committed/pushed, bis die Ursache geklärt ist.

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
