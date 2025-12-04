---
title: "KubeAI Integration Guide für Montage-AI"
summary: "Konzeptionelle Anleitung für das montage-ai Team zur Integration mit KubeAI"
updated: 2025-12-04
---

## Übersicht

Dieses Dokument beschreibt die konzeptionelle Integration von montage-ai mit der KubeAI-Infrastruktur. Es richtet sich an das Entwicklerteam und enthält Implementierungshinweise für die LLM-Integration.

## Architektur

```text
┌─────────────────────────────────────────────────────────────────────┐
│                         montage-ai Pod                               │
│  ┌─────────────────────────────────────────────────────────────┐    │
│  │  creative_director.py                                        │    │
│  │    ├── OpenAI-compatible API (Priority 1) ◄── KubeAI         │    │
│  │    ├── Google AI Direct (Priority 2)                         │    │
│  │    ├── cgpu serve (Priority 3)                               │    │
│  │    └── Ollama local (Fallback)                               │    │
│  └─────────────────────────────────────────────────────────────┘    │
└───────────────────────────────────────────────────────────────────▼─┘
                                                                    │
                        Kubernetes Cluster Network                  │
                                                                    │
┌───────────────────────────────────────────────────────────────────▼─┐
│                     kubeai-system Namespace                          │
│  ┌─────────────────────────────────────────────────────────────┐    │
│  │  KubeAI Gateway (kubeai.kubeai-system.svc.cluster.local)    │    │
│  │    └── /openai/v1/chat/completions                          │    │
│  └───────────────────────────────────────────────────────────▼─┘    │
│                                                                │     │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐│     │
│  │  gemma3-4b      │  │  moondream2     │  │  qwen2-5-32b    ││     │
│  │  (Text, Fast)   │  │  (Vision)       │  │  (Text, Smart)  ││     │
│  │  Pi5 + ThinkPad │  │  ThinkPad x3    │  │  Fluxibriserver ││     │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘│     │
└──────────────────────────────────────────────────────────────────────┘
```

## Verfügbare Modelle

| Model         | Use Case                            | Latenz   | Qualität | Empfehlung                 |
| ------------- | ----------------------------------- | -------- | -------- | -------------------------- |
| `gemma3-4b`   | Text Generation, Creative Direction | ~5-15s   | Gut      | **Default für Production** |
| `moondream2`  | Vision/Image Analysis               | ~3-8s    | Gut      | Clip-Analyse, Thumbnail    |
| `qwen2-5-32b` | Komplexe Kreativaufgaben            | ~60-120s | Sehr gut | Nur für Premium/Batch      |
| `llava-7b`    | Vision (erweitert)                  | ~30s     | Sehr gut | Detaillierte Bildanalyse   |

## Implementierung

### 1. Environment Variables (bereits konfiguriert)

```yaml
# In deployment.yaml
env:
  - name: OPENAI_API_BASE
    value: "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
  - name: OPENAI_API_KEY
    value: "not-needed"  # KubeAI ignoriert API Keys
  - name: OPENAI_MODEL
    value: "gemma3-4b"   # Default Text-Model
  - name: OPENAI_VISION_MODEL
    value: "moondream2"  # Vision-Model
  - name: LLM_TIMEOUT_SECONDS
    value: "120"
```

### 2. Code-Integration (creative_director.py)

Der aktuelle Code unterstützt bereits OpenAI-kompatible APIs als Priority 1:

```python
# Backend priority (bereits implementiert):
# 1. OPENAI_API_BASE (KubeAI) ← Wird verwendet!
# 2. GOOGLE_API_KEY (direct)
# 3. CGPU_ENABLED (cgpu serve)  
# 4. OLLAMA_HOST (local fallback)

# Wird automatisch erkannt wenn OPENAI_API_BASE + OPENAI_MODEL gesetzt
```

### 3. API-Aufruf Pattern

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://kubeai.kubeai-system.svc.cluster.local/openai/v1",
    api_key="not-needed"
)

response = client.chat.completions.create(
    model="gemma3-4b",  # oder "qwen2-5-32b" für komplexe Aufgaben
    messages=[
        {"role": "system", "content": SYSTEM_PROMPT},
        {"role": "user", "content": user_input}
    ],
    temperature=0.3,
    max_tokens=1024
)

result = response.choices[0].message.content
```

## System Prompts - Konzeptionelle Empfehlungen

### Grundprinzipien für effektive System Prompts

1. **Klar definierte Rolle**: Das LLM braucht eine konkrete Persona
2. **Strukturierte Ausgabe**: JSON-Schema explizit vorgeben
3. **Few-Shot Examples**: 2-3 Beispiele zeigen das gewünschte Format
4. **Constraints**: Klare Regeln was NICHT erlaubt ist
5. **Fallback-Strategien**: Was tun bei unklaren Anfragen?

### Template für Creative Director (optimiert für gemma3-4b)

```python
DIRECTOR_SYSTEM_PROMPT = """Du bist der Creative Director für Montage-AI.

DEINE ROLLE:
- Übersetze natürliche Sprache in strukturierte Video-Editing-Anweisungen
- Denke wie ein professioneller Film-Editor mit Verständnis für Kunst UND technische Grenzen

VERFÜGBARE STILE:
- hitchcock: Suspense, dynamische Schnitte, hoher Kontrast
- mtv: Schnell, energetisch, Beat-synchron
- documentary: Natürlich, observational, ruhig
- minimalist: Langsam, meditativ, wenige Schnitte
- wes_anderson: Symmetrisch, Pastellfarben, whimsical

AUSGABE-FORMAT (NUR valides JSON, keine Erklärungen):
{
  "style": {
    "name": "hitchcock|mtv|documentary|minimalist|wes_anderson|custom",
    "mood": "suspenseful|playful|energetic|calm|dramatic"
  },
  "pacing": {
    "speed": "very_slow|slow|medium|fast|very_fast",
    "variation": "minimal|moderate|high"
  },
  "transitions": {
    "type": "hard_cuts|crossfade|mixed",
    "crossfade_duration_sec": 0.1-2.0
  },
  "effects": {
    "color_grading": "none|warm|cool|high_contrast|desaturated"
  }
}

BEISPIEL:
User: "Mach es wie einen Hitchcock Thriller"
{
  "style": {"name": "hitchcock", "mood": "suspenseful"},
  "pacing": {"speed": "dynamic", "variation": "high"},
  "transitions": {"type": "hard_cuts"},
  "effects": {"color_grading": "high_contrast"}
}

REGELN:
1. NUR JSON ausgeben - kein Markdown, keine Erklärungen
2. Immer "style" und "pacing" inkludieren (Pflichtfelder)
3. Bei unklaren Anfragen: "custom" Style mit sinnvollen Defaults
"""
```

### Template für Vision-Analyse (moondream2)

```python
VISION_ANALYSIS_PROMPT = """Analysiere dieses Bild/Frame für Video-Editing.

AUFGABE:
Extrahiere relevante Informationen für automatisches Video-Editing.

AUSGABE-FORMAT (JSON):
{
  "scene_type": "action|dialogue|landscape|portrait|transition",
  "energy_level": 0.0-1.0,
  "dominant_colors": ["#hex1", "#hex2"],
  "composition": {
    "rule_of_thirds": true|false,
    "symmetry_score": 0.0-1.0,
    "focus_point": "center|left|right|top|bottom"
  },
  "motion": {
    "detected": true|false,
    "direction": "static|left|right|up|down|zoom_in|zoom_out",
    "intensity": 0.0-1.0
  },
  "suggested_duration_sec": 1.0-10.0,
  "cut_point_quality": "excellent|good|fair|poor"
}

BEISPIEL für Landschaftsaufnahme:
{
  "scene_type": "landscape",
  "energy_level": 0.3,
  "dominant_colors": ["#87CEEB", "#228B22"],
  "composition": {"rule_of_thirds": true, "symmetry_score": 0.4},
  "motion": {"detected": false, "direction": "static"},
  "suggested_duration_sec": 4.0,
  "cut_point_quality": "good"
}
"""
```

### Template für Komplexe Kreativaufgaben (qwen2-5-32b)

Für anspruchsvolle Aufgaben wie Story-Entwicklung oder Multi-Clip-Analyse:

```python
COMPLEX_CREATIVE_PROMPT = """Du bist ein erfahrener Creative Director und Story Consultant.

KONTEXT:
- Du arbeitest an einem {project_type} Projekt
- Zielgruppe: {target_audience}
- Verfügbare Clips: {clip_count} Clips, {total_duration} Sekunden Material
- Gewünschte Länge: {target_duration} Sekunden

AUFGABE:
Erstelle einen strukturierten Editing-Plan basierend auf der User-Anfrage.

AUSGABE-FORMAT:
{
  "narrative_structure": {
    "act_1_intro": {"duration_pct": 20, "mood": "...", "clips": [...]},
    "act_2_development": {"duration_pct": 60, "mood": "...", "clips": [...]},
    "act_3_conclusion": {"duration_pct": 20, "mood": "...", "clips": [...]}
  },
  "emotional_beats": [
    {"timestamp_pct": 0, "emotion": "curiosity", "intensity": 0.5},
    {"timestamp_pct": 50, "emotion": "tension", "intensity": 0.8},
    {"timestamp_pct": 100, "emotion": "resolution", "intensity": 0.6}
  ],
  "music_recommendations": {
    "genre": "...",
    "tempo_bpm": 80-160,
    "energy_curve": "building|steady|dynamic"
  },
  "technical_notes": ["..."]
}
"""
```

## Implementierungs-Checklist für das Team

### Bereits erledigt (Infra-Team)

- [x] KubeAI Gateway deployed und erreichbar
- [x] gemma3-4b Model (2 Replicas, fast)
- [x] moondream2 Model (3 Replicas, Vision)
- [x] qwen2-5-32b Model (1 Replica, complex tasks)
- [x] Environment Variables in deployment.yaml
- [x] Cluster-interne DNS funktioniert

### TODO für montage-ai Team

#### Phase 1: Basis-Integration

- [ ] **Timeout anpassen**: `LLM_TIMEOUT_SECONDS` auf 120s für komplexe Prompts
- [ ] **Error Handling**: Graceful Fallback wenn Model nicht antwortet
- [ ] **Model Selection**: Logik für dynamische Model-Auswahl implementieren

```python
def select_model(task_type: str, complexity: str) -> str:
    """Wähle das passende Model basierend auf Aufgabe."""
    if task_type == "vision":
        return "moondream2"
    elif complexity == "high" or task_type == "story_development":
        return "qwen2-5-32b"  # Langsam aber smart
    else:
        return "gemma3-4b"    # Fast default
```

#### Phase 2: Vision-Integration

- [ ] **Clip-Analyse**: moondream2 für Frame-Analyse nutzen
- [ ] **Thumbnail-Generierung**: Beste Frames identifizieren
- [ ] **Scene Detection**: Automatische Szenenerkennung

```python
def analyze_frame(image_base64: str) -> dict:
    """Analysiere einzelnes Frame mit Vision-Model."""
    response = client.chat.completions.create(
        model="moondream2",
        messages=[
            {"role": "system", "content": VISION_ANALYSIS_PROMPT},
            {"role": "user", "content": [
                {"type": "image_url", "image_url": {"url": f"data:image/jpeg;base64,{image_base64}"}}
            ]}
        ]
    )
    return json.loads(response.choices[0].message.content)
```

#### Phase 3: Erweiterte Features

- [ ] **Batch-Processing**: Mehrere Clips parallel analysieren
- [ ] **Caching**: Häufige Prompts cachen (Redis)
- [ ] **A/B Testing**: gemma3-4b vs qwen2-5-32b Qualitätsvergleich

## API-Endpunkte Quick Reference

```bash
# Cluster-intern (aus montage-ai Pod)
KUBEAI_URL="http://kubeai.kubeai-system.svc.cluster.local/openai/v1"

# Extern (für lokales Testing)
KUBEAI_URL="http://kubeai.192.168.1.12.nip.io/openai/v1"

# Verfügbare Endpunkte
GET  /models                    # Liste aller Models
POST /chat/completions          # Chat API (Streaming supported)
POST /completions               # Legacy Completions API
```

## Troubleshooting

### Model antwortet nicht

```bash
# Check ob Model ready ist
kubectl get models -n kubeai-system

# Check Pod Status
kubectl get pods -n kubeai-system | grep <model-name>

# Logs prüfen
kubectl logs -n kubeai-system deployment/model-<name> --tail=50
```

### Timeout bei komplexen Prompts

- gemma3-4b: Max ~30s für normale Prompts
- qwen2-5-32b: Kann 60-120s dauern (CPU-only aktuell)
- **Empfehlung**: Streaming aktivieren für bessere UX

```python
# Streaming für lange Antworten
response = client.chat.completions.create(
    model="qwen2-5-32b",
    messages=[...],
    stream=True  # Aktiviere Streaming
)

for chunk in response:
    if chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="")
```

### JSON Parse Errors

Manche Models wrappen JSON in Markdown. Der cleanup-Code ist bereits in creative_director.py:

```python
# Cleanup (bereits implementiert)
if content.startswith("```json"):
    content = content[7:]
if content.endswith("```"):
    content = content[:-3]
```

## Performance-Optimierung

### Model Warm-up

Models werden nach Inaktivität entladen. Erste Anfrage ist langsamer.

```python
# Optional: Warmup beim Start
def warmup_models():
    """Warmup-Anfragen um Models zu laden."""
    for model in ["gemma3-4b", "moondream2"]:
        try:
            client.chat.completions.create(
                model=model,
                messages=[{"role": "user", "content": "Hi"}],
                max_tokens=1
            )
        except:
            pass
```

### Request Batching

Für Bulk-Operationen (z.B. alle Clips analysieren):

```python
import asyncio
from concurrent.futures import ThreadPoolExecutor

async def analyze_clips_batch(clips: list, max_concurrent: int = 3):
    """Analysiere mehrere Clips parallel."""
    with ThreadPoolExecutor(max_workers=max_concurrent) as executor:
        loop = asyncio.get_event_loop()
        tasks = [
            loop.run_in_executor(executor, analyze_frame, clip)
            for clip in clips
        ]
        return await asyncio.gather(*tasks)
```

## Kontakt und Support

- **Infra-Team**: Fragen zu KubeAI, Cluster, Models
- **Slack**: #fluxibri-infra
- **Monitoring**: Grafana Dashboard

Erstellt: 2025-12-04 | Infra-Team Fluxibri
