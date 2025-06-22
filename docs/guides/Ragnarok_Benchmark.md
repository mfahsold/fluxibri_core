---
title: Ragnar\u00f6k Benchmark
summary: How to run the built-in Ragnar\u00f6k benchmark suite.
updated: 2025-07-31
---

# Ragnar\u00f6k Benchmark

Fluxibri integrates a minimal wrapper around the [Ragnar\u00f6k](https://arxiv.org/abs/2406.16828) framework. The benchmark expects a JSONL dataset containing query, answer and prediction fields.

The upstream repository vanished for now, so a tiny stub lives under
`third_party/ragnarok` to keep the build green. Replace it with the
official code once the project reappears.

This benchmark assumes the stack was started via [Quickstart](Quickstart.md).


```bash
go run ./cmd/ragnarok -dataset path/to/samples.jsonl
```

The tool prints the accuracy across all examples:

```
Ragnar\u00f6k benchmark accuracy 0.85 (17/20)
```

## Goal of Ragnar\u00f6k

Ragnar\u00f6k benchmarks retrieval augmented generation systems. It measures how
often a prediction exactly matches the provided answer. Fluxibri bundles only a
minimal local implementation, but the dataset structure mirrors the full
framework.

## Example dataset

Each line of the JSONL file contains a `query`, the correct `answer`, and a
`prediction` produced by your system:

```json
{"query":"How tall is Everest?","answer":"8848m","prediction":"8848m"}
{"query":"Capital of France","answer":"Paris","prediction":"Lyon"}
{"query":"First man on the moon","answer":"Neil Armstrong","prediction":"Neil Armstrong"}
```

## Advantages

- Schneller Genauigkeitswert zum Vergleich unterschiedlicher Retrieval-Strategien
- Einfach erweiterbar, weil das Format nur wenige Felder enth\u00e4lt
- Keine externen Abh\u00e4ngigkeiten erforderlich f\u00fcr die Auswertung

## Nachteile

- Kleine Datens\u00e4tze k\u00f6nnen das reale Nutzerverhalten nur eingeschr\u00e4nkt widerspiegeln
- Exakte Treffergenauigkeit bewertet nicht die Qualit\u00e4t komplexer Antworten
- Erfolg h\u00e4ngt stark von der Auswahl der Beispiele ab

## Ragnar\u00f6k im Vergleich

Der Ansatz aus [Ragnar\u00f6k](https://arxiv.org/abs/2406.16828) bietet mehrere Vorteile gegen\u00fcber kleineren Testskripten oder Frameworks wie **RAGAs** oder den LangChain-Benchmarks:

- Einheitliche Metriken und ein reproduzierbares Format erleichtern den
  Vergleich mit den in der Studie ver\u00f6ffentlichten Baselines.
- Durch die Bereitstellung von MS MARCO V2.1 als standardisierte Sammlung k\u00f6nnen
  Experimente ohne eigene Datenrecherche starten.
- Ein optionales Web-UI vereinfacht Crowd-Benchmarks und die Auswertung
  benutzerdefinierter Beispiele.

_Fluxibri_ nutzt nur einen kleinen lokalen Runner, damit dieser Test auch ohne
Cloudzugang funktioniert. Die JSONL-Struktur spiegelt das Original wider und
erm\u00f6glicht einen sp\u00e4teren Wechsel auf die vollst\u00e4ndige Suite, sobald sie
offiziell ver\u00f6ffentlicht ist.
