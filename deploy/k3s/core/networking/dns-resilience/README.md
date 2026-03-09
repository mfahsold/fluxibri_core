---
title: "DNS Resilience Runbook"
summary: "Keep K3s nodes online even when CoreDNS or kube-apiserver are unhealthy."
updated: 2026-03-09
---

# DNS Resilience for K3s Cluster

## Zielbild (SOTA)
- **Host-Fallback**: `/etc/rancher/k3s/resolv.conf` zeigt immer auf externe Resolver (8.8.8.8, 1.1.1.1 und optional den lokalen LAN-Gateway) → Nodes behalten Internet auch wenn CoreDNS tot ist.
- **NodeLocal DNSCache**: Läuft auf jeder Node, *iptables-redirects eingeschaltet*, forwardet `.` zuerst nach extern und erst dann zum Cluster-DNS → Pods verlieren Internet nicht mehr, wenn CoreDNS hängt.
- **CoreDNS Custom**: Zusätzlicher Upstream-Forward mit Health-Checks → CoreDNS selbst fällt bei Upstream-Problemen weich nach außen.
- **Keine DNS-Hijacks**: Keine LoadBalancer-Services auf Port 53 ohne dedizierte IP; `coredns-external` bleibt gelöscht.

## Komponenten
- `resolv.conf.fallback` → Host-Level Fallback für kubelet und Pods.
- `nodelocaldns.yaml` → NodeLocal DNSCache mit iptables-Redirect + External-First Forwarding.
- `coredns-custom-config.yaml` → CoreDNS-Healthchecks + Upstream-Fallback.
- `deploy-dns-resilience.sh` → End-to-End Deployment/Verify.

## Deployment (All Nodes)
```bash
# 1) Host-Fallback setzen
./deploy-dns-resilience.sh resolv

# 2) NodeLocal + iptables ausrollen (pods nutzen lokalen Cache + externen Fallback)
./deploy-dns-resilience.sh nodelocaldns

# 3) Smoke-Test
./deploy-dns-resilience.sh verify
```

The deployment script now resolves nodes and SSH users from `deploy/k3s/config-global.yaml`. The Jetson exception is handled automatically.

## Verifikation (inkl. CoreDNS-Ausfall-Test)
```bash
# Auf einer Node: sicherstellen, dass Host-Fallback aktiv ist
ssh codeai@192.168.1.12 "cat /etc/rancher/k3s/resolv.conf"

# Cluster: sicherstellen, dass NodeLocal iptables aktiv ist
sudo iptables -t nat -L -n | grep 169.254.20.10

# Pods sollten Internet behalten, auch wenn CoreDNS stoppt:
kubectl -n kube-system scale deploy coredns --replicas=0
kubectl -n kube-system exec -it <pod> -- nslookup fluxibri.de 169.254.20.10
kubectl -n kube-system exec -it <pod> -- curl -I https://google.com
kubectl -n kube-system scale deploy coredns --replicas=2  # wieder hochfahren

# Schnellcheck (skriptbasiert)
./deploy-dns-resilience.sh verify   # prüft resolv.conf + iptables + extern ping auf allen Nodes
```

## Quick Fix (akut)
```bash
# Host-Fallback sofort setzen
echo -e 'nameserver 8.8.8.8\nnameserver 1.1.1.1' | sudo tee /etc/rancher/k3s/resolv.conf

# Falls ein LB Port 53 hijackt:
kubectl delete svc coredns-external -n kube-system
```

## Best Practices
- ✅ `/etc/rancher/k3s/resolv.conf` auf ALLEN Nodes pflegen (extern-first).
- ✅ NodeLocal DNSCache mit iptables-Redirect aktivieren (im Manifest eingeschaltet).
- ✅ CoreDNS-Deployment mit Health-Checks und externen Upstreams betreiben.
- ✅ Port-53-Services nur mit dedizierter LB-IP (keine Node-IPs).
- ❌ Keine `externalTrafficPolicy: Cluster` auf Port 53.
- ❌ Keine alleinige Abhängigkeit von Cluster-DNS ohne externen Fallback.

## Troubleshooting Cheatsheet
```bash
# DNS-Redirect aktiv?
sudo iptables -t nat -L -n | grep 169.254.20.10

# Host kann extern auflösen (unabhängig von CoreDNS)?
dig google.com @8.8.8.8

# CoreDNS crashloop? -> Host-DNS fixen + Pods neustarten
ssh codeai@192.168.1.12 "echo 'nameserver 8.8.8.8' | sudo tee /etc/rancher/k3s/resolv.conf"
kubectl delete pod -n kube-system -l k8s-app=kube-dns
kubectl get pods -n kube-system -l k8s-app=kube-dns -w
```
