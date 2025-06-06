---
title: Retrieval-Benchmarks
summary: Anleitung zur Messung von Recall@k und Latenz.
updated: 2025-06-06
---

# Retrieval-Benchmarks

Dieses Skript misst die Performance des Retrievers anhand eines kleinen Referenz-Datensatzes.

## Vorbereitung

Stelle sicher, dass alle Abhängigkeiten installiert sind und der Index geladen werden kann:

```bash
poetry install --with dev
```

## Benchmark starten

Das Skript `scripts/bench_retrieval.py` lädt die Abfragen aus `tests/pacts/llmservice.json`. Es ruft den Retriever über `fluxibri.retriever.builder.get_retriever()` auf und misst die Zeit pro Suche.

```bash
poetry run python scripts/bench_retrieval.py --k 4 --format md
```

Die Ergebnisse landen standardmäßig in `reports/retrieval_bench.md`. Optional kannst du ein anderes Dataset oder Ausgabeformat angeben:

```bash
poetry run python scripts/bench_retrieval.py --dataset myqueries.json --format csv --output reports/custom.csv
```

Der Report listet jede Anfrage mit Latenz und Recall@k sowie den Durchschnittswert.
