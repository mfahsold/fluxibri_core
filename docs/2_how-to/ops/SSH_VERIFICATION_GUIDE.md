---
title: "SSH Connectivity Verification"
updated: 2026-01-09
---

# SSH Connectivity Verification

## Individual SSH Commands to Test Each Node

Run these commands from your current laptop to test SSH access to each cluster node:

### 1. K3s Control Plane (raspberrypi5)
```bash
ssh codeai@192.168.1.12 "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "raspillm8850" and uptime

### 2. Pi Worker Node (pi-worker-1)
```bash
ssh codeai@192.168.1.220 "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "pi-worker-1" and uptime

### 3. GPU Worker Node (codeai-fluxibriserver)
```bash
ssh codeai@192.168.1.215 "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "codeai-fluxibriserver" and uptime

### 4. Jetson ARM GPU Worker (codeaijetson-desktop)
```bash
ssh codeaijetson@192.168.1.155 "hostname && uptime"
```
**Expected Result**: Should connect and show hostname "codeaijetson-desktop" and uptime

## Quick Network Ping Test

First, verify network connectivity with ping:

```bash
# Test all nodes at once
echo "Testing network connectivity..."
for ip in 192.168.1.12 192.168.1.220 192.168.1.215 192.168.1.155; do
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
ssh -v codeai@192.168.1.12

# Test specific port connectivity
nc -z 192.168.1.12 22
nc -z 192.168.1.220 22
nc -z 192.168.1.215 22
nc -z 192.168.1.155 22

# Check SSH key authentication
ssh -o PubkeyAuthentication=yes -o PreferredAuthentications=publickey codeai@192.168.1.12
```

## Expected SSH Output Examples

**Successful connection to raspberrypi5:**
```
raspillm8850
 12:34:56 up 5 days,  2:15,  1 user,  load average: 0.15, 0.25, 0.18
```

**Successful connection to codeai-fluxibriserver:**
```
codeai-fluxibriserver
 12:34:56 up 3 days,  1:45,  2 users,  load average: 0.85, 1.20, 1.35
```

## Full Connectivity Test Script

Run the comprehensive test:
```bash
./scripts/ssh_connectivity_test.sh
