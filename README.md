# llm_local

**Beschreibung**  
Dieses Repository enthält einen lokal ausführbaren, ressourcenschonenden Multi-LLM-Stack.

- Retriever (FAISS-basiert)
- Kleine und große LLM-Worker (llama-cpp + Hugging Face)
- gRPC-Orchestrator

## Voraussetzungen

- Python 3.11+
- Poetry (zur Verwaltung der Abhängigkeiten)
- optionally: CUDA/GPU, falls ein GPU-fähiges Hugging Face Modell verwendet werden soll

## Installation

1. Repository klonen:
   ```bash
   git clone https://.../llm_local.git
   cd llm_local
   ```
