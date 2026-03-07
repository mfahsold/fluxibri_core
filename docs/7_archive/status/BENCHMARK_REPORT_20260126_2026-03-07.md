# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 02:39:26

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 417.55 | 1942.39 MiB/sec | 15602.3 / 15724.7 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 132.86 | 541.64 MiB/sec | 567.5 / 587.3 | 44.9 °C |
| **codeai-worker-amd64** | NVMe SSD | 47.86 | 577.43 MiB/sec | 3166.5 / 3191.3 | 74.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 820.82 | 1843.10 MiB/sec | 10851.1 / 10936.2 | 46.5 °C |
| **codeai** | NVMe SSD | 84.40 | 1153.95 MiB/sec | 8927.8 / 8997.8 | 43.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 87.02 | 1196.32 MiB/sec | 1657.2 / 1670.2 | 48.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 200.23 | 739.86 MiB/sec | 769.0 / 791.4 | 54.0 °C |
| **pi-worker-1** | SD Card ONLY | 204.09 | 742.46 MiB/sec | 303.1 / 317.1 | 61.1 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 95.38 |
| codeaijetson-desktop->codeai-worker-amd64 | 74.23 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 50.66 |
| codeai-thinkpad-t14s-gen-6->codeai | 95.36 |
| codeai->codeai-esprimo-q958 | 22.71 |
| codeai-esprimo-q958->raspillm8850 | 895.77 |
| raspillm8850->pi-worker-1 | 894.38 |
| pi-worker-1->codeai-fluxibriserver | 42.98 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | N/A | N/A | 0 |
| Performance (7B-VL) | N/A | N/A | 0 |
| Distributed (32B) | N/A | N/A | 0 |
