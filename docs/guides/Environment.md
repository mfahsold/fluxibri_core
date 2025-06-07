---
title: Environment-Variablen
summary: Liste aller wichtigen Environment-Variablen und ihrer Bedeutung.
updated: 2025-06-07
---

> **Note**: English is the main project language. This guide is still in German and awaits translation. Contributions are welcome.
# Environment-Variablen

Dieser Leitfaden sammelt alle wichtigen Einstellungen aus `.env`. Die Werte werden beim Start von `Settings()` geladen und lassen sich bei Bedarf via CLI-Flag überschreiben.

## Redis

| Variable | Bedeutung |
| --- | --- |
| `REDIS_HOST` | Hostname des Redis-Servers |
| `REDIS_PORT` | Portnummer von Redis |
| `REDIS_URL` | Komplette Redis-URL (setzt Host/Port außer Kraft) |

## Modellpfade

| Variable | Bedeutung |
| --- | --- |
| `SMALL_MODEL_PATH` | Pfad zum kleinen Phi-3-Modell |
| `BIG_MODEL_PATH` | Pfad zum großen Mistral-Modell |
| `BIG_MODEL_NAME` | internes Alias für das große Modell |
| `FAISS_INDEX_PATH` | Ablageort des FAISS-Index |
| `DOC_INDEX_PATH` | Datei für den Dokument-Index |
| `EMBEDDING_MODEL_NAME` | Hugging-Face Name des Embedding-Modells |
| `SMALL_MODEL_REPO` | Hugging‑Face Repo des kleinen Modells |
| `BIG_MODEL_REPO` | Repo des großen Modells |
| `MODEL_CACHE` | Basisverzeichnis für alle Modelle |
| `PHI3_PATH` | Alias für `SMALL_MODEL_PATH` unter `MODEL_CACHE` |
| `MISTRAL_PATH` | Alias für `BIG_MODEL_PATH` unter `MODEL_CACHE` |

## Kontextaufbau

| Variable | Bedeutung |
| --- | --- |
| `CTX_DOC_DIR` | Ordner mit einzulesenden Dokumenten |
| `CTX_PERSIST_PATH` | Persistente Index-Datei des Kontextbuilders |
| `CTX_EMBED_MODEL` | Embedding-Modell für den Kontextbuilder |
| `CTX_TOP_K` | Anzahl zurückgegebener Dokumente |
| `CTX_STORE` | Backend für den Kontextindex (`llama`, `memvid`, `hybrid`/`parallel`) |

## gRPC-Server

| Variable | Bedeutung |
| --- | --- |
| `ORCHESTRATOR_HOST` | Hostname des gRPC-Orchestrators |
| `ORCHESTRATOR_GRPC_PORT` | gRPC-Port des Orchestrators |

## Monitoring

| Variable | Bedeutung |
| --- | --- |
| `PROM_PORT` | Port des Prometheus-Exporters |

## Binaries

| Variable | Bedeutung |
| --- | --- |
| `REDIS_SERVER_BIN` | Pfad zum `redis-server`-Binary |
| `REDIS_CONF` | Redis-Konfigurationsdatei |

## Node Registry

| Variable | Bedeutung |
| --- | --- |
| `NODES_FILE` | Pfad zur YAML-Datei mit registrierten Worker-Knoten; wird beim
  Start validiert |

Das File lässt sich über die Umgebung überschreiben, etwa in `.env`:

```bash
NODES_FILE=/home/user/custom_nodes.yaml
```

## Generation

| Variable | Bedeutung |
| --- | --- |
| `MAX_NEW_TOKENS` | Maximale Tokenzahl pro Antwort |

## Wake-on-LAN

| Variable | Bedeutung |
| --- | --- |
| `BIG_MODEL_WOL_MAC` | MAC-Adresse für Wake-on-LAN |
| `BIG_MODEL_WOL_IP` | Broadcast-Adresse zum Aufwecken |
| `BIG_MODEL_WOL_PORT` | UDP-Port für Wake-on-LAN |

## Energiesteuerung

| Variable | Bedeutung |
| --- | --- |
| `ENG_ECO_THRESH` | Batterie‑Grenzwert für Eco-Modus |
| `ENG_PERF_THRESH` | Batterie‑Grenzwert für Performance |
| `ENG_ECO_PV` | PV‑Schwelle für Eco-Modus |
| `ENG_PERF_PV` | PV‑Schwelle für Performance |
| `ENG_PV_FORECAST_URL` | Optionaler Endpoint für PV-Prognose (24 h) |
| `ENERGY_ENDPOINT` | Endpoint zur Abfrage von Energiedaten |

## Externe Dienste

| Variable | Bedeutung |
| --- | --- |
| `BRIGHTDATA_KEY` | API‑Key für externes Scraping |

## Individuelle Pfade

Viele Variablen nutzen Standardpfade wie `/opt/fluxibri`. Wer eigene
Verzeichnisse einsetzen möchte, kann die Pfade in der `.env` überschreiben.

```bash
MODEL_CACHE=/mnt/ssd/models
SMALL_MODEL_PATH=/mnt/ssd/models/phi3.gguf
BIG_MODEL_PATH=/mnt/ssd/models/mistral.gguf
```

Die Tabellen oben listen alle verfügbaren Pfadvariablen.
