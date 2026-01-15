****---
title: "Re-integration of Axera LLM8850 TPU Accelerator"
summary: "Guide to re-enabling and integrating the Axera NPU into the Fluxibri cluster"
updated: 2026-01-15
---

# Re-integration of Axera LLM8850 TPU Accelerator

If the Axera HAT was previously disabled software-wise, follow these steps to re-enable it and integrate it as a cluster resource.

## 1. Enable Hardware Interface

On the control plane node (`raspillm8850` / `<CONTROL_PLANE_IP>`):

1. Edit `/boot/firmware/config.txt`:

   ```bash
   sudo nano /boot/firmware/config.txt
   ```

2. Ensure or add the following line in the `[all]` section:

   ```ini
   dtparam=pciex1_gen=3
   ```

3. Reboot the Pi:

   ```bash
   sudo reboot
   ```

## 2. Verify Hardware Detection

After reboot, verify the device is visible on the PCIe bus:

```bash
lspci | grep -i Axera
```

Expected output: `Multimedia video controller: Axera Semiconductor Co., Ltd Device 0650`

## 3. Install/Update Kernel Modules

The Axera NPU requires specific out-of-tree kernel modules. If they were failing due to a kernel update (check `dmesg`), they must be re-compiled or updated.

1. Navigate to the Axera SDK or driver directory (usually `/opt/axera/` or similar).
2. Rebuild modules if necessary (depends on the specific SDK version).
3. Manually test loading:

   ```bash
   sudo modprobe axcl_host
   ```

## 4. Enable Background Services

Start the inference and tokenizer services:

```bash
sudo systemctl enable --now axera-main_api axera-tokenizer
```

Verify health:

```bash
curl -X POST http://127.0.0.1:8000/health
curl http://127.0.0.1:12345/get_uid
```

## 5. K8s Resource Integration

1. Ensure the **Axera Device Plugin** is running in the cluster:

   ```bash
   kubectl apply -k deploy/k3s/core/device-plugins/
   ```

2. Check if the node reports the resource:

   ```bash
   kubectl get node raspillm8850 -o jsonpath='{.status.allocatable}'
   ```

   Look for `axera.com/gpu` or similar custom resource keys.

3. Set `AXERA_ENABLE=1` in your `.env.local` to allow the Fluxibri orchestrator to route tasks to this chip.

## Fortschrittsbericht & Projektplan (Stand: 15.01.2026)

Die Re-Integration des Axera AX650N NPU-Beschleunigers für LLM-Inferenz ist weit fortgeschritten. Wir haben die Phase der Hardware-Anbindung und Basis-Initialisierung abgeschlossen und befinden uns nun in der Phase der Modell-Lade-Optimierung.

### 1. Erreichte Meilensteine (Fortschrittsbericht)

Wir haben signifikante Hürden bei der Hardware-Initialisierung und der Software-Infrastruktur überwunden:

*   **Hybrid-Tokenizer-Bridge (`axera_hybrid_server.py`)**: 
    *   Erfolgreiche Implementierung eines Flask-basierten Tokenizer-Servers.
    *   Überbrückt die fehlende native Tokenisierung im C++ Binary durch Bereitstellung von Token-IDs via HTTP.
    *   Unterstützt `get_uid`, `bos_id`, `eos_id` und `encode`/`decode` Endpunkte.
*   **AXCL-Kontext-Management (Fix Error 83)**:
    *   Das Problem "Thread hasn't binded any context yet" wurde gelöst.
    *   `main_api.cpp` wurde so modifiziert, dass ein globaler Kontext in `main()` erstellt und in den Worker-Threads via `axclrtSetCurrentContext` gebunden wird.
*   **Modell-Parameter-Kalibrierung**:
    *   Identifikation der korrekten Geometrie für Qwen3-0.6B: `tokens_embed_num=151936`, `tokens_embed_size=1024` (Kalibriert auf Basis der 311MB Embedding-Datei).
    *   Hardware-Targeting: Device 1 wurde als aktiver PCIe-Slot identifiziert (Device 0 ist "not connected").
*   **System-Initialisierung**:
    *   Implementierung der korrekten AXCL HAL-Startsequenz: `axclInit` -> `AXCL_SYS_Init` -> `AXCL_ENGINE_Init`.
*   **Code-Integrität**:
    *   Wiederherstellung und erfolgreiche Kompilierung der `main_api.cpp` nach Korruption während eines Patch-Versuchs.
*   **Modell-Lokalisierung**:
    *   Erfolgreiche Lokalisierung der Modell-Assets unter `/mnt/ssd/models/axera/qwen3-1.7b` und `/opt/m5stack/data/qwen3-0.6B-ax630c`.

### 2. Aktuelle Blocker & Herausforderungen

Der finale Blocker ist eine **Inkompatibilität auf Engine-Ebene**:

1.  **Version Mismatch (Error 0x80010007)**: `AX_ENGINE_CreateHandle` schlägt fehl. Dies liegt daran, dass die verfügbaren Qwen3-Modelle mit einer neueren Version des Pulsar2-Compilers (v4.0+) erstellt wurden, als die auf dem System installierte AXCL-Runtime (v3.6.4) unterstützt.
2.  **Hardware-Cross-Compile**: Das Modell in `/opt/m5stack` ist spezifisch für den `AX630C` Chip kompiliert, während die Hardware ein `AX650N` ist.

### 3. Detaillierter Projektplan (Nächste Schritte)

Wir folgen nun diesem strukturierten Ablauf, um die Inferenz produktiv zu schalten:

| Stufe | Aktion | Ziel |
| :--- | :--- | :--- |
| **Schritt 1** | **SDK-Upgrade Research** | Prüfung, ob eine AXCL v4.0 Runtime für das AX650N PCIe-Board verfügbar ist, um die neuen Pulsar2-Modelle zu laden. |
| **Schritt 2** | **Modell-Recompilation** | Falls kein SDK-Upgrade möglich ist: Re-Kompilierung der Qwen-Modelle mit Pulsar2 v3.6.4-kompatiblen Tools. |
| **Schritt 3** | **Inferenz-Integration** | Durchführung von Test-Abfragen via `curl` an `localhost:8000/api/chat` zur Verifizierung der Antwort-Qualität, sobald das Modell lädt. |
| **Schritt 4** | **Systemd-Härtung** | Erstellung finaler Unit-Files für `axera-inference` und `axera-tokenizer` mit Abhängigkeitsmanagement. |
| **Schritt 5** | **Monitoring-Anbindung** | Einbindung der Axera-Metriken in das Fluxibri Grafana Dashboard. |

### 4. Aktuelle Arbeits-Kommandos (Copy-Paste)

Um direkt weiterzumachen, sind folgende Befehle relevant:

**Tokenizer Bridge prüfen:**
```bash
ssh <user>@<CONTROL_PLANE_IP> "pgrep -f axera_hybrid_server.py || nohup python3 /home/codeai/ax-llm/axera_hybrid_server.py > tokenizer.log 2>&1 &"
```

**Inference Server starten (mit absoluten Pfaden):**
```bash
ssh <user>@<CONTROL_PLANE_IP> "cd /home/codeai/ax-llm/build && ./main_api \
--axmodel_num 40 \
--template_filename_axmodel /home/codeai/ax-llm/models/qwen3-0b6/axmodel/qwen2_5_0_6b_p96_l40_v2_d1024_dec_%d.axmodel \
--filename_post_axmodel /home/codeai/ax-llm/models/qwen3-0b6/axmodel/qwen2_5_0_6b_p96_l40_v2_d1024_post.axmodel \
--url_tokenizer_model http://127.0.0.1:8081 \
--filename_tokens_embed /home/codeai/ax-llm/models/qwen3-0b6/axmodel/qwen2_5_0_6b_p96_l40_v2_d1024_embed.bin \
--tokens_embed_num 151936 \
--tokens_embed_size 1024 \
--devices 1"
```

## 6. Testing

Run a smoke test via the internal CLI:

```bash
./ask.sh "Hello, this is a test for the Axera TPU." --backend axera
```
