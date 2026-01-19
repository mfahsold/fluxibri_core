# LLM API Nutzung (llama-box)

Anleitung zur Nutzung der lokalen LLM-Inference API im Cluster.

## API Endpoint

| Zugriff | Endpoint |
|---------|----------|
| Cluster-intern | `http://llama-box-api.llama-box-system.svc:8080` |
| Extern (NodePort) | `http://<NODE_IP>:30080` |

Beispiel mit codeai-fluxibriserver:
```bash
export LLM_API="http://192.168.1.16:30080"
```

## Schnelltest

```bash
# API-Status pruefen
curl -s $LLM_API/health

# Verfuegbare Modelle auflisten
curl -s $LLM_API/v1/models | jq
```

---

## Chat Completions (OpenAI-kompatibel)

### Einfache Anfrage

```bash
curl -s $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "messages": [
      {"role": "user", "content": "Erklaere mir Kubernetes in einem Satz."}
    ]
  }' | jq '.choices[0].message.content'
```

### Mit System-Prompt

```bash
curl -s $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "messages": [
      {"role": "system", "content": "Du bist ein hilfreicher Coding-Assistent."},
      {"role": "user", "content": "Schreibe eine Python-Funktion die prüft ob eine Zahl prim ist."}
    ],
    "temperature": 0.7,
    "max_tokens": 500
  }' | jq -r '.choices[0].message.content'
```

### Streaming-Antwort

```bash
curl -sN $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "messages": [
      {"role": "user", "content": "Zaehle von 1 bis 10."}
    ],
    "stream": true
  }'
```

---

## Completions (Legacy)

```bash
curl -s $LLM_API/v1/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "prompt": "Die Hauptstadt von Deutschland ist",
    "max_tokens": 50,
    "temperature": 0.0
  }' | jq -r '.choices[0].text'
```

---

## Embeddings

```bash
curl -s $LLM_API/v1/embeddings \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "input": "Das ist ein Beispieltext fuer Embeddings."
  }' | jq '.data[0].embedding | length'
```

---

## Parameter

| Parameter | Typ | Standard | Beschreibung |
|-----------|-----|----------|--------------|
| `model` | string | "default" | Modell-ID (meist "default" oder Modellname) |
| `messages` | array | - | Chat-Verlauf mit role/content |
| `temperature` | float | 0.8 | Kreativitaet (0.0 = deterministisch, 1.0+ = kreativ) |
| `max_tokens` | int | -1 | Max. Ausgabe-Tokens (-1 = unbegrenzt) |
| `top_p` | float | 0.95 | Nucleus Sampling |
| `stream` | bool | false | Streaming-Ausgabe aktivieren |
| `stop` | array | null | Stop-Sequenzen |

---

## Bash-Funktionen fuer schnellen Zugriff

Fuege in deine `~/.bashrc` ein:

```bash
# LLM API Endpoint
export LLM_API="http://192.168.1.16:30080"

# Schnelle Chat-Anfrage
llm() {
  curl -s $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"default\",
      \"messages\": [{\"role\": \"user\", \"content\": \"$*\"}]
    }" | jq -r '.choices[0].message.content'
}

# Streaming Chat
llms() {
  curl -sN $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"default\",
      \"messages\": [{\"role\": \"user\", \"content\": \"$*\"}],
      \"stream\": true
    }" | grep -oP '(?<="content":")[^"]*' | tr -d '\n'
  echo
}

# Code-Assistent
llmcode() {
  curl -s $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"default\",
      \"messages\": [
        {\"role\": \"system\", \"content\": \"Du bist ein erfahrener Software-Entwickler. Antworte praezise mit Code.\"},
        {\"role\": \"user\", \"content\": \"$*\"}
      ],
      \"temperature\": 0.3
    }" | jq -r '.choices[0].message.content'
}
```

Nutzung:
```bash
llm "Was ist ein Kubernetes Pod?"
llms "Zaehle von 1 bis 5"
llmcode "Python: HTTP GET Request mit requests"
```

---

## Fehlerbehebung

### API nicht erreichbar

```bash
# Pod-Status pruefen
kubectl get pods -n llama-box-system

# Logs anzeigen
kubectl logs -n llama-box-system -l app=llama-box,component=server

# Service-Endpoints pruefen
kubectl get endpoints -n llama-box-system llama-box-api
```

### Kein Modell geladen

Die API antwortet, aber gibt leere Antworten:
```bash
# Server-Logs auf Modell-Ladefehler pruefen
kubectl logs -n llama-box-system -l component=server | grep -i "model\|error"
```

### Langsame Antworten

```bash
# GPU-Nutzung auf Worker-Nodes pruefen
kubectl exec -n llama-box-system -it <worker-pod> -- nvidia-smi  # Jetson
kubectl exec -n llama-box-system -it <worker-pod> -- rocm-smi   # AMD
```

---

## Siehe auch

- [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) - Build-Umgebung einrichten
- [llama-box Deployment](../../../deploy/k3s/llama-box/) - Kubernetes-Manifeste
