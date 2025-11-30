---
title: "Fluxibri Media Worker - Smart Video Editor"
summary: "Documentation of the hybrid AI/Algorithmic video editing pipeline."
updated: 2025-11-30
---

# Fluxibri Media Worker (Smart Video Editor)

Der Media Worker ist ein intelligenter Video-Editor, der Rohmaterial automatisch zu musiksynchronen Montagen verarbeitet. Er nutzt einen hybriden Ansatz aus modernen KI-Modellen und klassischen Computer-Vision-Algorithmen.

## 🧠 Architektur & Funktionsweise

Das System arbeitet als lineare Pipeline ("Wasserfall-Modell"), die Entscheidungsprozesse eines menschlichen Editors emuliert.

### 1. KI-Komponenten (Künstliche Intelligenz)
Diese Module nutzen neuronale Netze für semantisches Verständnis und Bildverbesserung.

*   **AI Director (Inhaltsanalyse):**
    *   **Technik:** Vision-Language Model (VLM) via Ollama (z.B. LLaVA).
    *   **Funktion:** Analysiert Frames semantisch.
    *   **Output:** JSON-Metadaten:
        *   `quality`: Ist das Bild brauchbar? (YES/NO)
        *   `action`: Bewegungsintensität (high/low)
        *   `shot`: Einstellungsgröße (wide/close-up)
    *   **Nutzung:** Der Editor wählt Szenen passend zur Musikenergie (z.B. High Energy Musik -> High Action Szene).

*   **AI Upscaling (Optional):**
    *   **Technik:** Real-ESRGAN (ncnn/Vulkan).
    *   **Funktion:** Erhöht die Auflösung (2x/4x) und restauriert Details.
    *   **Nutzung:** Wird bei Bedarf für qualitativ minderwertiges Quellmaterial aktiviert.

### 2. Algorithmische Komponenten (Signalverarbeitung)
Diese Module basieren auf mathematischer Analyse ohne "KI-Verständnis".

*   **Der "Perfekte Schnitt" (Optical Flow):**
    *   **Technik:** Farneback Optical Flow (OpenCV).
    *   **Funktion:** Berechnet Bewegungsvektoren zwischen Frames.
    *   **Nutzung:** Findet den "Action Peak" innerhalb einer Szene, um den Clip genau dort zu starten (statt zufällig).

*   **Musik-Analyse:**
    *   **Technik:** Librosa (DSP).
    *   **Funktion:**
        *   **Beat Tracking:** Findet den Takt (BPM, Onsets) für synchrone Schnitte.
        *   **RMS Energy:** Analysiert die Lautstärke-Kurve, um zwischen ruhigen und intensiven Passagen zu unterscheiden.

*   **Szenenerkennung:**
    *   **Technik:** PySceneDetect (Histogramm-Differenz).
    *   **Funktion:** Zerlegt lange Rohvideos automatisch in einzelne Szenen (Cuts).

### 3. Die Pipeline (Ablauf)

1.  **Ingest:** Scannen von `/data/input` (Video) und `/data/music` (Audio).
2.  **Analyse:**
    *   Audio: Beat-Grid und Energiekurve erstellen.
    *   Video: Szenenerkennung und (optional) AI-Tagging.
3.  **Decision (Der "Editor"):**
    *   Wählt einen Schnitt-Stil (z.B. "Dynamic", "Fast", "Slow").
    *   Iteriert durch den Song Beat für Beat.
    *   Wählt für jeden Takt den passenden Videoclip aus (basierend auf Regeln: "Keine Wiederholungen", "Shot-Variation" (nicht Wide auf Wide), "Energy-Matching").
    *   Wendet Regeln an: "Keine Wiederholungen", "Shot-Variation" (nicht Wide auf Wide), "Energy-Matching".
4.  **Processing (Der "Renderer"):**
    *   Extrahiert den optimalen Ausschnitt (Optical Flow).
    *   Wendet Filter an (Stabilisierung, Color Grading).
    *   Erzeugt Übergänge (Crossfade bei Low-Energy).
5.  **Export:** Rendern als MP4 via MoviePy/FFmpeg.

## 🚀 Nutzung

Starten über das Hilfsskript (baut den Container und mountet `gallery_data`):

```bash
./scripts/run_media_worker.sh
```

### Konfiguration (Environment Variables)

| Variable | Default | Beschreibung |
|----------|---------|--------------|
| `CUT_STYLE` | `dynamic` | Schnittstil: `fast`, `slow`, `hyper`, `dynamic` |
| `ENABLE_AI_FILTER` | `false` | Aktiviert den AI Director (benötigt Ollama) |
| `UPSCALE` | `false` | Aktiviert AI Upscaling (langsam!) |
| `STABILIZE` | `false` | Aktiviert Videostabilisierung |
| `NUM_VARIANTS` | `1` | Anzahl der zu erstellenden Versionen |

## 📦 Versionierung

*   **Current:** v0.0.1 (Planned Release)
