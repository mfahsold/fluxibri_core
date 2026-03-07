# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 05:03:32

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 414.75 | 1893.08 MiB/sec | 15906.4 / 16031.2 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 132.45 | 541.80 MiB/sec | 562.5 / 581.5 | 44.7 °C |
| **codeai-worker-amd64** | NVMe SSD | 48.21 | 699.55 MiB/sec | 3980.5 / 4011.7 | 74.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 816.63 | 1848.95 MiB/sec | 9656.8 / 9732.5 | 47.7 °C |
| **codeai** | NVMe SSD | 83.38 | 1214.82 MiB/sec | 7157.9 / 7214.0 | 38.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 85.48 | 1180.80 MiB/sec | 1644.2 / 1657.1 | 50.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 202.73 | 731.68 MiB/sec | 630.1 / 656.1 | 51.2 °C |
| **pi-worker-1** | SD Card ONLY | 204.09 | 740.97 MiB/sec | 317.0 / 330.4 | 61.1 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 0.7 |
| codeaijetson-desktop->codeai-worker-amd64 | 19.05 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 43.67 |
| codeai-thinkpad-t14s-gen-6->codeai | 40.81 |
| codeai->codeai-esprimo-q958 | 4.19 |
| codeai-esprimo-q958->raspillm8850 | 917.08 |
| raspillm8850->pi-worker-1 | 932.81 |
| pi-worker-1->codeai-fluxibriserver | 5.24 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | 2.032s | 2000000.00 | 0 |
| Performance (7B-VL) | 7.735s | 1523809.52 | 0 |
| Distributed (32B) | N/A | N/A | 0 |
