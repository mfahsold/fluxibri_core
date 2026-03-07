# Models (Compose Local)

Dieses Verzeichnis enthält die lokalen GGUF-Modelle für `deploy/compose/docker-compose.yml`.

## Standardmodell (empfohlen)

- `qwen2.5-3b-instruct-q4_k_m.gguf`

Download im aktuellen Ordner:

```bash
wget https://huggingface.co/Qwen/Qwen2.5-3B-Instruct-GGUF/resolve/main/qwen2.5-3b-instruct-q4_k_m.gguf
```

## Fallback (kleiner, schneller, geringere Qualität)

- `qwen2.5-0.5b-instruct-q8_0.gguf`

```bash
wget https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q8_0.gguf
```

## Für verschiedene Personas

- **Einsteiger:** Beim Standardmodell bleiben und nur `docker compose up -d` nutzen.
- **Developer:** Für bessere Extraktion/RAG das 3B-Modell verwenden.
- **Operator:** Bei RAM-/Thermikdruck temporär auf 0.5B wechseln.

## Wenn der Dateiname abweicht

Modellpfad in `../docker-compose.yml` unter `llama-box -> command -> --model` anpassen.
