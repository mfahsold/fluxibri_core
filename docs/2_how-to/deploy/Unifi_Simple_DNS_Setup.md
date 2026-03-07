---
title: "UniFi DNS Setup (Updated)"
summary: Configure UniFi so Fluxibri services resolve via .lan (single-source instructions; works with current DNS resilience stack)
updated: 2026-03-07
---

## Überblick (was zählt)

- `.lan` statt `.local` (keine mDNS-Konflikte).
- Traefik LB: `<INGRESS_IP>` (e.g. 192.168.1.37, as Control Plane often blocks port 80).
- DNS-Resilienz: Host-Fallback + NodeLocal (iptables on) + CoreDNS Healthchecks; siehe `deploy/k3s/core/networking/dns-resilience/README.md`.

**Services**
- `http://fluxibri.lan` (Splash)
- `http://openwebui.fluxibri.lan` (Open WebUI)
- `http://n8n.fluxibri.lan` (n8n)
- `http://searxng.fluxibri.lan` (SearXNG)
- `http://grafana.fluxibri.lan` (Grafana)
- `http://pxltshirt.fluxibri.lan` (Example App)

## Schnellster Weg (Single-Device)
`/etc/hosts` oder Windows `hosts` einmalig setzen:

```
<INGRESS_IP> fluxibri.lan openwebui.fluxibri.lan n8n.fluxibri.lan searxng.fluxibri.lan grafana.fluxibri.lan pxltshirt.fluxibri.lan
```

## Netzwerkweit (UniFi)

### Option A: Local DNS Record pro Hostname (UniFi 7.2+)
1. UniFi Network öffnen → **Clients** → Kubernetes-Node auswählen.
2. **Fixed IP Address**: `<CONTROL_PLANE_IP>` aktivieren.
3. **Local DNS Record**: pro Hostname anlegen (`fluxibri`, `openwebui`, `n8n`, `searxng`, `grafana`, `pxltshirt`).
4. Speichern → per `ping fluxibri.lan` testen.

### Option B: DNS Records (UniFi 8.2+, wenn Menü vorhanden)
1. **Settings** → **DNS** oder **System > Advanced > DNS** oder **Profiles > DNS Records** (abhängig von Version/Modell).
2. Typ `A` anlegen:
   ```
   fluxibri.lan                <CONTROL_PLANE_IP>
   openwebui.fluxibri.lan      <CONTROL_PLANE_IP>
   n8n.fluxibri.lan            <CONTROL_PLANE_IP>
   searxng.fluxibri.lan        <CONTROL_PLANE_IP>
   grafana.fluxibri.lan        <CONTROL_PLANE_IP>
   pxltshirt.fluxibri.lan      <CONTROL_PLANE_IP>
   ```
3. Speichern, dann `dig fluxibri.lan @<ROUTER_IP>`.

## Alternative: Pi-hole als DNS für alle Geräte
1. Pi-hole installieren (Raspberry Pi oder Docker).
2. In Pi-hole → **Local DNS Records**:
   ```
   <CONTROL_PLANE_IP> fluxibri.lan
   <CONTROL_PLANE_IP> openwebui.fluxibri.lan
   <CONTROL_PLANE_IP> n8n.fluxibri.lan
   <CONTROL_PLANE_IP> searxng.fluxibri.lan
   <CONTROL_PLANE_IP> grafana.fluxibri.lan
   <CONTROL_PLANE_IP> pxltshirt.fluxibri.lan
   ```
3. In UniFi → **Settings > Networks > <dein LAN> > DHCP DNS Server** → Pi-hole-IP setzen.

## Mobile Geräte
- Android ohne Root: DNS-Changer-App oder direkt `http://<CONTROL_PLANE_IP>`.
- iOS: Direkt `http://<CONTROL_PLANE_IP>` bookmarken; Splash verlinkt alle Services.

## Verifikation
```bash
ping -c1 fluxibri.lan
dig fluxibri.lan @<ROUTER_IP>    # falls UniFi DNS aktiv
curl -I http://fluxibri.lan
```

## Known Pitfalls
- `.local` meiden (mDNS Konflikte).
- Kein LB-Service auf Port 53 ohne dedizierte IP (DNS-Hijack).
- Wenn CoreDNS ausfällt: NodeLocal + Host-Fallback stellen sicher, dass Pods/Nodes online bleiben (siehe DNS-Resilience-Runbook).

ping fluxibri.lan

# Services testen
curl http://fluxibri.lan
curl http://openwebui.fluxibri.lan

# Oder im Browser:
http://fluxibri.lan
```

---

## Warum .lan statt .local?

- `.local` ist **reserviert für mDNS** (Bonjour/Avahi)
- Verursacht Konflikte mit Apple-Geräten, Druckern, Smart Home
- `.lan` ist die Standard-Private-Domain und konfliktfrei

---

## Troubleshooting

### "Name or service not known"

**DNS funktioniert nicht.** Prüfe:

1. **UniFi**: Ist der Local DNS Record für `fluxibri` gesetzt?
   ```bash
   # Von einem anderen Gerät im Netzwerk:
   nslookup fluxibri.lan
   ```

2. **Alternative**: Nutze die IP direkt:
   ```bash
   curl http://<CONTROL_PLANE_IP>
   ```

### Services zeigen 404

**Ingress-Problem.** Prüfe:

```bash
kubectl get ingress -A
```

Alle sollten `.lan` Domains zeigen.

### Auf Handy funktioniert es nicht

Das ist normal - verwende **`http://<CONTROL_PLANE_IP>`** stattdessen.
Die Splash-Page zeigt alle Service-Links.

---

## 🎯 Zusammenfassung

**Minimale Konfiguration:**

1. In UniFi: control-plane → Fixed IP `<CONTROL_PLANE_IP>` + DNS Record `fluxibri`
2. Auf PCs: `/etc/hosts` Einträge hinzufügen
3. Auf Handys: `http://<CONTROL_PLANE_IP>` als Bookmark

**Fertig!** 🎉

Alle Services sind jetzt im lokalen Netzwerk erreichbar!

---

## Credentials

- **n8n**: User `fluxibri` / Pass `Ham2025c0deA1` ⚠️ ÄNDERN!
- **Grafana**: User `admin` / Pass siehe `.env`
- **Open WebUI**: Erster User wird Admin

---

## Support

Falls es nicht funktioniert:

```bash
# Status prüfen
kubectl get pods -A
kubectl get ingress -A
kubectl get svc traefik -n kube-system

# Test von Kubernetes Node selbst
curl http://fluxibri.lan
```

Wenn `curl http://<CONTROL_PLANE_IP>` funktioniert aber die Domains nicht → DNS Problem
Wenn gar nichts funktioniert → Kubernetes/Ingress Problem
