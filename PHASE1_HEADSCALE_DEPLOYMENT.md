# Phase 1: Headscale Deployment & External Access
**Status**: In Progress
**Updated**: 2025-11-28

## Ziel

Services im Cluster über **Headscale** (selbst-gehostet) von extern erreichbar machen.

## Voraussetzungen

- ✅ Kubernetes Cluster läuft (6 Nodes, K3s v1.33.5)
- ✅ Traefik Ingress Controller aktiv
- ✅ cert-manager installiert
- ✅ Deployment-Manifests erstellt (`infrastructure/kubernetes/headscale/`)

## Schritt 1: Passwort generieren

**Warum**: PostgreSQL und Headscale benötigen ein sicheres Passwort.

```bash
# Sicheres Passwort generieren
POSTGRES_PASSWORD=$(openssl rand -base64 32)
echo "Generated password (save this!): $POSTGRES_PASSWORD"

# Alternative: Manuell setzen
POSTGRES_PASSWORD="dein-sicheres-passwort-hier"
```

**⚠️ WICHTIG**: Speichere dieses Passwort, du brauchst es gleich!

## Schritt 2: Manifests mit Passwort aktualisieren

```bash
cd /home/matthias/fluxibri_core/infrastructure/kubernetes/headscale

# Passwort in postgres.yaml eintragen
sed -i "s/CHANGEME_GENERATE_SECURE_PASSWORD/$POSTGRES_PASSWORD/g" base/postgres.yaml

# Passwort in headscale-config.yaml eintragen
sed -i "s/CHANGEME_GENERATE_SECURE_PASSWORD/$POSTGRES_PASSWORD/g" base/headscale-config.yaml

# Verify
grep -n "POSTGRES_PASSWORD" base/postgres.yaml base/headscale-config.yaml
# Should show your password (not "CHANGEME_GENERATE_SECURE_PASSWORD")
```

## Schritt 3: Headscale deployen

```bash
# Deploy via kubectl
kubectl apply -k base/

# Alternativ: Deploy-Script nutzen
./deploy.sh
```

**Erwartete Ausgabe**:
```
namespace/headscale created
secret/headscale-db-credentials created
persistentvolumeclaim/headscale-db-pvc created
statefulset.apps/headscale-db created
service/headscale-db created
configmap/headscale-config created
configmap/headscale-acl created
persistentvolumeclaim/headscale-data-pvc created
deployment.apps/headscale created
service/headscale created
service/headscale-metrics created
ingress.networking.k8s.io/headscale-ingress created
```

## Schritt 4: Deployment verifizieren

```bash
# Pods prüfen
kubectl get pods -n headscale -w
# Warte bis beide READY sind (Ctrl+C zum Beenden)

# Services prüfen
kubectl get svc -n headscale

# Ingress prüfen
kubectl get ingress -n headscale

# Logs checken
kubectl logs -n headscale deployment/headscale -f
# Erwarte: "HTTP server listening on :8080"
```

**Troubleshooting**:
- Wenn `headscale-db` nicht startet: `kubectl describe pod -n headscale <pod-name>`
- Wenn `headscale` nicht startet: Passwort-Mismatch? Überprüfe Secrets.

## Schritt 5: Ersten User erstellen

```bash
# Shell im Headscale-Pod öffnen
kubectl exec -n headscale -it deployment/headscale -- sh

# User erstellen
headscale users create fluxibri

# Verify
headscale users list
# Erwarte: ID | Name | Created
#          1  | fluxibri | ...

# Exit
exit
```

## Schritt 6: Pre-Authentication Key generieren

```bash
# Key erstellen (24h gültig, wiederverwendbar)
kubectl exec -n headscale -it deployment/headscale -- \
  headscale preauthkeys create --user fluxibri --reusable --expiration 24h

# Erwarte:
# Key: xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

**⚠️ WICHTIG**: Kopiere diesen Key, du brauchst ihn für jeden Node!

## Schritt 7: Ersten Node verbinden (Control Plane)

**Auf raspillm8850 (192.168.1.12)**:

```bash
# SSH zum Control Plane Node
ssh matthias@192.168.1.12

# Tailscale-Client installieren (kompatibel mit Headscale)
curl -fsSL https://tailscale.com/install.sh | sh

# Mit Headscale verbinden + Subnet routing
sudo tailscale up \
  --login-server=https://headscale.fluxibri.lan \
  --authkey=DEIN_PREAUTH_KEY_HIER \
  --advertise-routes=192.168.1.0/24

# Status prüfen
tailscale status
# Erwarte: IP-Adresse im 100.64.0.0/10 Bereich

# Logout
exit
```

## Schritt 8: Route genehmigen

**Zurück auf deinem Laptop**:

```bash
# Routes anzeigen
kubectl exec -n headscale -it deployment/headscale -- \
  headscale routes list

# Erwarte:
# ID | Node | Route | Enabled
# 1  | raspillm8850 | 192.168.1.0/24 | false

# Route aktivieren
kubectl exec -n headscale -it deployment/headscale -- \
  headscale routes enable -r 1

# Verify
kubectl exec -n headscale -it deployment/headscale -- \
  headscale routes list
# "Enabled" sollte jetzt "true" sein
```

## Schritt 9: ThinkPad mit Headscale verbinden

**Auf deinem ThinkPad**:

```bash
# Tailscale-Client sollte bereits installiert sein
# Falls nicht:
# curl -fsSL https://tailscale.com/install.sh | sh

# Von Tailscale zu Headscale wechseln
sudo tailscale logout  # Trennt von Tailscale.com

# Mit Headscale verbinden
sudo tailscale up \
  --login-server=https://headscale.fluxibri.lan \
  --authkey=DEIN_PREAUTH_KEY_HIER

# Status prüfen
tailscale status
# Erwarte: Liste aller verbundenen Nodes inkl. raspillm8850

# Test: Ping zum Control Plane Node
ping 100.64.0.1  # (IP kann variieren, siehe tailscale status)

# Test: Zugriff auf Cluster-Services
curl http://192.168.1.12  # Via Subnet Route!
```

## Schritt 10: Weitere Nodes verbinden (optional)

**Für jeden weiteren Cluster-Node wiederholen**:

```bash
# SSH zum Node
ssh matthias@192.168.1.X

# Tailscale installieren
curl -fsSL https://tailscale.com/install.sh | sh

# Mit Headscale verbinden
sudo tailscale up \
  --login-server=https://headscale.fluxibri.lan \
  --authkey=DEIN_PREAUTH_KEY_HIER

# Verify
tailscale status

exit
```

## Schritt 11: Externen Zugriff testen

**Von deinem ThinkPad (oder remote)**:

```bash
# Test 1: Cluster-Services via Subnet Route
curl http://192.168.1.12  # Control Plane direkt
curl http://openwebui.fluxibri.lan  # Via Ingress
curl http://grafana.fluxibri.lan

# Test 2: Headscale selbst
curl https://headscale.fluxibri.lan/health
# Erwarte: {"status":"ok"}

# Test 3: kubectl (wenn kubeconfig richtig konfiguriert)
kubectl get nodes
# Sollte alle 6 Nodes zeigen
```

## Schritt 12: DNS-Integration (optional, erweitert)

**MagicDNS in Headscale aktivieren**:

Headscale hat bereits `magic_dns: true` in der Config. Nodes sollten automatisch unter `<nodename>.fluxibri.headscale` erreichbar sein.

**Test**:
```bash
ping raspillm8850.fluxibri.headscale
ping matthias-thinkpad-t14s-gen-6.fluxibri.headscale
```

Wenn das nicht funktioniert, überprüfe die DNS-Config in Headscale.

## ✅ Erfolgskriterien

- [ ] Headscale-Pods laufen stabil
- [ ] raspillm8850 (Control Plane) mit Headscale verbunden
- [ ] Subnet Route 192.168.1.0/24 aktiv
- [ ] ThinkPad kann Cluster-Services erreichen (von überall)
- [ ] Alle anderen Nodes optional verbunden
- [ ] MagicDNS funktioniert (optional)

## 📊 Aktueller Status

| Schritt | Status | Notizen |
|---------|--------|---------|
| 1. Passwort generieren | ⏳ Pending | Bereit zum Ausführen |
| 2. Manifests updaten | ⏳ Pending | - |
| 3. Headscale deployen | ⏳ Pending | - |
| 4. Deployment verifizieren | ⏳ Pending | - |
| 5. User erstellen | ⏳ Pending | - |
| 6. PreAuth Key generieren | ⏳ Pending | - |
| 7. Control Plane verbinden | ⏳ Pending | - |
| 8. Route genehmigen | ⏳ Pending | - |
| 9. ThinkPad verbinden | ⏳ Pending | - |
| 10. Weitere Nodes | ⏳ Optional | - |
| 11. Externen Zugriff testen | ⏳ Pending | - |
| 12. DNS-Integration | ⏳ Optional | - |

## 🔧 Troubleshooting

### Problem: Headscale-Pod startet nicht

```bash
# Logs prüfen
kubectl logs -n headscale deployment/headscale --tail=100

# Häufige Fehler:
# - "connection refused" → PostgreSQL noch nicht bereit
# - "authentication failed" → Passwort-Mismatch
# - "bind: address already in use" → Port-Konflikt
```

**Lösung**: Warte auf PostgreSQL oder überprüfe Passwörter.

### Problem: tailscale up schlägt fehl

```bash
# Fehler: "login server not reachable"
# Lösung: Prüfe, ob headscale.fluxibri.lan im DNS auflösbar ist

# Lokal testen:
curl https://headscale.fluxibri.lan/health

# Falls nicht erreichbar:
# 1. Prüfe Ingress
kubectl get ingress -n headscale headscale-ingress -o yaml

# 2. Prüfe DNS oder nutze IP direkt
sudo tailscale up --login-server=http://192.168.1.12:INGRESS_PORT
```

### Problem: Subnet Route funktioniert nicht

```bash
# Route ist "enabled" aber Ping schlägt fehl
# 1. IP-Forwarding auf Control Plane prüfen
ssh matthias@192.168.1.12
sysctl net.ipv4.ip_forward
# Sollte "1" sein

# Falls nicht:
sudo sysctl -w net.ipv4.ip_forward=1
sudo sysctl -w net.ipv6.conf.all.forwarding=1

# Persistent machen:
echo 'net.ipv4.ip_forward = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf
echo 'net.ipv6.conf.all.forwarding = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf
sudo sysctl -p /etc/sysctl.d/99-tailscale.conf
```

## 📚 Nächste Schritte (nach Phase 1)

- **Phase 2**: Cluster Services stabilisieren
  - Immich CrashLoopBackOff beheben
  - Service-Health monitoring
  - Backup-Strategie

- **Phase 3**: Solar Integration & Energy Scheduler
  - Solar-Anlage identifizieren
  - Integration implementieren
  - Energy Scheduler aktivieren

## 📝 Dokumentation aktualisieren

Nach erfolgreichem Deployment:

- [ ] `infrastructure/kubernetes/headscale/README.md` - Status auf "Production" setzen
- [ ] `docs/2_how-to/ops/Headscale_Setup.md` - Detaillierte Anleitung für Kunden erstellen
- [ ] `products/self-service/installation-guide/05-networking.md` - Headscale-Kapitel hinzufügen
- [ ] `CHANGELOG.md` - Entry hinzufügen
- [ ] `CORE_SERVICES.md` - Headscale-Status auf ✅ setzen

## 🎯 Bereit zum Starten!

Wenn du bereit bist, führe die Kommandos Schritt für Schritt aus. Ich begleite dich und helfe bei Problemen!
