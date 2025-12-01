---
title: "Media Worker Cluster Integration Plan (Archived)"
summary: Archived integration blueprint for the former Fluxibri media worker; active development continues in the montage-ai repository
updated: 2025-12-01
---

> **Archived 2025-12-01**: Das Media-Worker-Projekt wurde in das eigenständige Repository `montage-ai` ausgelagert. Dieser Plan bleibt als Referenz erhalten; bitte neue Issues/Änderungen im `montage-ai` Repo umsetzen. Cluster-Deployments sollten ab jetzt auf die dort gepflegten Images/Manifeste verweisen.

# Media Worker - Cluster Integration Plan

**Ziel:** Integration des optimierten `smart_worker.py` (AI Video Editor) in den Fluxibri Cluster-Stack als produktionsreife Automation-Pipeline.

---

## 📋 Übersicht

### Was ist Media Worker?

Ein **AI-gesteuerter Video-Editor** der:
- Videos automatisch zu Music-Montages schneidet
- Beat-synchrone Cuts mit Energy-Analysis erstellt
- LLaVA nutzt für intelligente Scene-Selection
- Optical Flow für "Perfect Cut" Start-Points
- Upscaling, Stabilization, Enhancement unterstützt

### Integration in Fluxibri Stack

Media Worker wird als **n8n-Workflow-gesteuerte Service** deployed:

```
User Upload (n8n) → Media Worker (Job Queue) → MinIO Storage → User Download
                          ↓
                    Ollama/LLaVA (AI Analysis)
                          ↓
                    Energy-aware Scheduler (GPU Jobs)
```

---

## 🏗️ Architektur

### Option A: n8n-Triggered Worker (Empfohlen)

**Flow:**
1. **n8n Webhook**: User uploaded Video + Music via Open WebUI oder Direct API
2. **n8n Workflow**:
   - Files zu MinIO Storage
   - Triggert Media Worker via Redis Queue
3. **Media Worker**:
   - Pulled Files von MinIO
   - Ruft Ollama/LLaVA für Scene Analysis
   - Prozessiert Video (Cutting, Upscaling)
   - Uploaded Result zu MinIO
4. **n8n Callback**: Notify user via Open WebUI/Email

**Vorteile:**
- ✅ Nutzt existierende n8n-Infrastruktur
- ✅ Keine neue UI nötig (Open WebUI + n8n UI)
- ✅ Redis Queue = horizontale Skalierung
- ✅ Energy-aware Scheduling via Worker Placement

**Architektur-Diagramm:**
```
┌─────────────────────────────────────────────────────────────┐
│                    Fluxibri Cluster                          │
│                                                              │
│  ┌──────────────┐   ┌─────────────┐   ┌─────────────────┐  │
│  │ Open WebUI   │──>│ n8n Webhook │──>│ Redis Queue     │  │
│  │ (Upload UI)  │   │ (Trigger)   │   │ (job:media:123) │  │
│  └──────────────┘   └─────────────┘   └────────┬────────┘  │
│                                                 │           │
│  ┌──────────────────────────────────────────────▼────────┐  │
│  │          Media Worker Pod (Kubernetes)               │  │
│  │  ┌─────────────────────────────────────────────────┐ │  │
│  │  │ smart_worker.py (Enhanced)                      │ │  │
│  │  │  - Scene Detection (PySceneDetect)              │ │  │
│  │  │  - AI Analysis (via Ollama/LLaVA)               │ │  │
│  │  │  - Music Analysis (librosa)                     │ │  │
│  │  │  - Perfect Cut (Optical Flow)                   │ │  │
│  │  │  - Video Assembly (MoviePy)                     │ │  │
│  │  └────────────┬────────────────────────────────────┘ │  │
│  │               │                                       │  │
│  │               ▼                                       │  │
│  │  ┌─────────────────────────┐  ┌──────────────────┐  │  │
│  │  │ Ollama Service          │  │ MinIO Storage    │  │  │
│  │  │ (LLaVA Vision Model)    │  │ (Input/Output)   │  │  │
│  │  └─────────────────────────┘  └──────────────────┘  │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐   │
│  │ Energy-Aware Scheduler                               │   │
│  │  - GPU Jobs nur bei Solar > 50% (Optional)           │   │
│  │  - Defer heavy Upscaling zu Off-Peak                 │   │
│  └──────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────┘
```

---

### Option B: Standalone Service (Später)

**Alternative:** Eigene Web-UI wie ComfyUI

**Vorteile:**
- ✅ Dedizierte UX für Video-Editing
- ✅ Real-time Preview
- ✅ Advanced Controls (Timeline, Keyframes)

**Nachteile:**
- ❌ Mehr Entwicklungsaufwand
- ❌ Separate UI zu maintainen

**Empfehlung:** Starte mit **Option A** (n8n), migriere zu **Option B** bei Bedarf.

---

## 📦 Deployment-Strategie

### Phase 1: Docker Compose (Development)

**Neue Datei:** `deploy/compose/docker-compose.media-worker.yml`

```yaml
version: "3.8"

services:
  media-worker:
    build:
      context: ../../cmd/media-worker
      dockerfile: Dockerfile
    container_name: fluxibri-media-worker
    restart: unless-stopped

    environment:
      # Ollama Integration
      OLLAMA_HOST: "http://ollama:11434"
      OLLAMA_MODEL: "llava"

      # Redis Queue
      REDIS_URL: "redis://:${REDIS_PASSWORD}@redis:6379/0"
      JOB_QUEUE: "jobs.media"

      # MinIO Storage
      MINIO_ENDPOINT: "http://minio:9000"
      MINIO_ACCESS_KEY: "${MINIO_ROOT_USER}"
      MINIO_SECRET_KEY: "${MINIO_ROOT_PASSWORD}"
      MINIO_BUCKET: "media-worker"

      # Worker Configuration
      CUT_STYLE: "dynamic"
      ENABLE_AI_FILTER: "true"
      STABILIZE: "false"
      UPSCALE: "false"  # Expensive, nur on-demand
      ENHANCE: "true"
      NUM_VARIANTS: "1"

      # GPU (Optional)
      NVIDIA_VISIBLE_DEVICES: "all"

    volumes:
      # Temporary processing
      - media-worker-temp:/tmp

    depends_on:
      - redis
      - minio
      - ollama

    # GPU Support (optional)
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]

volumes:
  media-worker-temp:
    driver: local
```

**Usage:**
```bash
docker compose -f docker-compose.yml -f docker-compose.media-worker.yml up -d
```

---

### Phase 2: Kubernetes (Production)

**Neue Datei:** `deploy/k3s/apps/media-worker/media-worker.yaml`

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: media-worker
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: media-worker
  namespace: media-worker
spec:
  replicas: 1  # Scale basierend auf Load
  selector:
    matchLabels:
      app: media-worker
  template:
    metadata:
      labels:
        app: media-worker
        tier: compute-heavy
    spec:
      # Node Selector für GPU Nodes
      nodeSelector:
        nvidia.com/gpu: "true"

      containers:
      - name: media-worker
        image: registry.fluxibri.lan/media-worker:latest

        env:
        - name: OLLAMA_HOST
          value: "http://ollama.kubeai.svc:11434"

        - name: REDIS_URL
          valueFrom:
            secretKeyRef:
              name: redis-credentials
              key: url

        - name: MINIO_ENDPOINT
          value: "http://minio.minio.svc:9000"

        - name: MINIO_ACCESS_KEY
          valueFrom:
            secretKeyRef:
              name: minio-credentials
              key: access-key

        - name: MINIO_SECRET_KEY
          valueFrom:
            secretKeyRef:
              name: minio-credentials
              key: secret-key

        resources:
          requests:
            memory: "4Gi"
            cpu: "2"
            nvidia.com/gpu: "1"  # Request 1 GPU
          limits:
            memory: "16Gi"
            cpu: "8"
            nvidia.com/gpu: "1"

        volumeMounts:
        - name: temp-storage
          mountPath: /tmp

      volumes:
      - name: temp-storage
        emptyDir:
          sizeLimit: 50Gi  # Large enough for video processing
---
apiVersion: v1
kind: Service
metadata:
  name: media-worker
  namespace: media-worker
spec:
  selector:
    app: media-worker
  ports:
  - port: 8080
    targetPort: 8080
    name: health
```

**GPU Scheduling Labels:**
```yaml
# Energy-aware GPU Placement
nodeSelector:
  nvidia.com/gpu: "true"
  energy-source: "solar"  # Prefer solar-powered nodes
  gpu-tier: "mid"         # T4, RTX 3060, etc.
```

---

## 🔌 Integration Points

### 1. n8n Workflow Template

**Neue Datei:** `integrations/applications/n8n/workflows/media-worker-automation.json`

```json
{
  "name": "Media Worker - Video Montage",
  "nodes": [
    {
      "type": "n8n-nodes-base.webhook",
      "name": "Upload Trigger",
      "parameters": {
        "path": "/media-worker/upload",
        "responseMode": "lastNode",
        "options": {
          "binaryData": true
        }
      }
    },
    {
      "type": "n8n-nodes-base.function",
      "name": "Prepare Job",
      "parameters": {
        "functionCode": "// Extract files and create job metadata\nconst videoFile = $binary.video;\nconst musicFile = $binary.music;\nconst jobId = `job_${Date.now()}`;\n\nreturn {\n  json: {\n    job_id: jobId,\n    user_id: $json.user_id,\n    cut_style: $json.cut_style || 'dynamic',\n    video_filename: videoFile.fileName,\n    music_filename: musicFile.fileName\n  },\n  binary: {\n    video: videoFile,\n    music: musicFile\n  }\n};"
      }
    },
    {
      "type": "n8n-nodes-base.awsS3",
      "name": "Upload to MinIO",
      "parameters": {
        "operation": "upload",
        "bucketName": "media-worker-input",
        "fileName": "={{$json.job_id}}/{{$binary.video.fileName}}",
        "binaryData": true,
        "binaryPropertyName": "video"
      },
      "credentials": {
        "aws": "MinIO Credentials"
      }
    },
    {
      "type": "n8n-nodes-base.redis",
      "name": "Queue Job",
      "parameters": {
        "operation": "lpush",
        "key": "jobs.media",
        "value": "={{JSON.stringify($json)}}"
      },
      "credentials": {
        "redis": "Redis Cluster"
      }
    },
    {
      "type": "n8n-nodes-base.respondToWebhook",
      "name": "Return Job ID",
      "parameters": {
        "respondWith": "json",
        "responseBody": "={{JSON.stringify({job_id: $json.job_id, status: 'queued'})}}"
      }
    }
  ],
  "connections": {
    "Upload Trigger": {
      "main": [[{"node": "Prepare Job"}]]
    },
    "Prepare Job": {
      "main": [[{"node": "Upload to MinIO"}]]
    },
    "Upload to MinIO": {
      "main": [[{"node": "Queue Job"}]]
    },
    "Queue Job": {
      "main": [[{"node": "Return Job ID"}]]
    }
  }
}
```

**Usage in Open WebUI:**
1. User uploads Video + Music
2. Open WebUI macht POST zu `/media-worker/upload`
3. n8n queued Job → Media Worker prozessiert
4. User erhält Notification wenn fertig

---

### 2. Worker Script Modifications

**Neue Datei:** `cmd/media-worker/worker.py` (Wrapper für Queue-Handling)

```python
import os
import json
import redis
import boto3
from smart_worker import create_montage_v2  # Enhanced version

# Redis Connection
redis_client = redis.from_url(os.environ['REDIS_URL'])

# MinIO Connection
s3_client = boto3.client(
    's3',
    endpoint_url=os.environ['MINIO_ENDPOINT'],
    aws_access_key_id=os.environ['MINIO_ACCESS_KEY'],
    aws_secret_access_key=os.environ['MINIO_SECRET_KEY']
)

BUCKET = os.environ.get('MINIO_BUCKET', 'media-worker')
JOB_QUEUE = os.environ.get('JOB_QUEUE', 'jobs.media')

def process_job(job_data):
    """Process a single video editing job."""
    job_id = job_data['job_id']

    print(f"📋 Processing job {job_id}")

    # 1. Download files from MinIO
    video_key = f"{job_id}/video.mp4"
    music_key = f"{job_id}/music.mp3"

    s3_client.download_file(BUCKET, video_key, '/data/input/video.mp4')
    s3_client.download_file(BUCKET, music_key, '/data/music/music.mp3')

    # 2. Run enhanced smart_worker
    cut_style = job_data.get('cut_style', 'dynamic')
    os.environ['CUT_STYLE'] = cut_style

    output_path = create_montage_v2(variant_id=1)

    # 3. Upload result to MinIO
    output_key = f"{job_id}/output.mp4"
    s3_client.upload_file(output_path, BUCKET, output_key)

    # 4. Update job status in Redis
    redis_client.hset(f"job:{job_id}", "status", "completed")
    redis_client.hset(f"job:{job_id}", "output_url", f"s3://{BUCKET}/{output_key}")

    print(f"✅ Job {job_id} completed")

def main():
    """Worker main loop - poll Redis queue."""
    print("🚀 Media Worker started, waiting for jobs...")

    while True:
        # Blocking pop from Redis queue
        _, job_json = redis_client.brpop(JOB_QUEUE)

        try:
            job_data = json.loads(job_json)
            process_job(job_data)
        except Exception as e:
            print(f"❌ Job failed: {e}")
            # Optionally: Dead-letter queue

if __name__ == "__main__":
    main()
```

---

### 3. Open WebUI Integration

**Custom Pipeline:** `integrations/applications/open-webui/pipelines/media_worker_pipeline.py`

```python
from typing import List, Optional
import requests

class Pipeline:
    class Valves(BaseModel):
        MEDIA_WORKER_ENDPOINT: str = Field(
            default="http://n8n:5678/webhook/media-worker/upload",
            description="n8n webhook endpoint for media worker"
        )

    def __init__(self):
        self.type = "filter"
        self.name = "Media Worker - Video Montage"
        self.valves = self.Valves()

    async def on_valves_updated(self):
        pass

    async def inlet(self, body: dict, user: Optional[dict] = None) -> dict:
        # Detect if user uploaded video + music files
        messages = body.get("messages", [])
        last_message = messages[-1] if messages else {}

        files = last_message.get("files", [])
        video_files = [f for f in files if f.get("type") == "video"]
        audio_files = [f for f in files if f.get("type") == "audio"]

        if video_files and audio_files:
            # Trigger media worker via n8n
            response = requests.post(
                self.valves.MEDIA_WORKER_ENDPOINT,
                files={
                    "video": video_files[0]["data"],
                    "music": audio_files[0]["data"]
                },
                data={
                    "user_id": user.get("id") if user else "anonymous",
                    "cut_style": "dynamic"  # Could parse from user message
                }
            )

            job_data = response.json()

            # Inject assistant message with job ID
            body["messages"].append({
                "role": "assistant",
                "content": f"🎬 Video montage job started! Job ID: {job_data['job_id']}\n\nI'll notify you when it's ready (~2-5 minutes)."
            })

        return body
```

---

## ⚡ Energy-Aware Scheduling

### GPU Job Deferral

**Strategy:** Video processing ist GPU-intensiv aber **nicht zeitkritisch**.

**Implementierung:**

```yaml
# K8s CronJob für Energy-Aware Processing
apiVersion: batch/v1
kind: CronJob
metadata:
  name: media-worker-solar-batch
  namespace: media-worker
spec:
  # Run every hour during solar peak (10:00-16:00)
  schedule: "0 10-16 * * *"
  jobTemplate:
    spec:
      template:
        spec:
          nodeSelector:
            energy-source: "solar"
          containers:
          - name: batch-processor
            image: registry.fluxibri.lan/media-worker:latest
            env:
            - name: BATCH_MODE
              value: "true"
            - name: PROCESS_BACKLOG
              value: "true"  # Process queued jobs
```

**Logic:**
1. Real-time requests → immediate processing (any GPU)
2. Batch requests → queued for solar hours
3. Energy-aware scheduler routes to solar nodes

---

## 📊 Monitoring & Observability

### Prometheus Metrics

**Neue Datei:** `cmd/media-worker/metrics.py`

```python
from prometheus_client import Counter, Histogram, Gauge, start_http_server

# Metrics
jobs_total = Counter('media_worker_jobs_total', 'Total jobs processed', ['status'])
job_duration = Histogram('media_worker_job_duration_seconds', 'Job processing time')
queue_depth = Gauge('media_worker_queue_depth', 'Current queue depth')
gpu_utilization = Gauge('media_worker_gpu_util_percent', 'GPU utilization')

def record_job_complete(duration_seconds, status='success'):
    jobs_total.labels(status=status).inc()
    job_duration.observe(duration_seconds)

# Start metrics server
start_http_server(8080)  # Prometheus scrapes :8080/metrics
```

**Grafana Dashboard:**
- Jobs/hour throughput
- Average processing time
- Queue backlog (trigger scale-up wenn >10)
- GPU utilization during solar hours vs. grid hours

---

## 🚀 Rollout-Plan

### Woche 1: Development Setup
- [ ] Code-Optimierungen implementieren (Perfect Cut, Transitions, Energy Analysis)
- [ ] Docker Compose Setup testen
- [ ] n8n Workflow erstellen
- [ ] MinIO Bucket + Redis Queue Setup

### Woche 2: Kubernetes Deployment
- [ ] Kubernetes Manifests erstellen
- [ ] GPU Node Labeling (energy-source, gpu-tier)
- [ ] Test-Deployment auf Single Node

### Woche 3: Integration Testing
- [ ] Open WebUI Pipeline testen
- [ ] n8n End-to-End Flow
- [ ] Energy-Aware Scheduling validieren

### Woche 4: Production Rollout
- [ ] Monitoring (Prometheus/Grafana)
- [ ] Dokumentation finalisieren (`integrations/applications/media-worker/README.md`)
- [ ] Community Announcement

---

## 🎯 Success Metrics

**MVP Success Criteria:**
- ✅ User kann Video + Music via Open WebUI uploaden
- ✅ n8n triggert Media Worker automatisch
- ✅ Processing dauert <5min für 30s Output (1080p)
- ✅ 90%+ Jobs laufen während Solar-Stunden (wenn Energy-aware enabled)
- ✅ Queue kann >5 concurrent Jobs handlen

**Scale Metrics:**
- 100 Jobs/Tag @ 1 GPU Node
- P95 Processing Time <10min
- 0 failed jobs (robust error handling)

---

## 📚 Nächste Schritte

1. **Implementiere Code-Optimierungen** (Perfect Cut, Transitions, Energy Analysis) → `smart_worker_v2.py`
2. **Erstelle Docker Compose Setup** → `deploy/compose/docker-compose.media-worker.yml`
3. **n8n Workflow Template** → `integrations/applications/n8n/workflows/media-worker-automation.json`
4. **Test End-to-End** → Upload via Open WebUI → Check MinIO Output
5. **Kubernetes Deployment** → Scale to 3 GPU Nodes
6. **Documentation** → `integrations/applications/media-worker/README.md`

---

**Status:** 📋 **Ready for Implementation**

Soll ich mit **Schritt 1** (Code-Optimierungen) oder **Schritt 2** (Docker Compose Setup) beginnen?
