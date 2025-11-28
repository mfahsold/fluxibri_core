# Fluxibri Cluster & Network Status
**Stand**: 2025-11-28

## 🎯 Ziel
Services im Netzwerk über **Headscale** (statt Tailscale) stabil und selbst-gehostet verfügbar machen.

## 📊 Aktueller Status

### Cluster-Nodes (K3s v1.33.5)
| Node | IP | Arch | Status | Role |
|------|-----|------|--------|------|
| raspillm8850 | 192.168.1.12 | ARM (RPi) | ✅ Ready | Control Plane |
| codeaijetson-desktop | 192.168.1.15 | ARM (Jetson) | ✅ Ready | Worker (GPU) |
| codeai-fluxibriserver | 192.168.1.16 | x86_64 | ✅ Ready | Worker |
| pi-worker-1 | 192.168.1.17 | ARM (RPi) | ✅ Ready | Worker |
| matthias-thinkpad-t14s-gen-6 | 192.168.1.237 | x86_64 | ✅ Ready | Worker |
| codeai-worker-amd64 | 192.168.1.37 | x86_64 | ✅ Ready | Worker |

**Heterogenes Cluster**: ✅ Mix aus ARM/x86, CPU/GPU - ideal für Energy-Scheduler!

### Laufende Services (Auswahl)
| Service | Namespace | Ingress | Status |
|---------|-----------|---------|--------|
| Open WebUI | kubeai-system | openwebui.fluxibri.lan | ✅ Running |
| n8n | kubeai-system | n8n.fluxibri.lan | ✅ Running |
| ComfyUI | kubeai-system | comfyui.fluxibri.lan | ✅ Running |
| SearXNG | default | searxng.fluxibri.lan | ✅ Running |
| Grafana | monitoring | grafana.fluxibri.lan | ✅ Running |
| Prometheus | monitoring | prometheus.fluxibri.lan | ✅ Running |
| KubeAI | kubeai-system | kubeai.fluxibri.lan | ✅ Running |
| Immich Server | immich | - | ⚠️ CrashLoopBackOff |

**KI-Stack**: ✅ Komplett (Open WebUI, n8n, ComfyUI, SearXNG) ← genau wie im Konzept!

### Netzwerk-Setup
- **Ingress Controller**: Traefik (LoadBalancer auf allen Nodes)
- **DNS**: CoreDNS + External LoadBalancer
- **Domain**: `*.fluxibri.lan` (lokales LAN)
- **Fallback**: `*.nip.io` (für IP-basierte Namen)
- **Load Balancer**: K3s ServiceLB (svclb)

### VPN-Status
- ✅ **Tailscale läuft**: ThinkPad ist verbunden (100.109.201.99)
- ⚠️ **Headscale**: Noch nicht implementiert
- 📄 **Dokumentation**: Tailscale-Migrationspläne vorhanden

## 🎯 Problem & Lösung

### Problem
**Tailscale** ist kommerziell und widerspricht dem Fluxibri-Prinzip der digitalen Souveränität:
- ❌ Kontrollserver bei Tailscale Inc. (USA)
- ❌ Abhängigkeit von externem Dienst
- ❌ Nicht im Einklang mit "datensouverän, Open Source, unabhängig"

### Lösung: Headscale
**Headscale** ist der selbst-gehostete, Open-Source Koordinationsserver:
- ✅ **Kompatibel** mit Tailscale-Clients (WireGuard-basiert)
- ✅ **Selbst-gehostet** auf eurem Cluster
- ✅ **Open Source** (BSD-3-Clause)
- ✅ **Datensouverän** - kein Datenabfluss

## 🚀 Aktionsplan: Headscale-Migration

### Phase 1: Headscale-Server aufsetzen (Priority: HOCH)
**Ziel**: Eigener Koordinationsserver im Cluster

1. **Headscale via Helm deployen**
   ```bash
   helm repo add headscale https://headscale.github.io/headscale
   helm install headscale headscale/headscale \
     --namespace headscale --create-namespace \
     --set ingress.enabled=true \
     --set ingress.hosts[0].host=headscale.fluxibri.lan
   ```

2. **Persistente Datenbank** einrichten (SQLite oder PostgreSQL)
   - Empfohlung: PostgreSQL für Production-Reife

3. **HTTPS-Zertifikate** via cert-manager
   - Let's Encrypt für öffentlich erreichbare Instanz
   - Oder selbstsigniert für rein internes Setup

**Deliverable**: `headscale.fluxibri.lan` erreichbar

### Phase 2: Nodes migrieren (Priority: HOCH)
**Ziel**: Alle Cluster-Nodes mit Headscale verbinden

1. **Headscale-Client auf allen Nodes installieren**
   ```bash
   # Auf jedem Node
   curl -fsSL https://tailscale.com/install.sh | sh

   # Mit eigenem Headscale-Server verbinden
   tailscale up --login-server=https://headscale.fluxibri.lan
   ```

2. **Subnet-Router konfigurieren** (auf Control Plane Node)
   ```bash
   tailscale up --login-server=https://headscale.fluxibri.lan \
     --advertise-routes=192.168.1.0/24
   ```

3. **MagicDNS konfigurieren**
   - Headscale-eigene DNS-Namen
   - Integration mit CoreDNS

**Deliverable**: Alle Nodes im Headscale-Netz

### Phase 3: Service-Discovery & DNS (Priority: MITTEL)
**Ziel**: Services über Headscale-Namen erreichbar

1. **Headscale-DNS mit CoreDNS integrieren**
   - Forward-Zone für `*.headscale.net`
   - Split-DNS für lokales LAN

2. **Ingress-Controller anpassen**
   - Traefik auch auf Headscale-IPs lauschen lassen
   - Alternative: Separate Ingress-Klasse

3. **Service-Mesh evaluieren** (optional)
   - Cilium oder Linkerd für erweiterte Netzwerk-Features

**Deliverable**: `openwebui.headscale.fluxibri.lan` funktioniert

### Phase 4: Remote Access & Client-Setup (Priority: MITTEL)
**Ziel**: Externe Zugriffe über Headscale

1. **Client-Setup-Guide** erstellen
   - Für Windows/Mac/Linux/Mobile
   - Angepasst an Headscale (statt Tailscale-Login)

2. **Pre-Auth Keys** generieren
   - Für einfaches Onboarding neuer Clients

3. **ACL-Regeln** definieren
   - Wer darf auf welche Services zugreifen?
   - Zero-Trust-Modell

**Deliverable**: Remote-Zugriff ohne VPN-Config-Dateien

### Phase 5: Monitoring & Stabilität (Priority: HOCH)
**Ziel**: Netzwerk-Stabilität sicherstellen

1. **Headscale-Metriken** in Prometheus
   - Connected Nodes
   - Traffic Statistics
   - Connection Health

2. **Grafana-Dashboard** erstellen
   - Headscale-Status
   - Node-Connectivity
   - Service-Erreichbarkeit

3. **Alerting** einrichten
   - Node disconnected
   - Service unreachable
   - Certificate expiry

**Deliverable**: Monitoring-Dashboard für Netzwerk-Health

## 📝 Sofort-Aktionen (Heute/Diese Woche)

### 1. Headscale-Server deployen
```bash
# Namespace erstellen
kubectl create namespace headscale

# PostgreSQL für Headscale
kubectl apply -f - <<EOF
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: headscale-db
  namespace: headscale
spec:
  serviceName: headscale-db
  replicas: 1
  selector:
    matchLabels:
      app: headscale-db
  template:
    metadata:
      labels:
        app: headscale-db
    spec:
      containers:
      - name: postgres
        image: postgres:16-alpine
        env:
        - name: POSTGRES_DB
          value: headscale
        - name: POSTGRES_USER
          value: headscale
        - name: POSTGRES_PASSWORD
          value: CHANGEME  # TODO: Aus Secret
        ports:
        - containerPort: 5432
        volumeMounts:
        - name: data
          mountPath: /var/lib/postgresql/data
  volumeClaimTemplates:
  - metadata:
      name: data
    spec:
      accessModes: ["ReadWriteOnce"]
      resources:
        requests:
          storage: 10Gi
---
apiVersion: v1
kind: Service
metadata:
  name: headscale-db
  namespace: headscale
spec:
  clusterIP: None
  selector:
    app: headscale-db
  ports:
  - port: 5432
EOF

# Headscale selbst (via Helm oder Manifest)
# TODO: Detailliertes Deployment-Manifest erstellen
```

### 2. Proof-of-Concept: Ein Node verbinden
```bash
# Auf raspillm8850 (Control Plane)
ssh matthias@192.168.1.12

# Headscale-Client installieren (nutzt Tailscale-Binary)
curl -fsSL https://tailscale.com/install.sh | sh

# Mit eigenem Headscale verbinden
sudo tailscale up --login-server=https://headscale.fluxibri.lan \
  --advertise-routes=192.168.1.0/24

# Status prüfen
tailscale status
```

### 3. Dokumentation aktualisieren
- Migration-Guide: Tailscale → Headscale
- Setup-Guide für Headscale-Server
- Client-Setup-Anleitung (angepasst)

## 📚 Ressourcen

### Headscale-Dokumentation
- **Offizielle Docs**: https://headscale.net/
- **GitHub**: https://github.com/juanfont/headscale
- **Helm Chart**: https://github.com/headscale/headscale/tree/main/helm

### Integration mit Fluxibri
- **Self-Service**: Headscale-Setup-Guide in `products/self-service/`
- **Assisted**: Remote-Support für Headscale-Setup
- **Turnkey**: Headscale pre-configured

### Kubernetes-Integration
- **Operator**: https://github.com/headscale/headscale-operator (experimental)
- **Service Mesh**: Cilium mit WireGuard-Encryption

## 🎯 Erfolgskriterien

- [ ] Headscale-Server läuft stabil im Cluster
- [ ] Alle 6 Nodes sind mit Headscale verbunden
- [ ] Services erreichbar über `*.fluxibri.lan` (lokal) UND über Headscale (remote)
- [ ] ThinkPad kann remote auf alle Services zugreifen (ohne WireGuard)
- [ ] Monitoring zeigt "all green"
- [ ] Dokumentation ist vollständig

## 🔧 Nächste Schritte - Konkret

**Was soll ich als nächstes tun?**

1. **Headscale-Deployment-Manifests erstellen** (PostgreSQL + Headscale + Ingress)?
2. **Proof-of-Concept durchführen** (ein Node verbinden)?
3. **Migration-Script schreiben** (automatisierte Migration aller Nodes)?
4. **Dokumentation in products/self-service** schreiben?

Oder etwas anderes priorisieren?
