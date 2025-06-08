---
title: MP4 Vector Store
summary: Experimenteller Ansatz, um Dokument-Embeddings in einer MP4-Datei abzulegen und blitzschnell zu durchsuchen.
updated: 2025-06-07
---

# MP4 Vector Store (Memvid)

Dieser Ansatz speichert alle Text-Embeddings in einer einzelnen MP4-Datei. Die Python-Bibliothek [**memvid**](https://github.com/Olow304/memvid) übernimmt das Encoding und stellt einen simplen Retriever bereit.

## Motivation
- Persistenter Speicher ohne separate Datenbank
- Sequentielle Lesezugriffe versprechen schnelle Suchzeiten
- Auch auf leistungsschwacher Hardware wie dem Raspberry Pi 5 einsetzbar

## Funktionsweise
1. Dokumente werden mit Docling eingelesen und in Chunks aufgeteilt.
2. `MemvidEncoder` berechnet Embeddings und schreibt sie in ein MP4-Video.
3. `MemvidRetriever` liest die Datei sequenziell aus und findet ähnliche Chunks.

```mermaid
flowchart TD
    D[Docling] --> E[MemvidEncoder]
    E --> V[(MP4-Video)]
    subgraph Memvid
        V --> I[Index]
    end
    I --> R[Retriever]
    R --> C((Context Builder))
```

## Nutzung

Aktiviert wird der Store über `CTX_STORE=memvid` in der `.env`. Fehlt die Bibliothek oder das Video, fällt Fluxibri automatisch auf den klassischen LlamaIndex zurück. Im experimentellen Hybridmodus (`CTX_STORE=hybrid`) werden Memvid und LlamaIndex parallel abgefragt. Die MP4-Datei liegt standardmäßig neben `llama_index.json`.

## Ausblick

Der Ansatz befindet sich im Experimentierstadium. Erste Tests deuten auf sub‑sekundäre Retrievalzeiten bei Millionen Chunks hin. Damit könnte Fluxibri langfristig komplett ohne separate Vektor-DB auskommen.

### Offene Schritte

- **CTX-20** – Reindex startet nur, wenn der Energie-Manager den Modus "performance" meldet.
- **CTX-21** – Neue oder geänderte Dokumente sollen inkrementell in das Video eingebettet werden, statt jedes Mal alles neu zu kodieren.
- **CTX-22** – Der HybridRetriever wird die Abfrage von Memvid und LlamaIndex parallel ausführen, um die Latenz zu senken.
- **CTX-23** – Fehlt das ``memvid``-Paket, gibt Fluxibri künftig einen klaren Hinweis im Log aus.
