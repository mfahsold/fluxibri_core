---
title: "Fluxibri Cluster IaC Bootstrap Plan"
summary: "Pragmatisches Dev-Setup heute, klarer Pfad zu SOTA-prod mit Secrets-Härtung"
updated: 2026-08-30
---

## Ziel
Ein reproduzierbares, heterogenes (arm64/amd64/GPU) Cluster-Bootstrap-Verfahren, das
- heute für Dev schnell anwendbar ist (Secrets unverschlüsselt, aber nicht im Repo),
- morgen auf SOTA-prod (SOPS/age gewählt, SealedSecrets bleibt Fallback) gehärtet werden kann,
- allein mit `make` + `kubectl apply -k` läuft.

## Architektur-Bausteine (Soll)
- **Single Source of Truth:** `deploy/k3s/config-global.yaml` (Registry, Nodes, Labels, Storage, Ports, Tiers).
- **Build-Infrastruktur:** Distributed Buildx Builder über SSH (`scripts/setup-distributed-buildkit.sh`) mit Passwordless SSH + Docker auf allen Nodes.
- **Namespaces/CRDs:** eigenes Kustomize-Paket, das alle Namespaces + CRDs (Traefik, Monitoring, evtl. Device-Plugins) vorgreift.
- **Overlays nach Arch/GPU:** Kustomize-Patches für `arm64`, `amd64`, `nvidia`, `amd`, `adreno` (nur nodeSelector/tolerations/resources; keine Manifest-Duplikate).
- **Bootstrap-Target:** `make bootstrap-full` → registries.yaml → Labels/Taints → Device-Plugins → Namespaces/CRDs → Core (Netz/Storage/Traefik) → IaC-Jobs → Apps/llama.cpp → Secrets.
- **Secrets-Flow:**
  - **Dev:** unverschlüsselte Files unter `secrets/dev/` (gitignored), apply via `make secrets-apply-dev`.
  - **Prod-Pfad:** SOPS+age (Standard) unter `secrets/prod/` (tracked, verschlüsselt), apply via `make secrets-apply-prod`. SealedSecrets bleibt Fallback-Option.
- **Validation:** `make -C deploy/k3s validate` (dry-run) + `kubectl diff -k` optional, Smoke-Tests nach Deploy.

## Konkrete Gaps & Maßnahmen
- **Registries:** Script/Make-Target, das `deploy/k3s/core/system/registries.yaml` auf alle Nodes pusht + k3s/k3s-agent neu startet.
- **Build Pool:** Passwordless SSH + Docker auf allen Nodes sicherstellen; Buildx-Builder automatisch aus `CLUSTER_STATE.md` aktualisieren.
- **Labels/Taints:** Aus `config-global.yaml` generieren (arch/gpu/tier). Heute hart verdrahtet im Makefile → umstellen auf Daten aus config-global.
- **Device-Plugins:** Optional nach GPU-Typ (nvidia/amd/adreno) per Flag aus config-global.
- **Namespaces/CRDs:** Sicherstellen, dass vor Core/Apps alle Namespaces und Traefik/Monitoring-CRDs angewendet werden.
- **Storage:** StorageClasses/PVC-Templates aus config-global referenzieren (local-path, nfs-client, fast/ssd).
- **Secrets:** Standardisieren auf `fluxibri-wildcard-tls` + Minimal-Secret-Katalog (registry, TLS, app creds). Dev: local apply, Prod: verschlüsselt.
- **CI:** YAML-Validation (`make -C deploy/k3s validate`) in CI; kein Decrypt in CI (nur Struktur-Checks).

## Geplanter Makefile-Zuschnitt (Skizze)
- `bootstrap-full`: `registries` → `labels` → `gpu-support` → `namespaces-crds` → `deploy-core` → `deploy-iac` → `deploy-apps` → optional `deploy-llama-box` → `secrets-apply-dev` (oder prod) → `status` → `smoke-llama-box`.
- `registries`: verteilt registries.yaml + restart k3s/k3s-agent.
- `labels`: generiert Labels/Taints aus config-global.
- `namespaces-crds`: Kustomize für Namespaces + CRDs.
- `secrets-apply-dev`: liest `secrets/dev/*.yaml` (gitignored) und `kubectl apply -f`.
- `secrets-apply-prod`: placeholder für SOPS/SealedSecrets (später).

## Dev vs Prod Secrets (Entscheidung getroffen)

- **Kurzfristig Dev:** Plain YAML unter `secrets/dev/` (gitignored), manueller Füllvorgang.
- **Prod-Pfad (gesetzt):** SOPS+age (Keys off-cluster, gitfreundlich). SealedSecrets bleibt als einfache Alternative dokumentiert, aber nicht Standard.

## Nächste Schritte

1) Makefile erweitern: `bootstrap-full`, `registries`, `namespaces-crds`, `secrets-apply-dev`/`secrets-apply-prod`, Labels aus config-global.
1b) Build-Pool-Target: `buildkit-setup` (SSH-Keys + Docker-Check + Buildx Refresh).
2) Kustomize-Bausteine:
   - `core/namespaces/` + `core/crds/` (falls nötig) als Vorstufe.
   - Overlays `overlays/arm64`, `overlays/amd64`, `overlays/gpu-{nvidia,amd,adreno}`.
3) Secrets-Struktur anlegen: `secrets/dev/.gitignore` + Beispiel-Template + prod/README (SOPS+age).
4) CI: YAML-Validation-Job (kein Secret-Decryption in CI).

## Offene Punkte

- Brauchen wir zusätzliche Cluster-spezifische CRDs (Tekton/Prom Operator)? Falls ja, in `core/crds/` vorziehen.
- Registry-Auth nötig? Falls ja, secret aufnehmen in dev/prod Katalog.

---

**Status:** SOPS+age als Standard gesetzt; Dev/Prod-Secret-Struktur und Makefile-Targets angelegt. Offene Arbeiten: Labels aus config-global ableiten, namespaces/crds overlays entscheiden, CI-Check ergänzen.
