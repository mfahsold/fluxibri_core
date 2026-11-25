# Jetson deployment

The gate is small; the host is the interesting part. This assumes JetPack 6,
an Orin with at least 32 GB, and an account named `fluxibri`.

## 1. Base

```bash
sudo adduser --system --group --home /opt/fluxibri fluxibri
sudo -u fluxibri mkdir -p /opt/fluxibri/models
```

## 2. Ternary-capable llama.cpp

Upstream llama.cpp and Ollama both load the ternary weights and produce
gibberish. Build or download the PrismML aarch64 build instead, verify it on
a short prompt, and only then install it:

```bash
sudo -u fluxibri cp llama-server /opt/fluxibri/llama-server
sudo -u fluxibri chmod +x /opt/fluxibri/llama-server
```

## 3. Model

Copy the 27B GGUF to `/opt/fluxibri/models/bonsai-27b.gguf`. It is not in Git
and must not be. If you only run the small tier, point `MODEL_LARGE` at the
9B alias and skip this file.

## 4. Units

```bash
sudo cp llama.service powergate.service /etc/systemd/system/
sudo -u fluxibri git clone <this repo> /opt/fluxibri/powergate
sudo cp powergate.env.example /opt/fluxibri/powergate.env
sudo chmod 600 /opt/fluxibri/powergate.env && sudo chown fluxibri /opt/fluxibri/powergate.env
sudo editor /opt/fluxibri/powergate.env
sudo systemctl daemon-reload && sudo systemctl enable --now llama powergate
```

## 5. Prove it

```bash
curl -s localhost:8090/healthz
curl -s localhost:8090/power | python3 -m json.tool   # signals + decision
curl -s localhost:8090/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"bonsai-27b","messages":[{"role":"user","content":"ping"}]}'
```

At night with a low battery the last call must answer `503` with a
`Retry-After` header. If it does not, the budget is not wired up.

There is no UI in this repository on purpose. Any OpenAI-compatible client
works against the gate; point it at `http://127.0.0.1:8090/v1`.
