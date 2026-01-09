---
title: "Fluxibri Video Editor - AI-Powered Video Montage Creator"
updated: 2026-01-09
---

# Fluxibri Video Editor - AI-Powered Video Montage Creator

**Version:** 0.2.2 (GPU Detection + Parallel Processing)
**Status:** Production-Ready

AI-powered video editing with **natural language control**, professional **timeline export**, **GPU acceleration**, and **2024/2025 cutting techniques**.

---

## ⚡ Quick Start (Simple CLI)

```bash
# Navigate to media-worker directory
cd cmd/media-worker

# Check GPU capabilities first
./edit.sh --gpu-check

# Hitchcock style - balanced quality
./edit.sh hitchcock

# Action style - high quality
./edit.sh action --hq

# MTV style - fast render
./edit.sh mtv --fast

# Maximum quality (slow, uses AI upscaling)
./edit.sh dynamic --max
```

### Available Styles

| Shortcut | Style | Description |
|----------|-------|-------------|
| `h`, `hitchcock` | Hitchcock Suspense | Long takes → explosive climax |
| `a`, `action` | Blockbuster Action | Michael Bay rapid cuts |
| `m`, `mtv` | MTV Music Video | 2000s fast-paced energy |
| `d`, `doc` | Documentary | Natural, observational |
| `min`, `minimalist` | Art Film | Meditative long takes |
| `w`, `wes` | Wes Anderson | Symmetrical, whimsical |

### Quality Presets

| Option | Speed | Quality | Effects |
|--------|-------|---------|---------|
| *(none)* | ~5 min | Good | Enhance only |
| `--fast` | ~2 min | Basic | None |
| `--hq` | ~10 min | High | Stabilize + Enhance |
| `--max` | ~30+ min | Maximum | All (incl. AI Upscale) |

---

## 🎬 Full Docker Commands

### Basic Usage
```bash
docker run --rm \
  -e CREATIVE_PROMPT="Edit like Hitchcock" \
  -v $(pwd)/gallery_data:/data \
  fluxibri-video-editor:latest
```

### Maximum Quality
```bash
docker run --rm \
  -e CREATIVE_PROMPT="Cinematic masterpiece" \
  -e STABILIZE=true \
  -e UPSCALE=true \
  -e ENHANCE=true \
  -e FFMPEG_PRESET=veryslow \
  -e FFMPEG_THREADS=0 \
  -v $(pwd)/gallery_data:/data \
  fluxibri-video-editor:latest
```

### Fast Preview
```bash
docker run --rm \
  -e CREATIVE_PROMPT="Fast MTV style" \
  -e ENHANCE=false \
  -e FFMPEG_PRESET=ultrafast \
  -v $(pwd)/gallery_data:/data \
  fluxibri-video-editor:latest
```

---

## 🎯 Natural Language Prompts

The Creative Director understands natural language and maps it to editing parameters:

### Direct Style Keywords (Instant - no LLM needed)
```bash
"Edit like Hitchcock"           → hitchcock template
"Fast MTV style"                → mtv template  
"Wes Anderson whimsical"        → wes_anderson template
"Documentary realism"           → documentary template
"Michael Bay action"            → action template
"Minimalist art film"           → minimalist template
```

### Custom Prompts (Uses LLM via Ollama)
```bash
"Create suspense with long takes then explosive action"
"Elegant gallery video with smooth transitions"
"High energy music video with beat-synced cuts"
"Calm meditative piece with breathing room"
```

---

## ⚙️ Environment Variables Reference

### Core Settings
| Variable | Default | Description |
|----------|---------|-------------|
| `CREATIVE_PROMPT` | - | Natural language editing prompt |
| `CUT_STYLE` | `dynamic` | Legacy fallback: fast/slow/hyper/dynamic |
| `NUM_VARIANTS` | `1` | Number of output variations |

### Quality & Effects
| Variable | Default | Description |
|----------|---------|-------------|
| `STABILIZE` | `false` | Video stabilization (deshake) |
| `UPSCALE` | `false` | AI upscaling (Real-ESRGAN 2x) ⚠️ Slow |
| `ENHANCE` | `true` | Color/sharpness enhancement |

### Performance
| Variable | Default | Description |
|----------|---------|-------------|
| `FFMPEG_THREADS` | `0` | CPU threads (0 = all cores) |
| `FFMPEG_PRESET` | `medium` | ultrafast/fast/medium/slow/veryslow |
| `PARALLEL_ENHANCE` | `true` | Parallele Clip-Enhancement |
| `MAX_PARALLEL_JOBS` | `CPU-2` | Max parallele Jobs |
| `USE_GPU` | `auto` | GPU-Modus: auto/vulkan/v4l2/none |

### Export
| Variable | Default | Description |
|----------|---------|-------------|
| `EXPORT_TIMELINE` | `false` | Export .otio + .edl |
| `GENERATE_PROXIES` | `false` | Generate editing proxies |

---

## 📋 Quick Reference Card

### Commands für maximale Qualität

```bash
# 🏆 MAXIMUM QUALITY (AI Upscaling, ~30+ min)
docker run --rm \
  -e CREATIVE_PROMPT="Cinematic masterpiece with elegant pacing" \
  -e STABILIZE=true -e UPSCALE=true -e ENHANCE=true \
  -e FFMPEG_PRESET=veryslow -e FFMPEG_THREADS=0 \
  -v $(pwd)/gallery_data:/data fluxibri-video-editor:latest

# ⭐ HIGH QUALITY (Ohne AI Upscaling, ~10 min)
docker run --rm \
  -e CREATIVE_PROMPT="Cinematic masterpiece" \
  -e STABILIZE=true -e ENHANCE=true \
  -e FFMPEG_PRESET=slow -e FFMPEG_THREADS=0 \
  -v $(pwd)/gallery_data:/data fluxibri-video-editor:latest

# 🚀 SCHNELLE VORSCHAU (~2 min)
docker run --rm \
  -e CREATIVE_PROMPT="Fast MTV style" \
  -e ENHANCE=false -e FFMPEG_PRESET=ultrafast \
  -v $(pwd)/gallery_data:/data fluxibri-video-editor:latest
```

### Prompt-Keyword-Referenz (kein LLM nötig!)

| Keyword | → Style | Effekt |
|---------|---------|--------|
| `hitchcock`, `suspense`, `thriller` | hitchcock | Lange Takes → explosive Climax |
| `action`, `blockbuster`, `explosive` | action | Rapid Cuts, Fibonacci |
| `mtv`, `music video`, `energetic` | mtv | 1-2 Beat Cuts, maximale Energie |
| `documentary`, `natural`, `observational` | documentary | 8-16 Beats, smooth |
| `minimalist`, `calm`, `meditative` | minimalist | 16-32 Beats, Zen |
| `wes anderson`, `whimsical`, `symmetry` | wes_anderson | 4-8 Beats, Crossfade |
| `cinematic`, `elegant`, `masterpiece` | hitchcock | Professionell, dynamisch |
| `professional`, `smooth` | documentary | Natürlich, elegant |
| `gallery`, `artistic` | minimalist | Lang, meditativ |

---

## 🎬 Key Features

### 1. Natural Language Control (NEW in v0.2!)
Direct your edits in plain English:
- `"Edit this like a Hitchcock thriller"`
- `"Fast-paced MTV music video style"`
- `"Calm meditative with long shots"`

The **Creative Director** (LLM-powered) translates your vision into editing decisions.

### 2. Cinematic Style Templates
6 professionally-crafted styles:
- **Hitchcock:** Suspenseful long takes → explosive climax
- **Wes Anderson:** Symmetrical, whimsical perfection
- **MTV:** Fast-paced 2000s energy
- **Documentary:** Natural, observational pacing
- **Minimalist:** Meditative art-film aesthetic
- **Action:** Michael Bay explosions & rapid cuts

### 3. Advanced 2024/2025 Cutting Techniques
- **Fibonacci Pacing:** Organic rhythm (1-1-2-3-5-8...)
- **Match Cuts:** Visual similarity detection
- **Invisible Cuts:** Cut during motion blur
- **Position-Aware:** Intro → Build → Climax → Outro
- **Energy-Aware Beats:** Sync to music BPM + energy

### 4. Professional Timeline Export
Export to NLEs (DaVinci, Premiere, FCP):
- **OpenTimelineIO (.otio)** - Industry standard
- **CMX 3600 EDL (.edl)** - Universal compatibility
- **Proxy Generation** - H.264 half-res for smooth editing
- **Project Package** - Media + Proxies + Timeline + Metadata

---

## 🚀 Quick Examples

### Natural Language Editing
```bash
docker run --rm \
  -e CREATIVE_PROMPT="Edit this like a Hitchcock thriller" \
  -e EXPORT_TIMELINE=true \
  -v $(pwd)/footage:/data/input:ro \
  -v $(pwd)/music:/data/music:ro \
  -v $(pwd)/output:/data/output \
  fluxibri-video-editor:latest
```

### Timeline Export for Premiere/DaVinci
```bash
docker run --rm \
  -e CREATIVE_PROMPT="Fast MTV style" \
  -e EXPORT_TIMELINE=true \
  -e GENERATE_PROXIES=true \
  -v $(pwd)/gallery_data:/data \
  fluxibri-video-editor:latest
```

**Output:** `gallery_montage_v1_PROJECT/` with:
- `.otio` timeline (import into DaVinci/Premiere)
- `.edl` fallback (universal)
- `proxies/` for smooth editing
- `metadata.json` with full edit data

---

## 📐 Architecture

```
Natural Language Input → Creative Director (LLM) → JSON Instructions
    ↓
Smart Worker (Cutting Engine)
    ├─ Scene Detection (PySceneDetect)
    ├─ Beat/Energy Analysis (librosa)
    ├─ Optical Flow Perfect Cuts
    ├─ Match Cut Detection
    ├─ Invisible Cut Placement
    └─ Position-Aware Pacing
    ↓
Final Montage + Timeline Export (.otio + .edl + proxies)
```

---

## 🎨 Cinematic Styles Reference

| Style | Prompt Example | Characteristics |
|-------|---------------|-----------------|
| **Hitchcock** | `"Edit like Hitchcock"` | Long establishing shots (8-16 beats) → rapid climax (1 beat), high contrast |
| **Wes Anderson** | `"Whimsical like Wes Anderson"` | Steady 4-8 beat cuts, wide shots, warm pastels, symmetry |
| **MTV** | `"Fast MTV 2000s energy"` | 1-2 beat constant cuts, vibrant colors, all high-action |
| **Documentary** | `"Documentary realism"` | 8-16 beat long takes, natural pacing, minimal grading |
| **Minimalist** | `"Calm and meditative"` | 16-32 beat very long takes, desaturated, still camera |
| **Action** | `"Michael Bay explosive"` | 1-3 beat fast cuts, Fibonacci build, vibrant high-contrast |

---

## 🛠️ Configuration (ENV Variables)

### Natural Language Control

| Variable | Default | Description |
|----------|---------|-------------|
| `CREATIVE_PROMPT` | `""` | Natural language directive (e.g., "Edit like Hitchcock") |
| `DIRECTOR_MODEL` | `llama3.1:70b` | LLM model for Creative Director (Ollama) |
| `OLLAMA_HOST` | `http://host.docker.internal:11434` | Ollama API endpoint |

### Timeline Export

| Variable | Default | Description |
|----------|---------|-------------|
| `EXPORT_TIMELINE` | `false` | Export OTIO + EDL for NLEs |
| `GENERATE_PROXIES` | `false` | Create H.264 proxy files |

### Cutting Style (Legacy, overridden by `CREATIVE_PROMPT`)

| Variable | Values | Description |
|----------|--------|-------------|
| `CUT_STYLE` | `dynamic`, `fast`, `hyper`, `slow` | Predefined pacing |

### Visual Enhancement

| Variable | Default | Description |
|----------|---------|-------------|
| `ENHANCE` | `true` | CAS sharpening + color boost |
| `STABILIZE` | `false` | Video stabilization |
| `UPSCALE` | `false` | AI upscaling (Real-ESRGAN) |

### AI Scene Analysis

| Variable | Default | Description |
|----------|---------|-------------|
| `ENABLE_AI_FILTER` | `false` | LLM scene quality filtering |
| `OLLAMA_MODEL` | `llava` | Vision model for analysis |

---

## 📦 Timeline Export: NLE Integration

### Importing into DaVinci Resolve
1. Set `EXPORT_TIMELINE=true`
2. Find `{project}_PROJECT/` in output
3. **File → Import → Timeline → .otio**
4. ✅ Timeline imported!

### Importing into Adobe Premiere Pro
1. **File → Import → .edl**
2. Select CMX format
3. ✅ Timeline imported!

### Working with Proxies
If `GENERATE_PROXIES=true`:
- Edit with proxies (smooth performance)
- Relink to originals for final export
- Proxies: 960x540 H.264 @ 5Mbps

---

## 🔬 Technical Details

### Optical Flow Perfect Cuts
- **Algorithm:** OpenCV Farneback
- **Sampling:** Every 500ms
- **Threshold:** 75th percentile motion

### Match Cut Detection
- **Algorithm:** HSV histogram correlation
- **Bonus:** +30 points for >0.7 similarity

### Invisible Cut Placement
- **Algorithm:** Laplacian blur detection
- **Bonus:** +15 points for >0.6 blur

### Position-Aware Pacing

| Phase | Progress | Pattern | Purpose |
|-------|----------|---------|---------|
| Intro | 0-20% | 8-8-8-4 | Establish |
| Build | 20-40% | 8-5-3-2-1 | Fibonacci acceleration |
| Climax | 40-75% | 1-1-1-2-1-1-3 | Maximum variation |
| Outro | 75-100% | 8-4-8 | Wind down |

---

## 🐛 Troubleshooting

**"Creative Director not available"**
→ Ensure `creative_director.py`, `style_templates.py` exist

**"Cannot connect to Ollama"**
→ Start Ollama: `ollama serve` + `ollama pull llama3.1:70b`

**"OpenTimelineIO not installed"**
→ Rebuild: `docker build --no-cache`

---

## 📚 References

- **Film Editing Pro 2024:** Track-position pacing theory
- **Descript Underlord:** Conversational editing interface
- **Academy Software Foundation:** OpenTimelineIO standard
- **DirectorLLM:** LLM-based cinematography

---

## 📄 License

Apache 2.0

---

**Maintainer:** Matthias Fahsold <hello@fluxibri.com>
**GitHub:** [github.com/mfahsold/fluxibri_core](https://github.com/mfahsold/fluxibri_core)

🎬 **Happy Editing!**
