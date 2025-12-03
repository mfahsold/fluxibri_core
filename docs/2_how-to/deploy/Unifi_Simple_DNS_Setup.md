---
title: "UniFi DNS Setup für Fluxibri - Einfache Anleitung"
summary: So richtest du DNS für Fluxibri im lokalen Netzwerk ein (alle Domains auf .lan)
updated: 2025-11-05
---

## Überblick

Alle Fluxibri-Services nutzen jetzt `.lan` Domains (kein `.local` mehr wegen mDNS-Konflikten):

- `http://fluxibri.lan` - Hauptseite
- `http://openwebui.fluxibri.lan` - AI Chat
- `http://n8n.fluxibri.lan` - Automation
- `http://searxng.fluxibri.lan` - Suche
- `http://grafana.fluxibri.lan` - Monitoring

## ✅ Einfachste Lösung: UniFi Client DNS Records

### Schritt 1: Finde deinen Kubernetes Node in UniFi

1. Öffne **UniFi Network** (https://192.168.1.1 oder https://unifi.ui.com)
2. Gehe zu **Clients** (linke Sidebar)
3. Finde deinen Kubernetes Node (z.B. `raspillm8850`)
4. Klicke auf das Gerät

### Schritt 2: Erstelle den Haupt-DNS-Eintrag

1. Im Client-Fenster: **Settings** oder **Edit**
2. Gehe zu **Network**:
   - **Fixed IP Address**: ✅ Aktivieren
   - IP setzen auf: `192.168.1.12`
   - **Local DNS Record**: ✅ Aktivieren
   - **Hostname** eingeben: `fluxibri` (OHNE .lan!)
3. **Apply** / **Speichern**

**Ergebnis**: `fluxibri.lan` → 192.168.1.12

### Schritt 3: Zugriff auf Services

Jetzt hast du 2 Optionen:

#### Option A: Direkter Zugriff (funktioniert sofort)

- Hauptseite: `http://fluxibri.lan`
- Services direkt: `http://192.168.1.12` (Traefik leitet automatisch weiter)

#### Option B: Subdomains auf jedem Gerät (empfohlen)

Auf **jedem Gerät** (PC, Laptop, Tablet) das `/etc/hosts` anpassen:

**macOS/Linux:**
```bash
sudo nano /etc/hosts
```

**Windows:**
Als Administrator: `C:\Windows\System32\drivers\etc\hosts`

**Eintrag hinzufügen:**
```
192.168.1.12 fluxibri.lan openwebui.fluxibri.lan n8n.fluxibri.lan searxng.fluxibri.lan grafana.fluxibri.lan
```

**Smartphone (Android/iOS):** Siehe unten.

---

## 📱 Mobile Geräte (Android/iOS)

### Android (ohne Root):

1. **DNS Changer App** installieren (z.B. "1.1.1.1" von Cloudflare)
2. **Oder**: Verwende die IP direkt: `http://192.168.1.12`
3. Die Splash-Page dort zeigt alle Links

### iOS:

1. **Shortcuts App** verwenden für Quick-Links
2. **Oder**: Verwende die IP direkt: `http://192.168.1.12`

### Beste Lösung für Mobil:

**Bookmark setzen:**
- `http://192.168.1.12` → zeigt automatisch die Splash-Page
- Von dort auf alle Services klicken

---

## 🖥️ Mehrere Computer im Netzwerk

Wenn du mehrere PCs/Laptops hast:

### Option 1: /etc/hosts auf jedem Gerät (5 Min pro Gerät)

Siehe oben - auf jedem Gerät einzeln einrichten.

### Option 2: Pi-hole DNS Server (einmalig, für alle)

1. **Pi-hole** auf einem Raspberry Pi oder Docker installieren
2. In Pi-hole → **Local DNS** → **DNS Records**:
   ```
   192.168.1.12 fluxibri.lan
   192.168.1.12 openwebui.fluxibri.lan
   192.168.1.12 n8n.fluxibri.lan
   192.168.1.12 searxng.fluxibri.lan
   192.168.1.12 grafana.fluxibri.lan
   ```
3. In UniFi → **Settings** → **Networks** → **[Dein Netzwerk]** → **DHCP DNS Server**:
   - DNS Server: `<Pi-hole IP>`

Dann funktioniert es automatisch für **alle Geräte** im Netzwerk!

---

## ⚡ Quick Test

Nach dem Setup:

```bash
# DNS testen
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
   curl http://192.168.1.12
   ```

### Services zeigen 404

**Ingress-Problem.** Prüfe:

```bash
kubectl get ingress -A
```

Alle sollten `.lan` Domains zeigen.

### Auf Handy funktioniert es nicht

Das ist normal - verwende **`http://192.168.1.12`** stattdessen.
Die Splash-Page zeigt alle Service-Links.

---

## 🎯 Zusammenfassung

**Minimale Konfiguration:**

1. In UniFi: raspillm8850 → Fixed IP `192.168.1.12` + DNS Record `fluxibri`
2. Auf PCs: `/etc/hosts` Einträge hinzufügen
3. Auf Handys: `http://192.168.1.12` als Bookmark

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

Wenn `curl http://192.168.1.12` funktioniert aber die Domains nicht → DNS Problem
Wenn gar nichts funktioniert → Kubernetes/Ingress Problem
