# Models (minimal)

Für den lokalen Minimalstart wird genau dieses Modell erwartet:

- `qwen2.5-0.5b-instruct-q8_0.gguf`

Download im aktuellen Ordner:

```bash
wget https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q8_0.gguf
```

Sollte die Datei anders heißen, entweder umbenennen oder den Pfad in `../docker-compose.yml` unter `llama-box -> command -> --model` anpassen.
