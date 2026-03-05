# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 05:52:40

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 418.83 | 1949.66 MiB/sec | 15722.5 / 15845.9 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 132.11 | 540.12 MiB/sec | 114.4 / 122.8 | 44.6 °C |
| **codeai-worker-amd64** | NVMe SSD | 69.42 | 1035.00 MiB/sec | 4854.3 / 4892.3 | 69.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 824.94 | 1842.67 MiB/sec | 10342.2 / 10423.3 | 44.6 °C |
| **codeai** | NVMe SSD | 86.83 | 1229.01 MiB/sec | 7010.3 / 7065.3 | 37.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 87.10 | 1198.25 MiB/sec | 1651.2 / 1664.1 | 50.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 203.66 | 738.37 MiB/sec | 779.4 / 798.6 | 51.8 °C |
| **pi-worker-1** | SD Card ONLY | 203.47 | 742.80 MiB/sec | 263.4 / 277.6 | 61.7 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 1.05 |
| codeaijetson-desktop->codeai-worker-amd64 | 8.38 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 64.63 |
| codeai-thinkpad-t14s-gen-6->codeai | 19.9 |
| codeai->codeai-esprimo-q958 | 11.18 |
| codeai-esprimo-q958->raspillm8850 | 940.78 |
| raspillm8850->pi-worker-1 | 940.81 |
| pi-worker-1->codeai-fluxibriserver | 1.75 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | 0.018s | 27.47 | 0 |
| Performance (7B-VL) | 0.203s | 4.46 | 215.41 |
| Distributed (32B) | N/A | N/A | 267.1 |
