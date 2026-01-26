---
title: "Fluxibri Node Harmonization & Optimization Research"
summary: "Detailed analysis of heterogeneous node optimization and cluster-wide baseline tuning."
updated: 2026-01-26
---

# Cluster Harmonization & Optimization Research

## 1. Node-Specific Optimization Strategies

### 1.1 Raspberry Pi 5 (`raspillm8850`, `pi-worker-1`)

* **Target**: Maximize CPU throughput and I/O for shard processing.
* **Optimizations**:
  * **Overclocking**: BCM2712 safely reaches **2.8 GHz** (default 2.4).
  * **Configuration (`config.txt`)**:

    \`\`\`ini
    arm_freq=2800
    over_voltage_delta=50000
    dtparam=pciex1_gen=3  # Force PCIe Gen 3 for NVMe hats
    \`\`\`

  * **Thermal**: Ensure active cooling starts at 55°C.

### 1.2 Snapdragon X Elite (`codeai-thinkpad-t14s-gen-6`)

* **Target**: Sustained high performance on ARM64.
* **Optimizations**:
  * **Kernel Params**: 6.17 kernel supports \`cpq-x1e\` p-states. Set energy preference to \`performance\`.
  * **Scheduling**: Minimize context switching between P-cores and E-cores for inference threads.
  * **Tooling**: Use \`thermald\` with a custom Snapdragon profile.

### 1.3 NVIDIA Jetson (`codeaijetson-desktop`)

* **Target**: Stable clocks for deterministic GPU inference.
* **Optimizations**:
  * **Performance Mode**: \`nvpmodel -m 0\` (Full Power Mode).
  * **Max Clocks**: Run \`jetson_clocks\` on boot to fix GPU/CPU frequencies (prevents dynamic scaling lag).
  * **Memory**: Disable \`zram\` if physical RAM is sufficient to avoid CPU overhead during swap.

### 1.4 x86_64 High-End (`codeai-fluxibriserver`, `AMD 7800X3D`)

* **Target**: Ultra-low latency for the **Distributed Tier** coordinator.
* **Optimizations**:
  * **BIOS/PBO**: Enable Precision Boost Overdrive.
  * **Governor**: Always \`performance\`.
  * **Hugepages**: Pre-allocate 4GB of 2MB Hugepages (\`vm.nr_hugepages=2048\`).
  * **Interrupts**: Bind network interrupts to specific cores using \`irqbalance\`.

---

## 2. Common Denominator (Harmonized Baseline)

The following settings are applicable to **all** nodes to ensure a predictable environment for \`llama-box\` and \`distributed-inference\`.

### 2.1 CPU & Power

* **Governor**: \`performance\` (forced to max).
* **IO Scheduler**: \`mq-deadline\` or \`none\` (for NVMe/SSD).

### 2.2 Memory (VM)

* **Swappiness**: \`1\` (don't swap LLM weights).
* **THP**: \`madvise\` (allow apps to request hugepages specifically).
* **Min Free Kbytes**: \`131072\` (Ensure kernel has enough headroom for network buffers).

### 2.3 Network (Distributed RPC)

* **TCP Fast Open**: \`3\` (Both client and server).
* **Max Syn Backlog**: \`4096\`.
* **Read/Write Buffers**: Increased to 16MB for large tensor transfers.

---

## 3. Implementation Plan (IaC)

1. **\`node-baseline\` DaemonSet Enhancement**:
   - Build an InitContainer that applies \`sysctl\` and \`governor\` settings to the host.
2. **Maintenance Script**:
   - Create \`scripts/ops/node_tuning.sh\` for manual/boot execution.
3. **Validation**:
   - Integrate check in \`make status\`.

---

**Status**: Research Phase Complete. Ready for Implementation.
