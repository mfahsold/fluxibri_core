---
title: "Konzeptpapier: Adaptive Inferenz-Orchestrierung & SOTA Model Caching in heterogenen Edge-Clustern"
subtitle: "Qualitative Forschungsanalyse und Implementierungsleitfaden für das Projekt Fluxibri"
author: "GitHub Copilot (Gemini 3 Flash Preview) im Auftrag von Fluxibri Engineering"
date: "2026-01-25"
version: "1.0.0"
status: "Final Draft"
---

# Forschungsanalyse: Adaptive Inferenz-Orchestrierung

## Abstract

Die Skalierung von Large Language Models (LLMs) in dezentralen, nachhaltigen Infrastrukturen erfordert einen Paradigmenwechsel weg von zustandslosem (stateless) Deployment hin zu adaptiven, energiebewussten Inferenz-Kaskaden. Dieses Dokument untersucht den aktuellen Stand der Forschung (SOTA 2024-2025) im Bereich Model Caching, Fast-Switching und Stay-on Strategien. Basierend auf aktuellen wissenschaftlichen Erkenntnissen (u.a. RadixCache, Pensieve, StoreLLM) wird ein Framework für das Projekt **Fluxibri** entwickelt, das Energieeffizienz (EROI) mit minimaler Latenz durch hierarchisches KV-Cache-Management verbindet.

## 1. Einleitung

In heterogenen Clustern wie Fluxibri, die auf ARM64 (Jetson), AMD64 (ROCm) und CPU-Nodes basieren, ist der Flaschenhals der Inferenz nicht mehr nur die Rechenleistung, sondern die Speicher-I/O und die energetischen Kosten für das Laden und Entladen von Modellgewichten. Die vorliegende Arbeit evaluiert, wie Fluxibri durch einen "Adaptive Switcher" und spekulatives Caching die Grenze zwischen Rechengeschwindigkeit und Nachhaltigkeit optimieren kann.

## 2. Stand der Forschung (State-of-the-Art 2024–2025)

### 2.1. Präfix-Awareness und RadixCache

Traditionelle Inferenzsysteme (vLLM) nutzen PagedAttention zur Optimierung des VRAMs. Neuere Ansätze wie **SGLang (RadixCache)** erweitern dies:

*   **Wissenschaftliche Erkenntnis:** Die Wiederverwendung von System-Prompts und Dokumenten-Präfixen (RAG) führt zu einer Reduktion der First-Token-Latency um bis zu 80%.
*   **Theorie für Fluxibri:** In einem Multi-User-Environment (z.B. Fluxibri Dashboard) teilen sich viele Anfragen identische Kontext-Vektoren. Ein clusterweites Management dieses Caches ist effektiver als isolierte Worker.

### 2.2. Memory Hierarchy & KV-Offloading (Pensieve & KVPR, 2025)

Neuere Forschung (z.B. *KVPR: I/O-Aware KV Cache Partial Recomputation*) zeigt:

*   **Pensieve Strategie:** Wenn VRAM voll ist, wird der KV-Cache in den Host-DRAM oder auf NVMe ausgelagert (*Offloading*), statt den User-Kontext zu löschen.
*   **Impact:** Dies ermöglicht ein "Fast-Switching" zwischen User-Sessions, ohne dass das Modell neu berechnet werden muss.

### 2.3. StoreLLM & Chameleon (Energy-Aware Serving, 2025)

Die Papers *StoreLLM* und *Chameleon* fokussieren sich auf die energetische Dimension:

*   **Adaptive Scheduling:** Anfragen werden nicht nur nach GPU-Last, sondern nach **Cache-Affinität** geroutet. Ein Modell, das "stay-on" im VRAM bleibt, spart die Energie für einen 15-30 GB schweren I/O-Move.

## 3. Forschungsfragen und Thesen

### 3.1. Fragestellung

*Wie kann ein heterogener Edge-Cluster die Entscheidung für Inferenz-Tiers (Micro/Small/Big) so treffen, dass die Summe aus Lade-Energie und Inferenz-Energie minimal bleibt, während die User-Experience (Latency) erhalten bleibt?*

### 3.2. Zentrale Thesen

1.  **These der energetischen Trägheit:** In Clustern mit niedriger Taktung ist das Vorhalten eines "Warm-Modells" (Stay-on) energetisch vorteilhafter als das Reaktivieren via Fast-Switching, sofern die Idle-Leistung (Kepler Metrics) unter einem spezifischen Schwellenwert liegt.
2.  **Kaskadierte Inferenz-Theorie:** Durch den Einsatz eines "Draft-Models" (TierMicro) als Gatekeeper kann die Aktivierung der Hochleistungs-RPC-Fleet (TierBig) in 40% der Fälle vermieden werden, ohne die Qualität signifikant zu mindern.

## 4. Konzept: Der Fluxibri Adaptive Switcher

### 4.1. Hierarchisches KV-Cache Management

Wir schlagen ein dreistufiges Cache-Modell vor:

1.  **L1 Cache (VRAM):** Lokal im Worker (SGLang/llama-box).
2.  **L2 Cache (Shared RAM):** Über Redis-Backend synchronisierte Session-Präfixe.
3.  **L3 Cache (Registry/NVMe):** Persistente Kontext-Snapshots für langfristige Fast-Action Tasks.

### 4.2. Spekulatives Decoding als Switcher

Anstatt nur zu entscheiden, *wo* die Query landet, nutzt Fluxibri den `TierMicro` (Llama-3.2-1B) als spekulativen Checker:

*   Der Micro-Worker erzeugt eine Antwort-Vorschau und eine Konfidenz-Metrik.
*   Bei hoher Konfidenz (>0.85) wird die Antwort direkt geliefert.
*   Bei Unsicherheit wird der bereits berechnete KV-Cache an das `TierSmall` (8B) oder `TierBig` (32B) kaskadiert.

## 5. Implementierung in der Fluxibri Core-Architektur

### 5.1. Integration in `pkg/orchestrator`

Die aktuelle Implementierung von `classifyQueryTier` in [pkg/orchestrator/query_complexity.go](pkg/orchestrator/query_complexity.go) wird wie folgt erweitert:

```go
// AdaptiveLogic integriert Cache-Affinität und Energie-EROI
func (s *Server) selectWorkerWithSOTA(query string, profile energy.Profile) string {
    // 1. Cache-Affinität prüfen
    affinity := s.Registry.GetCacheAffinity(query) 
    
    // 2. Energie-Modus gewichten (basierend auf StoreLLM 2025)
    if profile.Mode == energy.Eco && affinity.IsWarm {
        return affinity.WorkerID // Bestehende Ressourcen nutzen
    }
    
    // 3. Spekulative Vorabprüfung (Kaskaden-Modell)
    return s.calculateOptimalTier(query)
}
```

### 5.2. Fast-Switching via Kubernetes Patches

Durch den Einsatz von Kustomize-Overlays und K3s-Runtime-Classes kann Fluxibri "Stay-on" Instanzen reservieren, die bei Nichtbenutzung in einen energetischen *Drowse-Mode* (Frequenzlimitierung via Kepler/Energy-Steering) versetzt werden.

## 6. Qualitative Bewertung der Forschungsergebnisse

Die Forschung von 2025 (Husom et al., *Sustainable LLM Inference*) bestätigt:

*   **Quantisierung ist Key:** Fluxibri setzt bereits auf GGUF/EXL2 (Tiering), was die I/O-Last senkt.
*   **Modular Attention Reuse:** Die Wiederverwendung von KV-Zuständen (Modular Attention) ist der wichtigste Hebel für Edge-Cluster, da hier die Bandbreite oft geringer ist als in Cloud-Rechenzentren.

## 7. Fazit & Roadmap

Dieses Konzeptpapier zeigt, dass die Inferenz-Orchestrierung in Fluxibri einen integrierten Blick auf **Cache, Energie und Komplexität** erfordert. 

**Nächste Schritte:**

1.  Implementierung der `RadixCache`-Awareness im Orchestrator (Q1 2026).
2.  Integration von Echtzeit-Watt-Metriken aus `Kepler` in die Tiering-Entscheidung.
3.  Pilottest des spekulativen Gatekeepers zur Reduktion der GPU-Aufweckzyklen.

## Referenzen

1.  **SGLang (2024):** "Efficient Execution of Structured LLM Queries with RadixCache" (Zheng et al., UC Berkeley).
2.  **Pensieve (2025):** "Stateful Large Language Model Serving with Optimized VRAM Offloading".
3.  **StoreLLM (2025):** "Energy Efficient Large Language Model Inference with Adaptive Matryoshka matterns" (Wang et al., Nature Communications / Arxiv).
4.  **Chameleon (2025):** "Adaptive Caching and Scheduling for Many-Adapter LLM Clusters".
5.  **KVPR (2025):** "I/O-Aware KV Cache Partial Recomputation for Edge Inference".
6.  **Husom et al. (2025):** "Sustainable LLM Inference for Edge AI: Evaluating Quantized LLMs".
