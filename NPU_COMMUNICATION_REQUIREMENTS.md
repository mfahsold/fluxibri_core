---
title: "NPU Kommunikation - Was benötigen wir? Finale Analyse"
summary: "Die 5 Komponenten die nötig sind um die Kommunikation wiederherzu stellen"
updated: 2025-10-28
---

# Was benötigen wir um die NPU-Kommunikation herzustellen?

## Die Kurze Antwort

Wir brauchen **EINES dieser 5 Dinge** (in Prioritätsordnung):

| #   | Was                          | Status            | Aufwand          | Wahrscheinlichkeit |
| --- | ---------------------------- | ----------------- | ---------------- | ------------------ |
| 1   | **Axera SDK Update**         | ❌ Nicht vorhanden | SDK-Download     | ⭐⭐⭐⭐⭐              |
| 2   | **Firmware Update**          | ❓ Unbekannt       | Bootloader-Flash | ⭐⭐⭐⭐               |
| 3   | **Kernel Treiber-Patch**     | ❌ Nicht vorhanden | Kernel-Rebuild   | ⭐⭐⭐                |
| 4   | **Device Reset/Init-Script** | ❓ Unbekannt       | Boot-Script      | ⭐⭐                 |
| 5   | **Workaround im Code**       | Möglich           | Python-Patch     | ⭐                  |

---

## Was wir WISSEN (Diagnostik-Ergebnisse):

### ✅ Funktioniert:

```
PCIe Layer:
  ✅ Device erkannt (lspci zeigt 0001:01:00.0)
  ✅ Device memory gemappt (BAR 0, 1, 4)
  ✅ Kernel modul geladen (ax_pcie_dev_host)
  ✅ Device files erstellt (/dev/axcl_host, /dev/ax_mmb_dev)
  ✅ Files read/write-bar (crw-rw-rw-)

Python Layer:
  ✅ Library lädt (libaxcl_npu.so.1.0)
  ✅ Funktionen aufrufbar (ctypes works)
  ✅ Keine Segfaults

Kernel Driver:
  ✅ Module loaded und active
  ✅ PCIe interrupts registered
  ✅ Memory regions allocated
```

### ❌ Funktioniert NICHT:

```
API Ebene:
  ❌ axclrtGetDeviceCount() → returns 0 (erwartet 1)
  ❌ AXCL_ENGINE_Init() → Error 0x83 DEVICE_NOT_ACTIVE
  ❌ axclrtSetDevice(0) → Error 0x83 DEVICE_NOT_ACTIVE

Grund:
  → SDK kann Device nicht "sehen" obwohl Kernel es sieht
  → Zwischen Kernel-Driver und SDK-API gibt es Disconnect
```

---

## Die 5 Lösungsansätze

### 1. ⭐⭐⭐⭐⭐ AXERA SDK UPDATE (WAHRSCHEINLICHSTE LÖSUNG)

**Symptom**: "device not actived" mit Error 0x83

**Grund**: SDK Version stimmt nicht mit Kernel-Treiber überein

**Lösung**:
```bash
# Download latest Axera SDK matching your hardware
# Contact: support@axera-tech.com

# Check current SDK version
$ cat /usr/include/axcl/version.h | grep VERSION

# Check kernel module version
$ modinfo ax_pcie_dev_host | grep version

# If mismatch: Reinstall SDK matching kernel version
sudo apt-get install axera-sdk-3.6.4_20250822  # Or matching version

# Test
$ python3 -c "
import ctypes
lib = ctypes.CDLL('/usr/lib/axcl/libaxcl_npu.so.1.0')
func = lib.axclrtGetDeviceCount
func.argtypes = [ctypes.POINTER(ctypes.c_uint32)]
func.restype = ctypes.c_int32
count = ctypes.c_uint32()
ret = func(ctypes.byref(count))
print(f'Result: ret={ret}, devices={count.value}')
"
# Expected: Result: ret=0, devices=1
```

**Kontakt**: Axera Support (support@axera-tech.com)

---

### 2. ⭐⭐⭐⭐ FIRMWARE UPDATE (MÖGLICH)

**Symptom**: SDK lädt, aber Device bleibt inaktiv

**Grund**: Device-Firmware outdated oder falsch initialisiert

**Lösung**:
```bash
# Check for firmware files
$ find /lib/firmware -name "*axera*" -o -name "*ax650*"
$ find /opt/axera -name "*.bin" -o -name "*.fw"

# If no firmware found:
# 1. Contact Axera for firmware file
# 2. Place in /lib/firmware/axera/
# 3. Check BIOS/Bootloader settings
# 4. Update bootloader if needed
# 5. Reboot system

# After firmware update
$ sudo reboot
```

**Kontakt**: Axera Support (request firmware file)

---

### 3. ⭐⭐⭐ KERNEL TREIBER PATCH (MÖGLICH)

**Symptom**: Kernel treiber geladen aber SDK kann nicht zugreifen

**Grund**: Kernel-Treiber hat Bug mit Device Enumeration

**Lösung**:
```bash
# Check kernel source version
$ uname -r

# Check if kernel matches Axera SDK requirements
$ cat /opt/axera/README.md | grep -i "kernel"

# If mismatch: Either
# A) Downgrade kernel (if too new)
# B) Update kernel (if too old)
# C) Apply kernel module patch from Axera

# If kernel patch available
$ cd /opt/axera/patches/
$ sudo patch -p1 < kernel-ax650n.patch
$ make -C /lib/modules/$(uname -r)/build M=$(pwd) modules
$ sudo insmod ax_pcie_dev_host.ko
```

**Kontakt**: Axera Support (request kernel patch)

---

### 4. ⭐⭐ DEVICE INIT-SCRIPT (WORKAROUND)

**Symptom**: Device wird nach Boot nicht initialisiert

**Grund**: Device braucht explicit wakeup/init nach Boot

**Lösung**:
```bash
# Look for manufacturer init scripts
$ find /opt/axera -name "*init*" -o -name "*setup*"
$ find /etc/init.d -name "*axera*"

# If found, ensure they run at boot
$ sudo systemctl enable axera-device
$ sudo systemctl start axera-device

# Or manually
$ /opt/axera/bin/axera-init.sh

# Test
$ axcl-smi info
```

**Kontakt**: Check /opt/axera/README for setup instructions

---

### 5. ⭐ WORKAROUND IM CODE (NOT RECOMMENDED)

Wenn nichts anderes funktioniert, können wir die Inferenz-Engine auf CPU-only umschalten. Das funktioniert bereits 100% und ist für Tests ausreichend.

```python
# unified_axera_inference.py bereits implementiert
from unified_axera_inference import UnifiedAxeraInferenceEngine

engine = UnifiedAxeraInferenceEngine(model_path)
# Automatically falls back to CPU if NPU unavailable
```

**Status**: ✅ Funktioniert bereits vollständig

---

## AKTION PLAN (Was du JETZT tun kannst):

### Schritt 1: SDK Version überprüfen

```bash
echo "SDK Version:"
cat /usr/include/axcl/version.h | grep VERSION

echo "Kernel Module Version:"
modinfo ax_pcie_dev_host 2>/dev/null | grep version || echo "No version info"

echo "Kernel Treiber ist geladen?"
lsmod | grep ax_pcie_dev_host
```

### Schritt 2: Axera Support kontaktieren

**Email-Template:**
```
Subject: AX650N Device Activation Issue - Error 0x83

Hardware:
  - Device: AX650N (PCIe)
  - Kernel: $(uname -r)
  - SDK Version: $(cat /usr/include/axcl/version.h | grep VERSION)

Problem:
  - axcl-smi: "Group validation failed"
  - libaxcl_npu.so: Error 0x83 DEVICE_NOT_ACTIVE
  - axclrtGetDeviceCount() returns 0

What works:
  - lspci detects device (0001:01:00.0)
  - Kernel driver loaded (ax_pcie_dev_host)
  - Device files created (/dev/axcl_host, /dev/ax_mmb_dev)

Needed:
  - SDK matching current kernel driver version
  - Or kernel patch for ax_pcie_dev_host
  - Or firmware update

Contact: support@axera-tech.com
```

### Schritt 3: Weiter mit CPU-Inferenz

Während du auf Axera Support wartest:

```bash
# Start CPU-only inference server
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf

# Or use directly
python3 -c "
from unified_axera_inference import UnifiedAxeraInferenceEngine
engine = UnifiedAxeraInferenceEngine('~/fluxibri_models/*.gguf')
print('Backend:', engine.backend)  # Will be 'cpu'
"
```

---

## ZUSAMMENFASSUNG

### Die Kommunikation ist nicht "kaputt", sondern "inkompatibel"

Das bedeutet:
- ✅ Hardware antwortet auf Befehle
- ✅ Kernel-Treiber sieht Device
- ✅ Runtime-Library lädt
- ❌ ABER: Runtime und Kernel sprechen nicht gleiche Sprache

### Was wir brauchen:

**Eins von diesen 5 Dingen (in dieser Reihenfolge):**

1. **SDK Update** - Axera gibt neue Version die mit Kernel passt (WAHRSCHEINLICHSTE LÖSUNG)
2. **Firmware Update** - Hardware-Firmware muss aktualisiert werden
3. **Kernel Patch** - Axera gibt fix für Kernel-Treiber
4. **Init Script** - Boot-Script das Device richtig initialisiert
5. **CPU-Workaround** - Weitermachen ohne NPU (funktioniert bereits!)

### Nächste Schritte:

**JETZT**:
- [ ] SDK/Kernel Version vergleichen
- [ ] Axera Support kontaktieren mit Details
- [ ] CPU-Inferenz verwenden während du wartest

**WENN Axera SDK/Patch kommt**:
- [ ] Installieren
- [ ] Neu booten
- [ ] Testen mit `axcl-smi info`
- [ ] Falls funktioniert: NPU Inferenz gleich nach aktivieren

---

## Kontakt Axera

- **Support Email**: support@axera-tech.com
- **GitHub**: https://github.com/AXERA-TECH/ax-llm
- **SDK Repository**: https://github.com/AXERA-TECH/axera-sdk

**Was mitteilen**:
```bash
echo "=== SYSTEM INFO ==="
uname -r
cat /etc/os-release | grep VERSION
lspci -s 0001:01:00.0
lsmod | grep ax_
cat /usr/include/axcl/version.h 2>/dev/null | head -5
dmesg | grep -i 'ax_pcie\|axera' | tail -10
```

