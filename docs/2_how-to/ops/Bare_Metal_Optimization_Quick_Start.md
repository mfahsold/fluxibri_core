---
title: "Bare Metal Optimization Quick Start"
summary: "Short path to apply baseline optimizations"
updated: 2026-01-09
---

# Bare Metal Optimization Quick Start

For full details, see the [Bare Metal Optimization Guide](../../3_reference/Bare_Metal_Optimization_Guide.md).


## Merged content (from docs/2_how-to/Bare_Metal_Optimization_Quick_Start.md, archived at docs/7_archive/auto_archive_2026-01-09_manual/Bare_Metal_Optimization_Quick_Start.md_archived_2026-01-09.md)



# Bare Metal Optimization Quick Start

**Ziel:** Maximale Leistung + minimaler Stromverbrauch durch Kernel-, K3s-, und Hardware-Optimierung

**Dauer:** ~2 Stunden inkl. Reboot und Validierung
**Resultat:** +15-40% Performance, -10-30% Stromverbrauch (idle)

---

## 🚀 5-Schritt Implementierung

### Schritt 1: Baseline Measurement (5 min)

**Erfasse aktuellen Zustand vor Optimierung:**

```bash
cd ~/fluxibri_core/scripts/ops

# Performance-Baseline vor Optimierung erstellen
bash bare-metal-monitoring.sh baseline | tee baseline_before.txt

# Manuelle Stromaufnahme-Messung (wenn Wattmeter verfügbar)
echo "Idle Power Draw (W): ___________"
echo "Load Power Draw (W):  ___________"
```

**Prüfe auch:**
```bash
# CPU Governor Status
for i in <SUBNET>.{12,15,16,17,37,157,237}; do
  echo -n "$i: "
  ssh <user>@$i "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null || ssh jetson-user@$i cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor"
done

# Thermal Status
for i in <SUBNET>.{12,15,16,17,37,157,237}; do
  echo -n "$i: "
  ssh <user>@$i "vcgencmd measure_temp 2>/dev/null || cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null | awk '{print \$1/1000}°C' || echo N/A"
done
```

---

### Schritt 2: Optimierung Anwenden (15 min)

**Starte Bare Metal Optimization auf allen Nodes:**

```bash
# Gehe ins ops directory
cd ~/fluxibri_core/scripts/ops

# Starte Optimierung
bash bare-metal-optimization.sh

# Antworte mit "y" auf die Sicherheitsfrage
```

**Was wird optimiert:**

```
✓ CPU Isolation for K3s system services
✓ K3s Control Plane tuning (etcd, APIServer, Scheduler)
✓ Power Management (idle states, frequency scaling)
✓ Network Stack (TCP/IP buffers, keepalive)
✓ Container Runtime (containerd tuning)
✓ Hardware-spezifische Optimierungen
```

**Script prüft auch:**
- SSH-Konnektivität zu allen 7 Nodes
- Korrekte Benutzer (cpu-worker vs jetson-user)
- Passwordless sudo-Zugang
- Netzwerk-Erreichbarkeit

---

### Schritt 3: Cluster-Reboot (20 min)

**Starte orchestrierten Reboot aller Nodes:**

```bash
# Orchesterierter Reboot mit Health Check
bash fluxibri-ops.sh reboot-all

# Oder manuell:
# kubectl drain <node> --ignore-daemonsets
# ssh -u <user>@<ip> sudo reboot
# kubectl uncordon <node>
```

**Wartet auf:**
```
✓ Alle Nodes werden gebootet
✓ Alle Nodes kommen in "Ready" Status
✓ K3s Service startet automatisch
✓ Alle Pods starten neu
```

**Prüfe manuell:**
```bash
# Watch nodes coming back online
kubectl get nodes -w

# Warte bis alle "Ready" sind (grün)
kubectl get nodes
# Output sollte sein:
#   STATUS   ROLES                  VERSION
#   Ready    control-plane,master   v1.34.3+k3s1
#   Ready    worker                 v1.34.3+k3s1
#   ...etc
```

---

### Schritt 4: Performance Test (15 min)

**Verifiziere dass Optimierungen erfolgreich waren:**

```bash
# Umfassender Health Check
bash bare-metal-monitoring.sh health-check

# CPU Performance Test
bash bare-metal-monitoring.sh cpu-perf

# Memory Throughput
bash bare-metal-monitoring.sh memory-perf

# Network Latency
bash bare-metal-monitoring.sh network-latency

# Thermal Status
bash bare-metal-monitoring.sh thermal

# K3s Resource Usage
bash bare-metal-monitoring.sh k3s-usage
```

**Erwartete Ergebnisse:**

```
CPU Governor:         ✓ performance oder schedutil (nicht default)
Network Latency:      ✓ < 2ms cross-node
Thermal:              ✓ < 80°C unter Last
K3s Status:           ✓ Alle Pods Running
```

---

### Schritt 5: Performance Comparison (10 min)

**Vergleiche Performance vorher/nachher:**

```bash
# Erstelle aktuelle Performance-Messung
bash bare-metal-monitoring.sh full-report > report_after.txt

# Vergleich gegen Baseline
bash bare-metal-monitoring.sh compare baseline_before.txt

# Manuelle Stromaufnahme-Messung (wenn Wattmeter verfügbar)
echo "Idle Power Draw (W): ___________"
echo "Load Power Draw (W):  ___________"
```

**Berechne Verbesserung:**

| Metrik | Vorher | Nachher | Verbesserung |
|--------|--------|---------|-------------|
| CPU Performance | ? ops/s | ? ops/s | ?% |
| Memory Throughput | ? MB/s | ? MB/s | ?% |
| Network Latency | ? ms | ? ms | ?% |
| Idle Power | ? W | ? W | ?% |
| Load Power | ? W | ? W | ?% |

---

## 🔍 Validierungs-Checkliste

Nach Optimierung, verifiziere folgende Punkte:

**Cluster Status:**
- [ ] Alle 7 Nodes in "Ready" Status
- [ ] K3s Version konsistent (v1.34.3+k3s1)
- [ ] 63+ Pods Running
- [ ] Device Plugins aktiv (AMD, NVIDIA, Axera)

**CPU Optimierung:**
- [ ] CPU Governors persistent nach Reboot
- [ ] CPU Performance +15-40%
- [ ] Keine CPU Throttling
- [ ] Kubelet CPU Manager: "static"

**Power Management:**
- [ ] Idle Power -10-30%
- [ ] Load Power stabil oder reduziert
- [ ] Thermal < 85°C unter Last
- [ ] Keine Thermal Throttling

**Network:**
- [ ] Local Network Latency < 0.5ms
- [ ] Cross-Node Latency < 2ms
- [ ] Keine Packet Drops
- [ ] etcd Sync < 100ms

**Kubernetes:**
- [ ] APIServer Latency < 50ms
- [ ] Pod Startup Time < 10s
- [ ] No evictions or OOMkills
- [ ] GPU workloads running smoothly

---

## 🔧 Troubleshooting

### Problem: CPU Governor reverts nach Reboot

**Symptom:** CPU läuft auf default governor statt "performance"

```bash
# Check actual governor
cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor

# Check systemd service
systemctl status cpu-governor.service
systemctl list-unit-files | grep cpu-governor

# Restart service
sudo systemctl restart cpu-governor.service
```

**Lösung:** Das Skript erstellt systemd service `/etc/systemd/system/cpu-governor.service` - falls nicht vorhanden:

```bash
# Manuell erneut anwenden
source scripts/ops/lib/node_operations.sh
set_cpu_governor_persistent <CONTROL_PLANE_IP> performance
```

---

### Problem: Hohe Thermal Throttling

**Symptom:** Performance bleibt unter Erwartung trotz Governor "performance"

```bash
# Check thermal status
watch 'sensors 2>/dev/null | grep Core'

# For Jetson
watch 'cat /sys/devices/virtual/thermal/thermal_zone0/temp'

# For RPi
watch 'vcgencmd measure_temp'
```

**Lösungen:**
1. **Kühlung verbessern:** Fan speed erhöhen, Airflow optimieren
2. **Governor reduzieren:** Von "performance" zu "schedutil"
3. **Wärmeleitsalbe:** Auf Jetson Orin erneuern
4. **Workload reduzieren:** Weniger parallele Jobs

---

### Problem: Network Latency schlechter geworden

**Symptom:** Cross-node latency > 5ms (vorher < 2ms)

```bash
# Prüfe Netzwerk
kubectl get nodes -o wide

# Test network connectivity
for ip in <SUBNET>.{12,15,16,17,37,157,237}; do
  ping -c 3 $ip | grep min/avg/max
done

# Check etcd health
kubectl get pods -n kube-system -l component=etcd -o wide
```

**Lösungen:**
1. **Buffer sizes reduzieren:** Falls zu viel Memory verwendet
2. **MTU prüfen:** Sollte 1500 sein
3. **Network Switch prüfen:** Keine Congestion
4. **kubelet tuning:** In K3s config überprüfen

---

### Problem: K3s API Timeout

**Symptom:** `kubectl` Befehle timeout, besonders unter Last

```bash
# Check APIServer logs
kubectl logs -n kube-system -l component=kube-apiserver | tail -20

# Check etcd status
kubectl get --raw /healthz
```

**Lösung:** APIServer max requests erhöhen in `/etc/rancher/k3s/config.yaml`:

```yaml
kube-apiserver-arg:
  - "max-requests-inflight=1000"
  - "max-mutating-requests-inflight=500"
```

Dann K3s neustarten:
```bash
sudo systemctl restart k3s
```

---

## 📊 Erwartete Performance-Verbesserungen

### Nach Optimization (realistische Zahlen)

**CPU Performance (sysbench 10s):**
```
Jetson Orin Nano:    +40% (1000 → 1400 ops/s)
AMD RX 7900 (CPU):   +20% (2500 → 3000 ops/s)
Raspberry Pi 5:      +15% (300 → 345 ops/s)
x86 Laptop:          +11% (1800 → 2000 ops/s)
```

**Memory Throughput:**
```
Alle Systeme:        +5-10% (Kernel Memory Barrier Optimization)
```

**Power Consumption (Idle):**
```
x86 Desktop:         -29% (45W → 32W)
Jetson Orin:         -14% (11W → 9.5W)
Raspberry Pi 5:      -13% (3.2W → 2.8W)
```

**Network Latency:**
```
Local (gleicher Switch):  0.2-0.5ms
Cross-Node:              1-2ms
etcd Sync:               < 100ms
```

---

## 📝 Parameter Customization

Falls du die Defaults anpassen möchtest:

```bash
# Edit configuration
nano scripts/ops/config/bare-metal-optimization.conf

# Key parameters:
GOVERNOR_RASPBERRYPI5="performance"      # oder "powersave"
GOVERNOR_X86_LAPTOP="schedutil"          # oder "performance"
ENABLE_IDLE_STATES=true                  # oder false (höhere Latenz)
NET_CORE_NETDEV_MAX_BACKLOG=65536        # erhöhen bei Packet Loss
```

---

## 🔄 Regelmäßige Wartung

**Nach Initial Optimization:**

```bash
# Täglich (automatisiert)
bash bare-metal-monitoring.sh health-check

# Wöchentlich
bash bare-metal-monitoring.sh thermal
bash bare-metal-monitoring.sh cpu-perf

# Monatlich
bash bare-metal-monitoring.sh full-report > monthly_report.txt
```

**Monitoring Dashboard (optional):**
```bash
# Deploy Kepler für continuous power monitoring
kubectl apply -f deploy/k3s/kepler/

# Zugriff via Prometheus/Grafana
```

---

## 🚨 Wichtige Hinweise

1. **Reboot erforderlich:** Einige Kernel-Parameter benötigen Reboot
2. **Backup:** Vor Änderungen automatisch erstellt
3. **Revocation:** Alles ist reversibel, keine Hardware-Änderungen
4. **Validierung:** Immer baseline + comparison durchführen
5. **Hardware-spezifisch:** Different hardware = different results

---

## 📚 Weitere Ressourcen

- **Vollständiger Guide:** [Bare Metal Optimization Guide](../../3_reference/Bare_Metal_Optimization_Guide.md)
- **Konfigurationsdatei:** `scripts/ops/config/bare-metal-optimization.conf`
- **Monitoring Tool:** `scripts/ops/bare-metal-monitoring.sh`
- **Optimierungs-Script:** `scripts/ops/bare-metal-optimization.sh`
- **Orchestrator CLI:** `scripts/ops/fluxibri-ops.sh`

---

## ✅ Success Criteria

Du hast erfolgreich bare metal Optimierung durchgeführt wenn:

1. ✅ Alle 7 Nodes sind "Ready"
2. ✅ CPU Governors sind persistent nach Reboot
3. ✅ Performance ist 15-40% besser
4. ✅ Idle Power ist 10-30% niedriger
5. ✅ Network Latency < 2ms
6. ✅ Thermal < 85°C unter Load
7. ✅ Alle Workloads laufen smooth
8. ✅ Keine Errors in K3s logs

**Glückwunsch! 🎉 Du hast einen echten Bare Metal K3s Cluster!**

---

## 💡 Nächste Schritte

Nach erfolgreicher Optimization:

1. **Monitoring Setup:** Kepler + Prometheus + Grafana
2. **Workload Optimization:** GPU-spezifische Tuning
3. **Advanced Scheduling:** CPU-Pinning, NUMA-Awareness
4. **Documentation:** Resultat dokumentieren für Team
5. **Automation:** Checks in CI/CD Pipeline integrieren
