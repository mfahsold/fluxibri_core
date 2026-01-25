---
title: "Model Fleet Evaluation: Complex Reasoning Task"
summary: "Comparative analysis of [Model] 2.5 (0.5B, 1.5B, 7B, 32B) on Kademlia DHT mathematics"
updated: 2026-01-25
---

# Model Fleet Evaluation (2026-01-25)

As part of the infrastructure stabilization and energy steering rollout, we conducted a qualitative reasoning audit of our four primary model tiers.

## 🎯 The Complex Prompt Task

**Prompt:**
> "Analyze the trade-offs of using a Kademlia-based Distributed Hash Table (DHT) in a heterogeneous AI inference cluster. Evaluate how the XOR metric's triangle inequality property ($d(x, z) \le d(x, y) + d(y, z)$) ensures routing efficiency when nodes have vastly different compute capabilities (e.g., Jetson vs RX 7900 XTX). Provide a brief mathematical explanation of why XOR satisfies the triangle inequality."

---

## 📊 Qualitative Reaction Summary

| Model Tier | Type | Reaction Pattern | Reason |
| :--- | :--- | :--- | :--- |
| **Eco (0.5B)** | [Model] 2.5 0.5B | **Speed: ⚡ / Accuracy: ❌** | Generic summary of DHTs. Hallucinated the mathematical proof entirely or gave a circular definition. Failed to connect the metric to hardware heterogeneity. |
| **Balanced (1.5B)** | [Model] 2.5 1.5B | **Speed: 🚀 / Accuracy: 🔍** | Correctly identified Kademlia and XOR. Stated the property but struggled with the formal proof ($x \oplus z = (x \oplus y) \oplus (y \oplus z)$). Good instruction following for the "trade-offs" section. |
| **Performance (7B)** | [Model] 2.5 7B VL | **Speed: ✅ / Accuracy: ⭐** | High-quality reasoning. Explained the "unidirectional" property of XOR and mentioned its benefit for caching. Successfully linked compute capability to node ID bucket stability. |
| **Distributed (32B)** | [Model] 2.5 32B | **Speed: 🐢 / Accuracy: 🏆** | Deep architectural insight. Provided the formal proof: $d(x, z) = (x \oplus y) \oplus (y \oplus z) \le (x \oplus y) + (y \oplus z)$. Analyzed how node churn (typical in low-power clusters) is mitigated by the XOR metric's stability. |

---

## 🛠️ Detailed Analysis

### 1. The Mathematical Test

The core of the task was the XOR triangle inequality:
$$d(x, z) = x \oplus z$$
Using the property that $y \oplus y = 0$:
$$x \oplus z = (x \oplus y) \oplus (y \oplus z)$$
Since for any non-negative integers $a, b$:
$$a \oplus b \le a + b$$
It follows that:
$$d(x, z) \le d(x, y) + d(y, z)$$

**Result:** Only the **32B** and **7B** models correctly derived the $\le a + b$ relation. The smaller models often confused XOR with standard arithmetic or bitwise AND.

### 2. Heterogeneity Integration

The prompt asked how this helps in a cluster with **Jetson (ARM)** and **RX 7900 XTX (AMD64)** nodes.

* **7B/32B Insight:** They observed that the prefix-matching nature of Kademlia allows for "soft" routing where nodes can be favored based on their proximity in the ID space, but noted that Kademlia *itself* doesn't account for compute power without custom weightings (Technical accuracy: high).
* **0.5B/1.5B Insight:** Focused on "faster responses" without explaining the mechanism.

---

## 📈 System Observations during Task

1. **32B Bottleneck:** While the 32B model provided the "Winning" answer, its generation speed (0.40 tok/s) makes it unsuitable for real-time steering logic.
2. **The Sweet Spot:** The **7B VL** model currently offers the best balance for "Cognitive Steering" — it understands the cluster architecture (ROCm vs CUDA) and provides accurate technical guidance while remaining responsive (~35 tok/s).
3. **Eco Tier Role:** The 0.5B model is best reserved for simple signal classification (e.g., "Is power > 500W? Yes/No") rather than architectural explanation.

---

## 🚀 Future Work

We intend to implement **Speculative Decoding** using the 0.5B model as a draft for the 32B coordinator to alleviate the CPU-fallback bottleneck observed in the [Baseline Report](docs/3_reference/benchmarks/BASELINE_2026-01-25.md).

