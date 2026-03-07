# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 07:14:01

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 411.55 | 1950.73 MiB/sec | 15722.5 / 15845.9 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 132.68 | 541.78 MiB/sec | 523.0 / 545.7 | 44.6 °C |
| **codeai-worker-amd64** | NVMe SSD | 59.59 | 823.97 MiB/sec | 4518.3 / 4553.7 | 74.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 828.20 | 1848.39 MiB/sec | 10421.5 / 10503.2 | 48.5 °C |
| **codeai** | NVMe SSD | 81.12 | 1228.91 MiB/sec | 7040.6 / 7095.8 | 37.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 86.61 | 1200.26 MiB/sec | 1639.9 / 1652.7 | 49.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 203.35 | 737.56 MiB/sec | 456.1 / 478.9 | 51.8 °C |
| **pi-worker-1** | SD Card ONLY | 203.44 | 741.68 MiB/sec | 296.3 / 311.1 | 61.7 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 72.32 |
| codeaijetson-desktop->codeai-worker-amd64 | 33.27 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 62.55 |
| codeai-thinkpad-t14s-gen-6->codeai | 69.17 |
| codeai->codeai-esprimo-q958 | 57.64 |
| codeai-esprimo-q958->raspillm8850 | 942.24 |
| raspillm8850->pi-worker-1 | 941.07 |
| pi-worker-1->codeai-fluxibriserver | 84.55 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | 0.095s | 26.83 | 243.88 |
| Performance (7B-VL) | 0.153s | 4.54 | 0 |
| Distributed (32B) | N/A | N/A | 3164.19 |
