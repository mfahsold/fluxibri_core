# Cluster Architecture Documentation

This document outlines the roles and relationships of the nodes within the distributed inference cluster.

## Node Roles

There are two primary types of nodes in this setup: the **Control Node** and the nodes that form the **Petals Swarm** (Master and Workers).

### 1. Control Node

*   **IP Address:** `192.168.1.37`
*   **Device:** ThinkPad X1 Carbon
*   **Role:** Administrator / Developer Machine
*   **Function:** This is the central point of **management** for the entire cluster. It is the machine from which we run scripts, edit files, and send SSH commands to configure and monitor all other nodes. It is the "command center" and is not an active part of the Petals processing swarm.

### 2. Petals Swarm Nodes

This is the group of machines that actively participate in running the distributed language model using the Petals framework.

#### Master Node

*   **IP Address:** `192.168.1.13`
*   **Device:** Raspberry Pi
*   **Role:** Petals Swarm Orchestrator
*   **Function:** This node's role is specific to the **Petals framework**. It is the initial peer that starts the distributed swarm. When a new worker node wants to join, it connects to the Master Node first to discover other peers and become part of the network. It orchestrates the data processing swarm.

#### Worker Nodes

*   **IP Addresses:** `192.168.1.215`, `192.168.1.155`
*   **Devices:** FluxibriServer, Jetson Nano
*   **Role:** Distributed Processing Unit
*   **Function:** These nodes connect to the Master Node to join the swarm. They download and host different layers of the language model, collectively providing the computational power to run inference queries.

---

## Architecture Diagram

```
                               +--------------------------+
                               |   Control Node           |
                               | (Your ThinkPad)          |
                               | 192.168.1.37             |
                               +------------+-------------+
                                            |
                  +-------------------------+-------------------------+
                  |         (SSH Management & Control Commands)       |
                  |                                                   |
+-----------------v-----------------+      +--------------------------v--------------------------+
|      Petals Distributed Swarm     |      |                  Individual Nodes                   |
|                                   |      |                                                     |
|  +-----------------------------+  |      |  +------------------------------------------------+ |
|  | Master Node (Orchestrator)  |<---------->|  Raspberry Pi (codeai@192.168.1.13)             | |
|  | (Initial Peer for Swarm)    |  |      |  +------------------------------------------------+ |
|  +--------------^--------------+  |      |                                                     |
|                 |                 |      |  +------------------------------------------------+ |
| (Petals P2P)    | (Petals P2P)    |<---------->|  FluxibriServer (codeai@192.168.1.215)          | |
|                 |                 |      |  +------------------------------------------------+ |
|  +--------------v--------------+  |      |                                                     |
|  | Worker Node                 |  |      |  +------------------------------------------------+ |
|  | (Hosts parts of the LLM)    |<---------->|  Jetson Nano (codeaijetson@192.168.1.155)      | |
|  +-----------------------------+  |      |  +------------------------------------------------+ |
|                                   |      |                                                     |
+-----------------------------------+      +-----------------------------------------------------+
```

---

## Node Inventory & Status

| Role | Device | User@IP Address | SSH from Control Node | SSH from Master Node |
| :--- | :--- | :--- | :--- | :--- |
| **Master** | Raspberry Pi | `codeai@192.168.1.13` | ✅ **Reachable** | N/A |
| **Worker** | FluxibriServer | `codeai@192.168.1.215` | ✅ **Reachable** | ✅ **Reachable** |
| **Worker** | Jetson Nano | `codeaijetson@192.168.1.155` | ✅ **Reachable** | ✅ **Reachable** |
| **Control** | ThinkPad | `codeai@192.168.1.37` | N/A | ✅ **Reachable** |

