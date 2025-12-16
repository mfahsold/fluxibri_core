# DNS Resilience for K3s Cluster

## Problem

K3s kann DNS-Traffic von Host-Nodes kapern, wenn LoadBalancer-Services auf Port 53 erstellt werden. Das führt zu:

1. **Henne-Ei-Problem**: CoreDNS kann nicht starten, weil es DNS braucht um Images zu pullen
2. **Node-Isolation**: Nodes verlieren DNS wenn Control Plane offline ist
3. **Host-DNS-Hijacking**: systemd-resolved wird umgangen

## Lösung: 3-Tier DNS Resilienz

```
┌─────────────────────────────────────────────────────────────┐
│  Tier 1: /etc/rancher/k3s/resolv.conf (Host-Level)          │
│  └─ Externe DNS Server als Fallback für Kubelet             │
├─────────────────────────────────────────────────────────────┤
│  Tier 2: NodeLocal DNSCache (Pod auf jeder Node)            │
│  └─ Lokales Caching, schnelle Antworten                     │
├─────────────────────────────────────────────────────────────┤
│  Tier 3: CoreDNS mit Health Checks                          │
│  └─ Cluster-weite DNS Auflösung mit Failover                │
└─────────────────────────────────────────────────────────────┘
```

## Quick Fix: Akutes DNS-Problem beheben

```bash
# Auf betroffener Node:
echo -e 'nameserver 8.8.8.8\nnameserver 1.1.1.1' | sudo tee /etc/rancher/k3s/resolv.conf

# Falls LoadBalancer Port 53 hijacked:
kubectl delete svc coredns-external -n kube-system
```

## Deployment

```bash
# Alle Nodes konfigurieren
./deploy-dns-resilience.sh all

# Nur resolv.conf deployen
./deploy-dns-resilience.sh resolv

# NodeLocal DNSCache installieren
./deploy-dns-resilience.sh nodelocaldns

# DNS auf allen Nodes testen
./deploy-dns-resilience.sh verify
```

## Dateien

| Datei | Beschreibung |
|-------|-------------|
| `resolv.conf.fallback` | Fallback DNS für `/etc/rancher/k3s/resolv.conf` |
| `nodelocaldns.yaml` | NodeLocal DNSCache DaemonSet |
| `deploy-dns-resilience.sh` | Deployment Script |

## Best Practices

### DO:
- ✅ Immer `/etc/rancher/k3s/resolv.conf` mit externen DNS konfigurieren
- ✅ NodeLocal DNSCache für Performance und Resilienz
- ✅ LoadBalancer Services für DNS auf dedizierte IPs beschränken

### DON'T:
- ❌ LoadBalancer Services mit `externalTrafficPolicy: Cluster` auf Port 53
- ❌ Node-IPs als LoadBalancer-IPs für DNS-Services
- ❌ Nur cluster-interne DNS ohne Fallback

## Troubleshooting

### DNS funktioniert nicht auf einer Node

```bash
# 1. Prüfen ob iptables DNS umleitet
sudo iptables -t nat -L -n | grep 'dpt:53'

# 2. Direkt externe DNS testen
dig google.com @8.8.8.8

# 3. Falls iptables umleitet, prüfen welcher Service
kubectl get svc -A | grep -E 'LoadBalancer.*53'

# 4. Problematischen Service löschen
kubectl delete svc <service-name> -n <namespace>
```

### CoreDNS startet nicht (ImagePullBackOff)

```bash
# 1. Node-DNS fixen
ssh codeai@<node> "echo 'nameserver 8.8.8.8' | sudo tee /etc/rancher/k3s/resolv.conf"

# 2. Pod löschen für Reschedule
kubectl delete pod -n kube-system -l k8s-app=kube-dns

# 3. Warten bis neuer Pod läuft
kubectl get pods -n kube-system -l k8s-app=kube-dns -w
```
