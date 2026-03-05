# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 17:07:00

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 410.59 | 1916.16 MiB/sec | 15632.2 / 15754.8 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 133.11 | 541.08 MiB/sec | 417.5 / 439.6 | 44.9 °C |
| **codeai-worker-amd64** | NVMe SSD | 52.98 | 730.01 MiB/sec | 4241.2 / 4274.4 | 74.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 651.64 | 1830.03 MiB/sec | 9466.4 / 9540.6 | 42.2 °C |
| **codeai** | NVMe SSD | 87.63 | 1217.02 MiB/sec | 7010.3 / 7065.3 | 37.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 87.03 | 1202.17 MiB/sec | 1651.8 / 1664.8 | 49.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 202.77 | 740.62 MiB/sec | 765.8 / 788.6 | 51.8 °C |
| **pi-worker-1** | SD Card ONLY | 204.31 | 738.27 MiB/sec | 288.1 / 303.3 | 63.4 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 111.8 |
| codeaijetson-desktop->codeai-worker-amd64 | 95.16 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 166.62 |
| codeai-thinkpad-t14s-gen-6->codeai | 104.45 |
| codeai->codeai-esprimo-q958 | 56.25 |
| codeai-esprimo-q958->raspillm8850 | 941.28 |
| raspillm8850->pi-worker-1 | 942.87 |
| pi-worker-1->codeai-fluxibriserver | 92.23 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | N/A | N/A | 0 |
| Performance (7B-VL) | N/A | N/A | 0 |
| Distributed (32B) | N/A | N/A | 0 |
