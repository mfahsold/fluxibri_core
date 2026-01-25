---
title: "SSH Connectivity Verification"
updated: 2026-01-09
---

# SSH Connectivity Verification

## Individual SSH Commands to Test Each Node

Run these commands from your current laptop to test SSH access to each cluster node:

### 1. K3s Control Plane (raspberrypi5)
```bash
ssh <user>@<CONTROL_PLANE_IP> "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "control-plane" and uptime

### 2. Pi Worker Node (pi-worker-1)
```bash
ssh <user>@<IP> "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "pi-worker-1" and uptime

### 3. GPU Worker Node (gpu-worker-amd)
```bash
ssh <user>@<IP> "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "gpu-worker-amd" and uptime

### 4. Jetson ARM GPU Worker (jetson-worker)
```bash
ssh jetson-user@<JETSON_IP>5 "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "jetson-worker" and uptime

## Quick Network Ping Test

First, verify network connectivity with ping:

```bash
# Test all nodes at once
echo "Testing network connectivity..."
for ip in <CONTROL_PLANE_IP> <IP> <IP> <JETSON_IP>5; do
    if ping -c 1 -W 3 $ip >/dev/null 2>&1; then
        echo "✅ $ip - REACHABLE"
    else
        echo "❌ $ip - UNREACHABLE"
    fi
done
```

## Troubleshooting Commands

If SSH fails, try these diagnostic commands:

```bash
# Test SSH with verbose output
ssh -v <user>@<CONTROL_PLANE_IP>

# Test specific port connectivity
nc -z <CONTROL_PLANE_IP> 22
nc -z <IP> 22
nc -z <IP> 22
nc -z <JETSON_IP>5 22

# Check SSH key authentication
ssh -o PubkeyAuthentication=yes -o PreferredAuthentications=publickey <user>@<CONTROL_PLANE_IP>
```

## Expected SSH Output Examples

**Successful connection to raspberrypi5:**
```
control-plane
 12:34:56 up 5 days,  2:15,  1 user,  load average: 0.15, 0.25, 0.18
```

**Successful connection to gpu-worker-amd:**
```
gpu-worker-amd
 12:34:56 up 3 days,  1:45,  2 users,  load average: 0.85, 1.20, 1.35
```

## Full Connectivity Test Script

Run the comprehensive test:
```bash
./scripts/ssh_connectivity_test.sh
