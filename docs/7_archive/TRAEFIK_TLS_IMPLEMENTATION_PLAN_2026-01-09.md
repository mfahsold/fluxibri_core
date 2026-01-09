---
title: "Traefik TLS Certificate Setup - Implementation Plan"
summary: "Comprehensive plan for establishing TLS infrastructure for *.fluxibri.lan"
date: 2026-01-09
status: "in-progress"
---

# Traefik TLS Certificate Setup - Implementation Plan

**Date:** 2026-01-09  
**Objective:** Establish production-grade TLS certificate infrastructure for Traefik  
**Scope:** *.fluxibri.lan wildcard certificate

---

## Phase 1: Assessment & Strategy Selection

### Current State Analysis
- Traefik: ✅ Running (1 pod in kube-system)
- Ingresses: ✅ 5+ active (montage-ai, pxltshirt, searxng, etc.)
- TLS Secret: ❌ `fluxibri-wildcard-tls` does not exist
- Certificates: ❌ No certs in `certs/` directory (only backup dir)
- Cert-Manager: ⏳ Unknown status - need to check

### Certificate Strategy Decision

**Options Evaluated:**

1. **cert-manager + Let's Encrypt** (SOTA 2026)
   - ✅ Automatic renewal
   - ✅ Production-grade
   - ❌ Requires external DNS validation (not suitable for internal .lan domain)
   - **Verdict:** NOT suitable for internal domain

2. **Self-Signed Certificate** (Recommended for internal infrastructure)
   - ✅ No external dependencies
   - ✅ Simple to manage
   - ✅ Suitable for trusted internal network
   - ✅ Can be generated offline
   - ⚠️ Browsers will warn, but that's OK for internal cluster
   - **Verdict:** RECOMMENDED ✅

3. **Manual CA + Signed Certs** (Flexible)
   - ✅ Most control
   - ✅ Professional certificate chain
   - ✅ Can be pre-loaded on developer machines
   - ❌ More complex setup
   - **Verdict:** Consider for Phase 2 if needed

**Decision: Use self-signed certificates (strategy #2)**
- Quick to implement
- Suitable for internal .lan domain
- Can be easily regenerated
- No external dependencies

---

## Phase 2: Certificate Generation

### Step 1: Generate Private Key & Self-Signed Cert

```bash
# Generate 2048-bit RSA private key
openssl genrsa -out fluxibri-wildcard.key 2048

# Generate self-signed certificate valid for 1 year
# CN: *.fluxibri.lan (wildcard)
# O: Fluxibri
# C: DE
openssl req -new -x509 -key fluxibri-wildcard.key \
  -out fluxibri-wildcard.crt \
  -days 365 \
  -subj "/C=DE/O=Fluxibri/CN=*.fluxibri.lan"
```

### Step 2: Verify Certificate

```bash
# Check certificate details
openssl x509 -in fluxibri-wildcard.crt -text -noout

# Verify key/cert match
openssl pkey -in fluxibri-wildcard.key -pubout > pub.key
openssl x509 -pubkey -noout -in fluxibri-wildcard.crt > cert_pub.key
diff pub.key cert_pub.key  # Should show no differences
```

### Step 3: Create Kubernetes TLS Secret

```bash
kubectl create secret tls fluxibri-wildcard-tls \
  --cert=fluxibri-wildcard.crt \
  --key=fluxibri-wildcard.key \
  --namespace=default \
  --dry-run=client -o yaml | kubectl apply -f -
```

### Step 4: Verify Secret in Cluster

```bash
# Check secret exists
kubectl get secret fluxibri-wildcard-tls -o yaml

# Check secret can be decoded
kubectl get secret fluxibri-wildcard-tls -o jsonpath='{.data.tls\.crt}' | base64 -d | openssl x509 -text -noout
```

---

## Phase 3: Update Ingress Resources

### Current Issues
- 5+ ingress files scattered across directories
- Some point to non-existent namespaces (kubeai-system)
- Inconsistent TLS configuration
- No centralized secret reference

### Solution: Kustomization Pattern

Create `deploy/k3s/core/ingress-tls/`:
```
ingress-tls/
├── kustomization.yaml       # Central ingress overlay
├── base-ingress-patch.yaml  # Common TLS patch
└── middleware-config.yaml   # Traefik middleware
```

**Kustomization approach:**
- Base: All existing ingresses (no changes)
- Patch: Add TLS configuration uniformly
- Middleware: Common rate limiting, timeout, buffering

---

## Phase 4: Validation & Testing

### Test 1: TLS Certificate Validity
```bash
# Verify cert is valid for *.fluxibri.lan
openssl x509 -in fluxibri-wildcard.crt -noout -dates

# Check certificate chain
openssl s_client -connect montage-ai.fluxibri.lan:443 -showcerts
```

### Test 2: HTTPS Endpoint Access
```bash
# Test montage-ai endpoint (should work with cert warning)
curl -k https://montage-ai.fluxibri.lan/

# Test pxltshirt endpoint
curl -k https://pxltshirt.fluxibri.lan/

# Test any other ingressed services
curl -k https://searxng.fluxibri.lan/
```

### Test 3: Traefik Logs Verification
```bash
# Check Traefik picked up the certificate
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik -f

# Look for TLS certificate loading messages
```

### Test 4: Certificate Expiry Monitoring
```bash
# Create reminder: cert expires in 365 days (2027-01-09)
# Document renewal process in runbook
```

---

## Phase 5: Documentation & Runbook

### Create `docs/2_how-to/deploy/Traefik_TLS_Certificate_Setup.md`

Will document:
- Certificate generation procedure (one-time)
- Secret creation in Kubernetes
- Testing procedures
- Renewal process (annual)
- Troubleshooting guide
- CI/CD integration (optional)

### Create `scripts/ops/manage-tls-certs.sh`

Will provide:
- Generate new certificate
- Renew existing certificate
- Verify certificate validity
- Update Kubernetes secret
- Rollback to previous certificate

---

## Phase 6: Storage & Backup

### Where to Store Certificates

**Option A: In Git (Encrypted)**
- ✅ Easy to track changes
- ✅ Accessible to all developers
- ❌ Requires encryption (SOPS, age)
- Not recommended for initial setup

**Option B: In `certs/` Directory (Gitignored)**
- ✅ Local, fast access
- ✅ Not in git (safer)
- ❌ Must backup separately
- **RECOMMENDED** ✅

**Option C: In Kubernetes Secret Only**
- ✅ Highly available
- ✅ Cluster-managed
- ❌ Hard to back up/recover
- Good for automation but risky

**Decision:** Use `certs/` directory locally, with documented backup procedure

### Backup Procedure
```bash
# Backup current certificates
cp certs/fluxibri-wildcard.* backup/

# Backup Kubernetes secret
kubectl get secret fluxibri-wildcard-tls -o yaml > backup/tls-secret-$(date +%Y%m%d).yaml
```

---

## Phase 7: Related Infrastructure Setup

### Future: Cert-Manager Integration (Phase 2)
- Install cert-manager for certificate automation
- Use Self-Signed issuer as fallback
- Enable Let's Encrypt for external domains (if needed)

### Future: Certificate Rotation (Phase 2)
- Implement annual renewal process
- Automate via cron job
- Add expiry monitoring to Prometheus

---

## Detailed Implementation Steps (Next)

1. ✅ **Assessment** (CURRENT PHASE)
   - [x] Analyze current state
   - [x] Select certificate strategy
   - [ ] Check for existing cert infrastructure

2. **Generate Certificates**
   - [ ] Create private key
   - [ ] Generate self-signed certificate
   - [ ] Verify certificate validity

3. **Create Kubernetes Secret**
   - [ ] Create TLS secret from certificate
   - [ ] Verify secret in cluster
   - [ ] Test secret is readable by Traefik

4. **Update Ingress Configuration**
   - [ ] Review all ingress files
   - [ ] Add TLS configuration to ingresses
   - [ ] Apply ingress updates

5. **Testing & Validation**
   - [ ] Verify HTTPS endpoints work
   - [ ] Check certificate validity
   - [ ] Monitor Traefik logs
   - [ ] Document any issues

6. **Documentation**
   - [ ] Create canonical source doc
   - [ ] Create management scripts
   - [ ] Document renewal process
   - [ ] Add to runbook

7. **Cleanup & Commit**
   - [ ] Store certificates in certs/
   - [ ] Update .gitignore if needed
   - [ ] Commit documentation and scripts

---

## Success Criteria

- ✅ `fluxibri-wildcard-tls` secret exists in Kubernetes
- ✅ All ingresses can reference the TLS secret
- ✅ HTTPS access works to at least 2 endpoints
- ✅ Traefik logs show successful certificate loading
- ✅ Documentation complete and stored in canonical location
- ✅ All changes committed to git

---

## Timeline Estimate

- Phase 1 (Assessment): ✅ 10 min (done)
- Phase 2 (Certs): 5 min
- Phase 3 (Ingress): 15 min
- Phase 4 (Testing): 10 min
- Phase 5 (Documentation): 20 min
- Phase 6 (Storage): 5 min
- **Total: ~65 minutes**

---

**Status:** Ready to proceed to Phase 2 (Certificate Generation)
