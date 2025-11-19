# Depth Anything V3 Integration - Umfassende Planung

## Übersicht

**Service**: Depth Anything V3 - Monocular & Multi-View Depth Estimation
**Zweck**: 3D-Tiefenvorhersage aus Bildern/Videos für Benutzer über fluxibri.lan
**Upstream**: https://github.com/ByteDance-Seed/depth-anything-3
**Demo**: https://depth-anything-3.github.io/

## 1. Technische Anforderungen

### Modellvarianten
- **DA3-Small** (0.08B params) - Für Edge-Devices (Pi5, Jetson)
- **DA3-Base** (0.12B params) - Balanced für CPU/GPU
- **DA3-Large** (0.35B params) - Für GPU-Inferenz (AMD RX 7900)
- **DA3-Giant** (1.15B params) - High-End GPU only

### Systemanforderungen
- **Python**: 3.10+
- **PyTorch**: 2.0+
- **GPU**: Optional aber empfohlen (CUDA/ROCm)
- **RAM**: 4-16GB je nach Modellgröße
- **Storage**: ~2-5GB pro Modell

### Abhängigkeiten
```python
torch>=2.0
torchvision
gradio>=4.0  # Für Web UI
xformers  # Optional für Performance
opencv-python
pillow
numpy
```

## 2. Architektur-Design

### Option A: Standalone Service (Empfohlen)
```
┌─────────────────────────────────────────────────┐
│ Ingress (fluxibri.lan/depth-anything)          │
└───────────────┬─────────────────────────────────┘
                │
┌───────────────▼─────────────────────────────────┐
│ Depth Anything V3 Service (ClusterIP)          │
│ - Port 7860 (Gradio UI)                        │
└───────────────┬─────────────────────────────────┘
                │
┌───────────────▼─────────────────────────────────┐
│ Depth Anything V3 Deployment                   │
│ - Gradio Web Interface                         │
│ - REST API Backend                             │
│ - Model Inference Engine                       │
└───────────────┬─────────────────────────────────┘
                │
┌───────────────▼─────────────────────────────────┐
│ Persistent Storage (PVC)                       │
│ - Models: /models                              │
│ - Outputs: /outputs                            │
│ - Uploads: /uploads                            │
└─────────────────────────────────────────────────┘
```

### Option B: Open WebUI Integration
Depth Anything als Pipeline/Tool in Open WebUI einbinden.

## 3. Deployment-Strategie

### Phase 1: Docker-Container bauen
```dockerfile
# File: deploy/docker/depth-anything-v3/Dockerfile
FROM pytorch/pytorch:2.4.0-cuda12.1-cudnn8-runtime

# Für AMD ROCm support alternativ:
# FROM rocm/pytorch:rocm6.0.2_ubuntu22.04_py3.10_pytorch_2.1.2

WORKDIR /app

# System dependencies
RUN apt-get update && apt-get install -y \
    git \
    wget \
    ffmpeg \
    libsm6 \
    libxext6 \
    libxrender-dev \
    && rm -rf /var/lib/apt/lists/*

# Clone repository
RUN git clone https://github.com/ByteDance-Seed/depth-anything-3.git /app/depth-anything-3

# Install Python dependencies
WORKDIR /app/depth-anything-3
RUN pip install --no-cache-dir torch>=2 torchvision
RUN pip install --no-cache-dir -e ".[app,all]"

# Create directories
RUN mkdir -p /models /outputs /uploads

# Expose Gradio port
EXPOSE 7860

# Environment variables
ENV GRADIO_SERVER_NAME=0.0.0.0
ENV GRADIO_SERVER_PORT=7860
ENV MODEL_PATH=/models
ENV OUTPUT_PATH=/outputs

# Start Gradio app
CMD ["python", "app.py"]
```

### Phase 2: Kubernetes Manifests

#### 2.1 PersistentVolumeClaim
```yaml
# File: deploy/k3s/depth-anything-v3-pvc.yaml
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: depth-anything-models
  namespace: kubeai-system
  labels:
    app: depth-anything-v3
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: local-path
  resources:
    requests:
      storage: 10Gi  # Für mehrere Modellvarianten
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: depth-anything-outputs
  namespace: kubeai-system
  labels:
    app: depth-anything-v3
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: local-path
  resources:
    requests:
      storage: 20Gi  # Für generierte 3D-Daten
```

#### 2.2 Deployment
```yaml
# File: deploy/k3s/depth-anything-v3-deployment.yaml
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: depth-anything-v3
  namespace: kubeai-system
  labels:
    app: depth-anything-v3
spec:
  replicas: 1
  strategy:
    type: Recreate  # Wegen PVC ReadWriteOnce
  selector:
    matchLabels:
      app: depth-anything-v3
  template:
    metadata:
      labels:
        app: depth-anything-v3
    spec:
      # GPU-Node targeting
      nodeSelector:
        gpu-type: amd-rdna3  # Für AMD RX 7900
        # ODER für CPU-only:
        # kubeai.org/role: cpu-worker

      tolerations:
      - key: amd.com/gpu
        operator: Equal
        value: present
        effect: NoSchedule

      containers:
      - name: depth-anything
        image: 192.168.1.13:5000/depth-anything-v3:latest
        imagePullPolicy: Always

        ports:
        - containerPort: 7860
          name: gradio
          protocol: TCP

        env:
        - name: MODEL_SIZE
          value: "large"  # small, base, large, giant
        - name: GRADIO_SERVER_NAME
          value: "0.0.0.0"
        - name: GRADIO_SERVER_PORT
          value: "7860"
        - name: MODEL_PATH
          value: "/models"
        - name: OUTPUT_PATH
          value: "/outputs"
        - name: UPLOAD_PATH
          value: "/uploads"
        # Für AMD ROCm:
        - name: HSA_OVERRIDE_GFX_VERSION
          value: "11.0.0"
        - name: ROCM_PATH
          value: "/opt/rocm"

        resources:
          requests:
            cpu: "2"
            memory: 8Gi
          limits:
            cpu: "8"
            memory: 16Gi
            amd.com/gpu: "1"  # GPU Limit

        volumeMounts:
        - name: models
          mountPath: /models
        - name: outputs
          mountPath: /outputs
        - name: uploads
          mountPath: /uploads

        livenessProbe:
          httpGet:
            path: /
            port: 7860
          initialDelaySeconds: 120
          periodSeconds: 30
          timeoutSeconds: 10
          failureThreshold: 3

        readinessProbe:
          httpGet:
            path: /
            port: 7860
          initialDelaySeconds: 60
          periodSeconds: 10
          timeoutSeconds: 5
          failureThreshold: 3

      volumes:
      - name: models
        persistentVolumeClaim:
          claimName: depth-anything-models
      - name: outputs
        persistentVolumeClaim:
          claimName: depth-anything-outputs
      - name: uploads
        emptyDir: {}
```

#### 2.3 Service
```yaml
# File: deploy/k3s/depth-anything-v3-service.yaml
---
apiVersion: v1
kind: Service
metadata:
  name: depth-anything-v3
  namespace: kubeai-system
  labels:
    app: depth-anything-v3
spec:
  type: ClusterIP
  selector:
    app: depth-anything-v3
  ports:
  - port: 7860
    targetPort: 7860
    protocol: TCP
    name: gradio
```

#### 2.4 Ingress
```yaml
# File: deploy/k3s/depth-anything-v3-ingress.yaml
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: depth-anything-v3
  namespace: kubeai-system
  annotations:
    cert-manager.io/cluster-issuer: "letsencrypt-prod"
    nginx.ingress.kubernetes.io/proxy-body-size: "100m"  # Für Video-Uploads
    nginx.ingress.kubernetes.io/proxy-read-timeout: "300"  # 5min für lange Inferenz
    nginx.ingress.kubernetes.io/proxy-send-timeout: "300"
    nginx.ingress.kubernetes.io/websocket-services: "depth-anything-v3"  # Gradio WebSockets
spec:
  ingressClassName: nginx
  tls:
  - hosts:
    - depth-anything.fluxibri.lan
    secretName: depth-anything-tls
  rules:
  - host: depth-anything.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: depth-anything-v3
            port:
              number: 7860
```

## 4. Model Download & Caching

### Initiale Model-Downloads
```yaml
# File: deploy/k3s/depth-anything-v3-model-init.yaml
---
apiVersion: batch/v1
kind: Job
metadata:
  name: depth-anything-model-init
  namespace: kubeai-system
spec:
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: model-downloader
        image: python:3.10
        command:
        - /bin/bash
        - -c
        - |
          pip install huggingface-hub

          # Download models
          python3 << 'EOF'
          from huggingface_hub import snapshot_download

          models = [
              "depth-anything/Depth-Anything-V3-Small",
              "depth-anything/Depth-Anything-V3-Base",
              "depth-anything/Depth-Anything-V3-Large",
          ]

          for model in models:
              print(f"Downloading {model}...")
              snapshot_download(
                  repo_id=model,
                  local_dir=f"/models/{model.split('/')[-1]}",
                  local_dir_use_symlinks=False
              )

          print("All models downloaded successfully!")
          EOF

        volumeMounts:
        - name: models
          mountPath: /models

      volumes:
      - name: models
        persistentVolumeClaim:
          claimName: depth-anything-models
```

## 5. Hardware-Targeting-Strategie

### GPU-Deployment (AMD RX 7900 XT/XTX)
```yaml
nodeSelector:
  gpu-type: amd-rdna3
  kubeai.org/device: amd-gpu

resources:
  limits:
    amd.com/gpu: "1"

env:
- name: MODEL_SIZE
  value: "large"  # Oder "giant" für maximale Qualität
```

### CPU-Deployment (Pi5 oder AMD CPU)
```yaml
nodeSelector:
  kubeai.org/role: cpu-worker
  # Oder für AMD CPU:
  # kubernetes.io/arch: amd64

resources:
  requests:
    cpu: "4"
    memory: 6Gi
  limits:
    cpu: "8"
    memory: 12Gi

env:
- name: MODEL_SIZE
  value: "small"  # Oder "base" für bessere Qualität
```

## 6. UI-Anpassungen

### Gradio App Customization
```python
# File: custom_app.py (wird in Docker-Image eingebaut)
import gradio as gr
from depth_anything_3.api import DepthAnything3
import os

# Modell laden
model_size = os.getenv("MODEL_SIZE", "large")
model = DepthAnything3.from_pretrained(f"depth-anything/Depth-Anything-V3-{model_size.capitalize()}")

def predict_depth(image, output_format="depth_map"):
    """Tiefenvorhersage durchführen"""
    result = model.inference(image)

    if output_format == "depth_map":
        return result.depth
    elif output_format == "point_cloud":
        return result.to_ply()
    elif output_format == "3d_mesh":
        return result.to_glb()

    return result

# Gradio Interface
with gr.Blocks(title="Depth Anything V3 - Fluxibri") as demo:
    gr.Markdown("# 🌊 Depth Anything V3 - 3D Tiefenvorhersage")
    gr.Markdown("Lade ein Bild hoch, um eine 3D-Tiefenkarte zu erstellen.")

    with gr.Row():
        with gr.Column():
            input_image = gr.Image(label="Input Bild", type="filepath")
            output_format = gr.Radio(
                ["depth_map", "point_cloud", "3d_mesh"],
                label="Output Format",
                value="depth_map"
            )
            submit_btn = gr.Button("Tiefe berechnen", variant="primary")

        with gr.Column():
            output_display = gr.Image(label="Tiefenkarte")
            download_btn = gr.File(label="Download 3D-Datei")

    submit_btn.click(
        fn=predict_depth,
        inputs=[input_image, output_format],
        outputs=[output_display, download_btn]
    )

    # Beispiel-Bilder
    gr.Examples(
        examples=[
            ["examples/street.jpg", "depth_map"],
            ["examples/portrait.jpg", "point_cloud"],
            ["examples/landscape.jpg", "3d_mesh"],
        ],
        inputs=[input_image, output_format]
    )

if __name__ == "__main__":
    demo.launch(
        server_name="0.0.0.0",
        server_port=7860,
        share=False
    )
```

## 7. Integration mit Open WebUI (Optional)

### Open WebUI Pipeline
```python
# File: deploy/k3s/openwebui/pipelines/depth_anything_pipeline.py
from typing import List, Dict, Any
import requests
import base64

class Pipeline:
    def __init__(self):
        self.name = "Depth Anything V3"
        self.depth_service_url = "http://depth-anything-v3.kubeai-system.svc.cluster.local:7860"

    async def on_startup(self):
        print(f"Depth Anything Pipeline loaded: {self.name}")

    async def on_shutdown(self):
        print(f"Depth Anything Pipeline shutting down: {self.name}")

    def pipe(
        self, user_message: str, model_id: str, messages: List[Dict], body: Dict
    ) -> str:
        """Process depth estimation request"""

        # Extrahiere Bild aus Nachricht
        if "attachments" in body and len(body["attachments"]) > 0:
            image_data = body["attachments"][0]

            # Sende an Depth Anything Service
            response = requests.post(
                f"{self.depth_service_url}/api/predict",
                json={
                    "image": image_data,
                    "output_format": "depth_map"
                }
            )

            if response.status_code == 200:
                result = response.json()
                return f"✅ Tiefenkarte erstellt! [Download]({result['download_url']})"
            else:
                return f"❌ Fehler bei Tiefenvorhersage: {response.text}"

        return "Bitte lade ein Bild hoch, um die Tiefe zu berechnen."
```

## 8. Monitoring & Observability

### Prometheus Metrics
```yaml
# File: deploy/k3s/depth-anything-v3-servicemonitor.yaml
---
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: depth-anything-v3
  namespace: kubeai-system
  labels:
    app: depth-anything-v3
spec:
  selector:
    matchLabels:
      app: depth-anything-v3
  endpoints:
  - port: gradio
    path: /metrics
    interval: 30s
```

### Grafana Dashboard Metriken
- Inference Latency
- Queue Length
- GPU Utilization
- Model Load Time
- Error Rate
- Throughput (images/sec)

## 9. Implementierungs-Roadmap

### Phase 1: Setup (Woche 1)
- [ ] Docker-Image bauen (AMD ROCm support)
- [ ] Lokaler Registry-Push
- [ ] PVC erstellen
- [ ] Model-Download Job ausführen

### Phase 2: Deployment (Woche 1-2)
- [ ] Deployment mit Small-Model auf CPU testen
- [ ] Service & Ingress konfigurieren
- [ ] DNS-Eintrag für depth-anything.fluxibri.lan
- [ ] TLS-Zertifikat einrichten

### Phase 3: GPU-Optimierung (Woche 2)
- [ ] AMD ROCm-Treiber verifizieren
- [ ] Large-Model auf GPU deployen
- [ ] Performance-Testing & Benchmarking
- [ ] Resource Limits optimieren

### Phase 4: UI-Anpassung (Woche 2-3)
- [ ] Custom Gradio-App entwickeln
- [ ] Beispiel-Bilder hinzufügen
- [ ] Multi-Format Export (PLY, GLB, NPZ)
- [ ] Batch-Processing Support

### Phase 5: Integration (Woche 3-4)
- [ ] Open WebUI Pipeline entwickeln
- [ ] n8n-Workflow für Automatisierung
- [ ] Monitoring & Alerting einrichten
- [ ] Dokumentation für Endbenutzer

## 10. Sicherheits- & Performance-Überlegungen

### Sicherheit
- **Input Validation**: Dateigröße-Limits (max 100MB)
- **Rate Limiting**: Max 10 Requests/Minute pro IP
- **Authentication**: Optional OAuth2 via Nginx-Ingress
- **Network Policy**: Nur von Open WebUI/n8n erreichbar

### Performance
- **Model Caching**: Vorgeladene Modelle im RAM
- **Queue System**: Redis-basiert für Batch-Processing
- **GPU Memory Management**: Automatisches Model-Unloading
- **Horizontal Scaling**: Multi-Replica mit Load Balancing (wenn GPU verfügbar)

## 11. Kosten & Ressourcen-Abschätzung

### Storage
- Models: ~5GB
- Outputs (30 Tage Retention): ~20GB
- Gesamt: **25GB**

### Compute (GPU Deployment)
- CPU: 2-4 cores
- RAM: 8-16GB
- GPU: AMD RX 7900 (1 GPU)
- Geschätzte Kosten: **Bereits vorhanden**

### Compute (CPU-only Fallback)
- CPU: 4-8 cores (Pi5)
- RAM: 6-12GB
- Geschätzte Inferenzzeit: 5-30 Sekunden/Bild

## 12. Alternativen & Erweiterungen

### Alternative 1: ComfyUI Integration
Depth Anything als ComfyUI-Node für erweiterte Workflows.

### Alternative 2: REST API Only
Nur API ohne UI, Integration via Open WebUI/n8n.

### Erweiterung 1: Video Processing
Batch-Verarbeitung von Videos Frame-by-Frame.

### Erweiterung 2: 3D Gaussian Splatting
Integration mit NeRF/3DGS für Novel View Synthesis.

## 13. Nächste Schritte

1. **Entscheidung treffen**: GPU vs. CPU Deployment?
2. **Docker-Image bauen**: ROCm oder CUDA?
3. **Testing**: Small-Model auf verfügbarer Hardware testen
4. **Deployment**: kubectl apply -f deploy/k3s/depth-anything-v3/
5. **Verifikation**: https://depth-anything.fluxibri.lan aufrufen

---

**Erstellt**: 2025-11-17
**Autor**: Claude Code
**Status**: Planning Phase
**Review erforderlich**: Ja
