---
title: "Coordinator Recovery Guide"
updated: 2026-01-09
---

# Coordinator Recovery Guide

**Device**: Raspberry Pi 5 (Coordinator)
**IP**: 192.168.1.12
**Hostname**: fluxibri.lan (or raspillm8850)
**Status**: Currently unreachable (likely powered off or network issue)

---

## Quick Diagnosis

First, let's determine the exact issue:

### Check 1: Is It Plugged In?
- **Location**: Coordinator is a Raspberry Pi 5 at 192.168.1.12
- **Look for**: Power LED on Pi (should be red when powered)
- **Action**: If no lights, plug in power cable

### Check 2: Is It Connected to Network?
- **Look for**: Ethernet cable or WiFi connection
- **Check**: Blinking network LED on Pi (if using Ethernet)
- **Check**: If WiFi, check UniFi app for connected devices
- **Action**: If disconnected, reconnect network cable or rejoin WiFi

### Check 3: Test Connectivity
From your current machine (192.168.1.215), run:

```bash
# Test ping
ping -c 5 192.168.1.12
ping -c 5 fluxibri.lan

# If still unreachable, check if you can reach the gateway
ping -c 5 192.168.1.1
```

---

## Recovery Steps (Choose Based on Your Situation)

### Scenario A: Coordinator is Powered Off

**Solution**: Power on the Raspberry Pi

#### Method 1: Physical Power Button (If Available)
1. Locate the Pi - it's a small rectangular board about 3.5" x 3.5"
2. Look for a power button or power switch
3. Press the button or flip the switch to ON
4. Wait 30-60 seconds for the Pi to boot
5. Check for lights:
   - Red LED: Power is on ✅
   - Green LED: Blinking (activity) ✅
   - Blue LED: (if present) indicates network ✅

#### Method 2: Unplug/Replug Power Cable
1. Unplug the USB-C power cable from the Pi
2. Wait 5 seconds
3. Plug it back in
4. Wait 60 seconds for full boot
5. Check LEDs light up

#### Method 3: Check Power Supply
- Raspberry Pi 5 requires 5V USB-C power adapter (27W recommended)
- If using a weak power supply, the Pi may not start properly
- Try a different power cable if available

---

### Scenario B: Coordinator is On But Not Connected to Network

**Solution**: Reconnect to network

#### Method 1: Check Ethernet Cable
If using wired connection:
1. Check if Ethernet cable is plugged into both:
   - Raspberry Pi Ethernet port (RJ45 socket)
   - Router/UniFi Gateway (192.168.1.1)
2. Look for network LED on Ethernet port (should blink)
3. If not blinking, try:
   - Unplugging and replugging the cable
   - Using a different Ethernet port on the router
   - Trying a different Ethernet cable

#### Method 2: Check WiFi Connection
If using WiFi:
1. Open your UniFi app or web UI (192.168.1.1)
2. Look for "raspillm8850" or "fluxibri" in connected devices
3. If not connected:
   - SSH to another device on the network (e.g., 192.168.1.215)
   - Connect coordinator via command: `sudo nmcli dev wifi connect [SSID] password [PASSWORD]`
4. Or connect directly to Pi:
   - Connect keyboard and monitor to Pi
   - Log in (username: codeai, password: from your notes)
   - Connect to WiFi via `sudo raspi-config` → Network → WiFi

---

### Scenario C: Coordinator is Unreachable Due to Network Issue

**Solution**: Diagnose and fix network routing

From your current machine (192.168.1.215), run:

```bash
# 1. Check if gateway is reachable
ping -c 5 192.168.1.1
# If this fails, you have a bigger network problem

# 2. Check if coordinator is in ARP table
arp -a | grep 192.168.1.12

# 3. Check your network routes
ip route show

# 4. Check if K3s Flannel is interfering
ip link show | grep flannel

# 5. Try to trace route to coordinator
traceroute 192.168.1.12
```

**If traceroute fails at gateway (192.168.1.1)**:
- Your WiFi/Ethernet is disconnected
- Fix: Reconnect your current machine to network
- Command: `ip link` (check if wlan0 or eth0 is UP)

**If traceroute shows K3s network issue**:
- Flannel overlay network may be interfering
- Fix: Restart K3s: `sudo systemctl restart k3s`
- Or: Drain the node and clear routes
- This is more complex - contact support if this is the case

---

### Scenario D: After Bringing Coordinator Back Online

Once you can ping 192.168.1.12:

```bash
# Test SSH connection
ssh codeai@192.168.1.12
# If prompted for password, enter your password

# If SSH works, verify K3s status
sudo kubectl get nodes
# Should show all nodes as Ready or NotReady (not Unknown)

# Start K3s if it's not running
sudo systemctl start k3s

# Check K3s API is responding
curl -k https://192.168.1.12:6443/healthz
# Should respond with: ok
```

---

## Step-by-Step Recovery (Most Likely Scenario)

**99% of the time, the issue is: Raspberry Pi is powered off**

### If the Pi is OFF:

**Step 1**: Locate the Raspberry Pi (small board, usually in a case)
- **Look for**: Tiny red and green LEDs
- **Red LED**: Should indicate power status
- **Green LED**: Should blink during activity

**Step 2**: Check power cable
- Is the USB-C cable plugged into the Pi?
- Is the other end plugged into a power adapter?
- Is the power adapter plugged into a wall outlet?

**Step 3**: Power it on
- Plug in the power cable, OR
- Press the power button (if available)
- You should see the red LED light up within 2 seconds

**Step 4**: Wait for full boot (60 seconds)
- The green LED will start blinking
- This indicates the system is starting up
- Full boot takes 30-60 seconds

**Step 5**: Verify from your machine

```bash
ping -c 3 192.168.1.12
# Should respond after ~30-60 seconds
# Output: "bytes from 192.168.1.12: icmp_seq=1..."
```

**Step 6**: Verify K3s is running

```bash
ssh codeai@192.168.1.12
# [Enter password if prompted]

# Check K3s status
sudo systemctl status k3s

# If not running, start it
sudo systemctl start k3s

# Verify it's running
sudo kubectl get nodes
```

---

## Troubleshooting If Still Unreachable

### Test 1: Can you reach other devices?
```bash
ping 192.168.1.1          # Gateway (should work)
ping 192.168.1.215        # Your machine (should work)
ping 192.168.1.220        # Pi worker (may not be online)
ping 192.168.1.37         # ThinkPad (may not be online)
```

**If gateway ping fails**:
- Your network connection is down
- Check WiFi: `iwconfig` (Linux) or Airport menu (Mac)
- Reconnect to your network

**If coordinator ping fails but gateway works**:
- Coordinator is definitely off or disconnected
- Go to Step 3 above: Power it on

### Test 2: Check UniFi Dashboard
If you have access to UniFi Gateway (192.168.1.1):
1. Open browser: `https://192.168.1.1`
2. Go to: Clients → All Devices
3. Look for: "raspillm8850" or hostname containing "rapi" or "llm"
4. Check: Is it "Connected" or "Offline"?

**If showing "Offline"**:
- Device is not powered on OR
- Device is powered on but can't connect to network
- Fix: Power on (if off) or reconnect network (if on)

**If showing "Connected"**:
- Device is on and online
- But we can't reach it from 192.168.1.215
- This suggests a routing issue
- Try: `ssh codeai@fluxibri.lan` (using hostname instead of IP)

### Test 3: Physical Inspection

If all else fails, go to where the Pi is located and:

1. **Check power**:
   - Is the power cable firmly connected to Pi's USB-C port?
   - Is the power adapter plugged into wall and lit?

2. **Check network**:
   - If using Ethernet: Is the cable plugged in on both ends?
   - If using WiFi: Is the antenna attached to the Pi?

3. **Check for damage**:
   - Are there any burn marks or corrosion?
   - Is the case melted or damaged?
   - Are any capacitors visibly blown?

4. **Try a hard reset**:
   - Unplug power cable
   - Wait 10 seconds
   - Plug power back in
   - Wait 60 seconds for full boot
   - Check LEDs

---

## If Power and Network Are OK But Still Unreachable

**Advanced Diagnostics** (requires physical access):

```bash
# 1. Connect keyboard and monitor directly to Pi
# 2. Boot from bootloader by pressing Shift while booting
# 3. Or connect via serial console if available

# 4. Check system logs (if you can SSH after it boots)
ssh codeai@192.168.1.12
sudo journalctl -xe | tail -50

# 5. Check network config
sudo ip addr show
sudo ip route show
sudo systemctl status networking

# 6. Check K3s service
sudo systemctl status k3s
sudo journalctl -xeu k3s | tail -50
```

---

## Success Criteria

Once coordinator is back online, you should see:

```bash
# From 192.168.1.215:
$ ping -c 1 192.168.1.12
PING 192.168.1.12 (192.168.1.12) 56(84) bytes of data.
64 bytes from 192.168.1.12: icmp_seq=1 ttl=64 time=XX.X ms ✅

# SSH works
$ ssh codeai@192.168.1.12
codeai@raspillm8850:~$ ✅

# K3s is running
$ sudo kubectl get nodes
NAME         STATUS   ROLES                  AGE   VERSION
raspillm8850 Ready    control-plane,master  XXd   v1.33.5 ✅

# API responds
$ curl -k https://192.168.1.12:6443/healthz
ok ✅
```

---

## Recovery Timeline

| Scenario | Time | Difficulty |
|----------|------|------------|
| Power off → Power on | 2-3 min | ⭐ Very Easy |
| Network cable loose → Reconnect | 1-2 min | ⭐ Very Easy |
| WiFi disconnect → Reconnect | 5-10 min | ⭐ Easy |
| Boot issue → Cold reset | 10 min | ⭐⭐ Medium |
| Hardware failure | 30+ min | ⭐⭐⭐ Hard |

---

## Next Steps After Recovery

Once coordinator is online and verified:

1. **Verify cluster state**:
   ```bash
   ssh codeai@192.168.1.12
   sudo kubectl get nodes -o wide
   # Should show: raspillm8850, codeai-fluxibriserver, codeai-thinkpad, pi-worker-1
   ```

2. **Check all worker nodes**:
   ```bash
   sudo kubectl get nodes
   # All should be Ready
   ```

3. **Proceed with Jetson integration**:
   - Follow `JETSON_QUICK_START.md`
   - Get cluster token: `sudo cat /var/lib/rancher/k3s/server/agent-token`
   - SSH to Jetson and join cluster

---

## Coordinator Information Reference

**Device Specs**:
- Model: Raspberry Pi 5
- CPU: 2.4 GHz 64-bit ARM Cortex-A76
- RAM: 8GB (or variants: 4GB, 4GB)
- Storage: microSD card (typically 64GB+)
- Power: USB-C 27W (5V/5.1A minimum)

**Service Locations**:
- K3s: `/etc/rancher/k3s/`
- Kubeconfig: `/etc/rancher/k3s/k3s.yaml` or `~/.kube/config`
- Data: `/var/lib/rancher/k3s/`
- Logs: `journalctl -xeu k3s`

**Key Files**:
- Agent token: `/var/lib/rancher/k3s/server/agent-token`
- Server config: `/var/lib/rancher/k3s/server/manifests/`

---

## Contact & Support

If you've followed all steps and coordinator still won't come online:

1. **Check for hardware failure**:
   - Try booting from different power adapter
   - Try replacing microSD card with backup
   - Check for burned components

2. **Last resort options**:
   - Fresh K3s install on new microSD
   - Replace Raspberry Pi with new hardware
   - Promote one of the worker nodes to control plane (advanced)

3. **In the meantime**:
   - Services on Docker (192.168.1.215) still work
   - Can continue testing Open WebUI, n8n, Jetson setup
   - When coordinator is back, rejoin workers

---

**Document Version**: 1.0
**Date**: 2025-11-09
**Status**: Use this guide to recover coordinator
**Estimated Fix Time**: 2-5 minutes (99% of cases)
