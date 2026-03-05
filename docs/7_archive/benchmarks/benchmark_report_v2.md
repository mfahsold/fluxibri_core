# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)
**Date:** 2026-01-26 06:38:47

## 1. Hardware Performance Matrix
| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **codeai-fluxibriserver** | NVMe SSD | 416.51 | 1937.94 MiB/sec | 15722.5 / 15845.9 | 16.8 °C |
| **codeaijetson-desktop** | Hybrid (SD+SSD/HDD) | 131.60 | 541.65 MiB/sec | 490.3 / 509.7 | 44.9 °C |
| **codeai-worker-amd64** | NVMe SSD | 37.49 | 151.66 MiB/sec | 2451.9 / 2471.2 | 75.0 °C |
| **codeai-thinkpad-t14s-gen-6** | NVMe SSD | 814.67 | 1845.22 MiB/sec | 10355.3 / 10436.5 | 49.7 °C |
| **codeai** | NVMe SSD | 87.52 | 1222.89 MiB/sec | 7176.8 / 7233.1 | 37.0 °C |
| **codeai-esprimo-q958** | SATA SSD/HDD | 86.94 | 1193.98 MiB/sec | 1623.9 / 1633.3 | 51.0 °C |
| **raspillm8850** | Hybrid (SD+SSD/HDD) | 203.33 | 740.50 MiB/sec | 267.7 / 281.8 | 51.2 °C |
| **pi-worker-1** | SD Card ONLY | 202.45 | 736.39 MiB/sec | 442.1 / 463.5 | 63.4 °C |

## 2. Network Mesh Analysis
| Link Path | Bandwidth (Mbps) |
| :--- | :--- |
| codeai-fluxibriserver->codeaijetson-desktop | 118.09 |
| codeaijetson-desktop->codeai-worker-amd64 | 63.86 |
| codeai-worker-amd64->codeai-thinkpad-t14s-gen-6 | 79.5 |
| codeai-thinkpad-t14s-gen-6->codeai | 84.89 |
| codeai->codeai-esprimo-q958 | 29.7 |
| codeai-esprimo-q958->raspillm8850 | 940.5 |
| raspillm8850->pi-worker-1 | 888.05 |
| pi-worker-1->codeai-fluxibriserver | 81.4 |

## 3. Inference Benchmarks
| Tier | TTFT | TPS | Energy (J) |
| :--- | :--- | :--- | :--- |
| Eco (0.5B) | 0.023s | 27.43 | 0 |
| Performance (7B-VL) | 0.187s | 4.50 | 189.74 |
| Distributed (32B) | N/A | N/A | 0 |
