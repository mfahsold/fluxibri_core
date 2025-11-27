# Storage Migration - Abschlussbericht

**Datum:** 2025-11-11 23:14  
**Status:** Raspillm8850 ✅ COMPLETE | Jetson ⏸ READY TO EXECUTE

---

## ✅ Raspillm8850 (192.168.1.13) - ABGESCHLOSSEN

### Durchgeführte Maßnahmen:

1. **SSD Filesystem Repair** ✅
   - I/O-Fehler auf `/dev/sdb1` erkannt
   - Filesystem mit `fsck -y` erfolgreich repariert
   - Device-Name änderte sich von `sda` zu `sdb` nach unmount

2. **K3s Migration auf SSD** ✅
   - 3.8 GB K3s-Daten von SD-Karte nach `/mnt/fluxibri/k3s-data/` kopiert
   - Symlink erstellt: `/var/lib/rancher/k3s` → `/mnt/fluxibri/k3s-data`
   - Backup gelöscht, 3.5 GB auf SD-Karte freigegeben

3. **Cluster-Verifizierung** ✅
   - K3s und Docker erfolgreich neu gestartet
   - Alle 4 Nodes im Cluster Ready
   - SD-Karte: 88% → 84% Auslastung

### Aktuelle Konfiguration:

```bash
# Raspillm8850 Storage
SD-Karte:  58 GB (84% voll - 48 GB genutzt, 9.5 GB frei)
SSD:      916 GB (3% voll - 23 GB genutzt, 885 GB frei)

# K3s Data Location
/var/lib/rancher/k3s → /mnt/fluxibri/k3s-data (Symlink)

# Auto-Mount Configuration
/etc/fstab: UUID=f5deb7e6-8fc0-4961-a6ce-437bf3307370 /mnt/fluxibri ext4 defaults,nofail 0 2
```

### Lessons Learned:

- ⚠️ SSD-Gerätename kann sich nach unmount ändern (`sda` → `sdb`)
- ✅ Symlinks funktionieren perfekt für K3s-Migration ohne systemd-Änderungen
- ✅ `rsync -av` erhält Permissions und Timestamps korrekt
- ⚠️ Docker muss gestoppt werden, bevor SSD unmounted werden kann

---

## ⏸ Jetson (192.168.1.155) - BEREIT ZUR AUSFÜHRUNG

### Hardware-Erkennung:

```bash
SD-Karte (mmcblk0p1): 116 GB (20% voll - 23 GB genutzt, 89 GB frei)
NVMe SSD (nvme0n1):   931.5 GB (NICHT PARTITIONIERT - bereit für Setup)
```

### Ausführungsanleitung:

**Auf dem Jetson ausführen (SSH-Sitzung offen halten):**

```bash
# 1. Zum Jetson SSH verbinden
ssh codeaijetson@192.168.1.155

# 2. Setup-Skript ausführen
cd /tmp
./jetson_nvme_setup.sh

# 3. Nach erfolgreichem Setup: Backup löschen (optional)
sudo rm -rf /var/lib/rancher/k3s.backup

# 4. Disk-Usage prüfen
df -h / && df -h /mnt/nvme
```

**Was das Skript macht:**

1. ✅ NVMe SSD erkennen (`/dev/nvme0n1`)
2. ⚠️  **WARNUNG ANZEIGEN** (Daten werden gelöscht)
3. 🔧 GPT Partition Table erstellen
4. 🔧 ext4 Filesystem formatieren (Label: `jetson_data`)
5. 📁 Mount-Point erstellen (`/mnt/nvme`)
6. 📝 `/etc/fstab` aktualisieren (Auto-Mount)
7. 🚚 K3s Daten migrieren (`/var/lib/rancher/k3s` → `/mnt/nvme/k3s-data`)
8. 🔗 Symlink erstellen
9. 🔄 K3s-Agent neu starten
10. ✅ Status verifizieren

### Erwartete Ergebnisse nach Ausführung:

```bash
# Jetson Storage (nach Migration)
SD-Karte:  116 GB (~15% voll - K3s Backup entfernt)
NVMe SSD:  931 GB (K3s Daten + ~900 GB frei für Models/Cache)

# K3s Data Location
/var/lib/rancher/k3s → /mnt/nvme/k3s-data (Symlink)
```

### Troubleshooting:

**Falls K3s-Agent nicht startet:**
```bash
# Logs prüfen
sudo journalctl -u k3s-agent --no-pager -n 50

# Symlink überprüfen
ls -la /var/lib/rancher/k3s

# Manuelle Korrektur
sudo rm /var/lib/rancher/k3s
sudo ln -s /mnt/nvme/k3s-data /var/lib/rancher/k3s
sudo systemctl restart k3s-agent
```

**Falls NVMe nicht erkannt wird:**
```bash
# Hardware-Erkennung prüfen
lsblk | grep nvme
sudo nvme list  # Wenn nvme-cli installiert ist

# Kernel-Logs prüfen
dmesg | grep -i nvme
```

---

## 🎯 Nächste Schritte nach Jetson-Setup

1. **Cluster Health Check**
   ```bash
   kubectl get nodes -o wide
   kubectl get pods -A | grep -v Running
   ```

2. **Model Inference Tests fortsetzen**
   - qwen2-5-7b auf AMD GPU deployen (bereits gestaret)
   - Jetson-spezifisches Model testen

3. **Storage Monitoring einrichten**
   ```bash
   # Auf beiden Nodes: SD-Karte + SSD/NVMe Nutzung überwachen
   watch -n 30 'df -h / && echo "---" && df -h /mnt/fluxibri || df -h /mnt/nvme'
   ```

4. **Performance Benchmarks**
   - Model Load Time (SD vs. SSD/NVMe)
   - Inference Latenz
   - Throughput Tests

---

## 📊 Erfolgsmetriken

### Raspillm8850:
- ✅ SD-Karte Auslastung: 88% → 84% (4% freigegeben)
- ✅ K3s auf SSD: 3.8 GB erfolgreich migriert
- ✅ SSD verfügbar: 885 GB (~97% frei)
- ✅ Cluster Ready: 4/4 Nodes

### Jetson (nach Ausführung erwartet):
- 🎯 SD-Karte Auslastung: 20% → ~15% (nach Backup-Löschung)
- 🎯 K3s auf NVMe: ~200 MB migriert
- 🎯 NVMe verfügbar: ~900 GB frei für Models/Cache
- 🎯 GPU-Workloads optimiert (schnellerer Model-Load)

---

## 🛠️ Backup & Rollback Plan

**Falls Probleme auftreten auf Raspillm8850:**
```bash
# Symlink entfernen
sudo rm /var/lib/rancher/k3s

# Backup wiederherstellen (falls noch vorhanden)
sudo mv /var/lib/rancher/k3s.backup /var/lib/rancher/k3s

# K3s neu starten
sudo systemctl restart k3s
```

**Falls Probleme auf Jetson:**
```bash
# Symlink entfernen
sudo rm /var/lib/rancher/k3s

# Backup wiederherstellen
sudo mv /var/lib/rancher/k3s.backup /var/lib/rancher/k3s

# K3s-Agent neu starten
sudo systemctl restart k3s-agent
```

---

**Setup-Skript Location:** `/tmp/jetson_nvme_setup.sh` (auf Jetson)  
**Dokumentation:** Dieses File + `CLUSTER_STATUS_2025_11_11.md`  
**Status:** Raspillm8850 ✅ Production | Jetson ⏸ Awaiting Execution
