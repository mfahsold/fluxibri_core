# SSH Diagnostics Runbook - kubectl API TLS Timeout

**Problem**: `kubectl` commands timing out with TLS handshake errors
**Impact**: CRITICAL - Cluster nicht verwaltbar
**Last Updated**: 2025-11-16 17:51

---

## Quick Diagnostic Steps

### 1. SSH into Control-Plane Node

```bash
ssh codeai@192.168.1.13
```

### 2. Check k3s Service Health

```bash
# Check k3s status
sudo systemctl status k3s

# Check recent logs (last 80 lines)
sudo journalctl -u k3s -n 80 --no-pager

# Look for:
# - TLS errors
# - API server panics
# - OOM kills
# - Certificate expiry warnings
```

### 3. Test API Server Health (Local)

```bash
# From raspillm8850 itself
curl -vk https://127.0.0.1:6443/healthz --max-time 10

# Expected: HTTP 200 OK
# If timeout: API server is wedged
```

### 4. Check External Network Connectivity

```bash
# Test outbound HTTPS (Cloudflare R2)
curl -I https://dd20bb891979d25aebc8bec07b2b3bbc.r2.cloudflarestorage.com/ --max-time 15 -v

# Or simpler test:
curl -I https://google.com --max-time 10 -v

# If this fails: Network connectivity issue
```

### 5. Check Node Resources

```bash
# CPU/Memory usage
top -bn1 | head -20

# Check if node is swapping heavily
free -h
vmstat 1 5

# Check disk I/O
iostat -x 1 5
```

---

## Common Issues & Fixes

### Issue 1: API Server Overloaded (CPU/Memory)

**Symptoms**:
- `curl /healthz` times out or very slow (>5 sec)
- `journalctl` shows "request timeout" or "slow request"
- Node CPU >95%

**Fix**:
```bash
# Restart k3s to clear state
sudo systemctl restart k3s

# Wait 30 seconds
sleep 30

# Verify from dev machine
kubectl get nodes
```

### Issue 2: Network Connectivity Broken

**Symptoms**:
- `curl https://google.com` fails or times out
- `ping 8.8.8.8` fails
- DNS resolution broken

**Fix**:
```bash
# Check network interface
ip addr show
ip route show

# Check DNS
cat /etc/resolv.conf
nslookup google.com

# Check firewall
sudo iptables -L -n -v | grep DROP
```

### Issue 3: Certificate Expiry

**Symptoms**:
- `journalctl` shows "certificate expired" or "certificate invalid"
- `curl /healthz` shows SSL certificate error

**Fix**:
```bash
# Check k3s certificates
sudo ls -la /var/lib/rancher/k3s/server/tls/

# Regenerate certificates (last resort!)
sudo k3s certificate rotate
sudo systemctl restart k3s
```

### Issue 4: etcd Database Corruption

**Symptoms**:
- `journalctl` shows "etcd: database corrupted"
- API server can't start

**Fix** (EXTREME - only if backup available):
```bash
# Stop k3s
sudo systemctl stop k3s

# Restore from backup (if exists)
sudo cp -r /var/lib/rancher/k3s/server/db/etcd-backup/ /var/lib/rancher/k3s/server/db/etcd/

# Restart
sudo systemctl start k3s
```

---

## Output to Collect

Please run these commands and paste output:

```bash
# 1. k3s service status
sudo systemctl status k3s

# 2. Recent k3s logs
sudo journalctl -u k3s -n 80 --no-pager

# 3. API server health
curl -vk https://127.0.0.1:6443/healthz --max-time 10

# 4. Network test
curl -I https://google.com --max-time 10 -v

# 5. Node resources
echo "=== CPU/Memory ===" && top -bn1 | head -15
echo "=== Swap ===" && free -h
echo "=== Disk I/O ===" && iostat -x 1 3
```

---

## Emergency Rollback

If all else fails and you need immediate cluster access:

```bash
# Nuclear option: Restart entire node
sudo reboot

# After reboot (2-3 minutes), test from dev machine:
kubectl get nodes
```

**WARNING**: This will cause ~2-5 min downtime for all services!

---

## Post-Fix Verification

After fixing, verify from dev machine:

```bash
# 1. API access works
time kubectl get nodes
# Should be <5 seconds

# 2. Pods are healthy
kubectl get pods --all-namespaces | grep -v Running

# 3. No TLS errors in recent events
kubectl get events --all-namespaces --sort-by='.lastTimestamp' | tail -20
```
