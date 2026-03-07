---
title: "Fluxibri Cluster Performance & Sustainability Report"
summary: "Post-harmonization benchmark matrix for hardware, network, and inference tiers"
updated: 2026-03-07
---

# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 17:31:12

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 417.00 | 1935.62 MiB/sec | 15632.2 / 15754.8 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 132.36 | 541.41 MiB/sec | 481.7 / 502.5 | 44.5 °C |
| **codeai-worker-amd64** | NVMe SSD | 52.68 | 699.60 MiB/sec | 3961.2 / 3992.2 | 75.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 818.72 | 1817.62 MiB/sec | 6149.2 / 6197.4 | 43.8 °C |
| **codeai** | NVMe SSD | 87.06 | 1235.05 MiB/sec | 7151.6 / 7207.7 | 38.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 86.39 | 1194.61 MiB/sec | 1670.1 / 1683.2 | 50.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 201.87 | 738.27 MiB/sec | 822.4 / 844.0 | 51.8 °C |
| **pi-worker-1** | SD Card ONLY | 203.14 | 737.41 MiB/sec | 287.5 / 300.5 | 61.7 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 85.25 |
| codeaijetson-desktop->codeai-worker-amd64 | 73.04 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 107.98 |
| codeai-thinkpad-t14s-gen-6->codeai | 77.58 |
| codeai->codeai-esprimo-q958 | 49.61 |
| codeai-esprimo-q958->raspillm8850 | 940.94 |
| raspillm8850->pi-worker-1 | 942.94 |
| pi-worker-1->codeai-fluxibriserver | 71.62 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | N/A | N/A | 0 |
| Performance (7B-VL) | N/A | N/A | 0 |
| Distributed (32B) | 6.132s | 1.03 | 0 |
