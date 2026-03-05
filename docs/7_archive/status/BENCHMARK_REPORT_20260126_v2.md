# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 03:19:16

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 411.24 | 1912.27 MiB/sec | 15632.2 / 15754.8 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 132.27 | 542.28 MiB/sec | 554.3 / 576.5 | 44.8 °C |
| **codeai-worker-amd64** | NVMe SSD | 58.87 | 755.87 MiB/sec | 4628.5 / 4664.8 | 74.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 815.32 | 1834.00 MiB/sec | 9914.9 / 9992.7 | 49.3 °C |
| **codeai** | NVMe SSD | 80.58 | 1170.05 MiB/sec | 8957.2 / 9027.4 | 43.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 87.26 | 1198.18 MiB/sec | 1610.3 / 1620.7 | 48.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 199.22 | 738.54 MiB/sec | 786.9 / 805.9 | 55.1 °C |
| **pi-worker-1** | SD Card ONLY | 203.74 | 730.30 MiB/sec | 375.0 / 392.2 | 63.9 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 43.32 |
| codeaijetson-desktop->codeai-worker-amd64 | 56.18 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 50.67 |
| codeai-thinkpad-t14s-gen-6->codeai | 31.44 |
| codeai->codeai-esprimo-q958 | 13.24 |
| codeai-esprimo-q958->raspillm8850 | 860.49 |
| raspillm8850->pi-worker-1 | 899.61 |
| pi-worker-1->codeai-fluxibriserver | 28.3 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | N/A | N/A | 0 |
| Performance (7B-VL) | N/A | N/A | 0 |
| Distributed (32B) | N/A | N/A | 0 |
