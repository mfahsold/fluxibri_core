---
title: "Traefik TLS Certificate Setup (Self-Signed)"
summary: "Production-ready TLS certificate infrastructure for Traefik ingress controller using self-signed wildcards for internal *.fluxibri.lan domain"
updated: 2026-01-09
---

# Traefik TLS Certificate Setup

## Overview

This guide documents the production-ready TLS certificate infrastructure for Fluxibri's Traefik ingress controller, implemented using self-signed certificates for the internal `.lan` domain.

**Status:** ✅ Deployed and tested (2026-01-09)

**Key Facts:**
- **Domain:** `*.fluxibri.lan` (wildcard)
- **Certificate Type:** Self-signed RSA 2048-bit
- **Validity:** 365 days (Jan 9 2026 - Jan 9 2027)
- **Kubernetes Secret:** `fluxibri-wildcard-tls` (in default, search namespaces)
- **Traefik Status:** Running (1 pod, 39+ hours uptime)

---

## Why Self-Signed Certificates for .lan Domains?

### Comparison Table

| Method | DNS Validation | Cost | Complexity | Use Case |
|--------|---|---|---|---|
| Let's Encrypt | Requires external DNS | Free | High (ACME) | External domains (example.com) |
| Self-Signed | None needed | Free | Low (1 command) | **Internal LANs (.lan, .local)** ✅ |
| Custom CA | Manual | Free | Medium | Enterprise networks |

### Why .lan Unsuitable for Let's Encrypt

- `.lan` is IETF reserved for local networks (RFC 6762)
- External validation services cannot reach `.lan` domains
- Let's Encrypt ACME challenges fail
- **Solution:** Use self-signed certificates for trusted internal network

---

## Implementation Steps

### Phase 1: Certificate Generation

**File Locations:**
- Private Key: `certs/fluxibri-wildcard.key`
- Certificate: `certs/fluxibri-wildcard.crt`
- Backup: `certs/archive/` (for renewals)

**Generation Command:**
```bash
cd certs && \
openssl genrsa -out fluxibri-wildcard.key 2048 && \
openssl req -new -x509 \
  -key fluxibri-wildcard.key \
  -out fluxibri-wildcard.crt \
  -days 365 \
  -subj "/C=DE/O=Fluxibri/CN=*.fluxibri.lan"
```

**Verification:**
```bash
openssl x509 -in fluxibri-wildcard.crt -noout -text | grep -E "Subject:|CN="
openssl x509 -in fluxibri-wildcard.crt -noout -dates
# Output: CN=*.fluxibri.lan, valid Jan 9 2026 - Jan 9 2027
```

### Phase 2: Kubernetes Secret Creation

**Create secret in default namespace:**
```bash
kubectl create secret tls fluxibri-wildcard-tls \
  --cert=certs/fluxibri-wildcard.crt \
  --key=certs/fluxibri-wildcard.key \
  --namespace=default \
  --dry-run=client -o yaml | kubectl apply -f -
```

**Create secret in other namespaces (as needed):**
```bash
# For search namespace (SearXNG)
kubectl create secret tls fluxibri-wildcard-tls \
  --cert=certs/fluxibri-wildcard.crt \
  --key=certs/fluxibri-wildcard.key \
  --namespace=search \
  --dry-run=client -o yaml | kubectl apply -f -
```

**Verify secret exists:**
```bash
kubectl get secrets -A | grep fluxibri-wildcard-tls
# Output:
# default       fluxibri-wildcard-tls                kubernetes.io/tls   2   Jan9
# search        fluxibri-wildcard-tls                kubernetes.io/tls   2   Jan9
```

**Verify secret contents (spot check):**
```bash
# Verify certificate decodes correctly
kubectl get secret fluxibri-wildcard-tls -o jsonpath='{.data.tls\.crt}' | \
  base64 -d | openssl x509 -noout -subject
# Output: subject=C=DE, O=Fluxibri, CN=*.fluxibri.lan

# Verify key decodes correctly
kubectl get secret fluxibri-wildcard-tls -o jsonpath='{.data.tls\.key}' | \
  base64 -d | openssl pkey -noout -text | grep "RSA\|Private"
```

### Phase 3: Ingress Configuration

**Format for Kubernetes Ingress:**
```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: my-ingress
spec:
  ingressClassName: traefik
  tls:
  - hosts:
    - example.fluxibri.lan
    secretName: fluxibri-wildcard-tls  # ← Reference the secret
  rules:
  - host: example.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: my-service
            port:
              number: 8080
```

**Format for Traefik IngressRoute:**
```yaml
apiVersion: traefik.io/v1alpha1
kind: IngressRoute
metadata:
  name: my-ingressroute
spec:
  entryPoints:
    - websecure
  routes:
  - match: Host(`example.fluxibri.lan`)
    kind: Rule
    services:
    - name: my-service
      port: 8080
  tls:
    secretName: fluxibri-wildcard-tls  # ← Reference the secret
```

**Key Points:**
- Both Ingress and IngressRoute must reference `fluxibri-wildcard-tls`
- Secret must exist in the same namespace or be accessible
- Traefik automatically loads the certificate for matching hosts

---

## Current Deployment Status

### Active Ingresses Using fluxibri-wildcard-tls

| Service | Hostname | Type | Status |
|---------|----------|------|--------|
| Immich | immich.fluxibri.lan | Ingress | ✅ Active |
| Open WebUI | webui.fluxibri.lan | Ingress | ✅ Active |
| SearXNG | search.fluxibri.lan | IngressRoute | ✅ Active |
| llama.cpp | llm.fluxibri.lan | Ingress | ✅ Configured |
| MCP Gateway | mcp.fluxibri.lan | Ingress | ✅ Active |

### Testing HTTPS Access

```bash
# Test endpoint with self-signed certificate
curl -k https://search.fluxibri.lan/
# Returns: 200 OK

# Verify certificate details
curl -k -v https://search.fluxibri.lan/ 2>&1 | grep -E "subject:|issuer:|CN="
# Output:
# * subject: C=DE; O=Fluxibri; CN=*.fluxibri.lan
# * issuer: C=DE; O=Fluxibri; CN=*.fluxibri.lan
```

### Browser Trust Configuration

**macOS (trusting self-signed certificate):**
```bash
# Export certificate from pod
kubectl get secret fluxibri-wildcard-tls -o jsonpath='{.data.tls\.crt}' | \
  base64 -d > ~/Downloads/fluxibri.crt

# Add to Keychain
open ~/Downloads/fluxibri.crt

# In Keychain Access:
# 1. Search for "*.fluxibri.lan"
# 2. Double-click the certificate
# 3. Expand "Trust" section
# 4. Set "When using this certificate" to "Always Trust"
# 5. Close and re-enter password
```

**Chrome/Chromium (Linux):**
- Option 1: Use `-k`/`--insecure` flag with curl
- Option 2: Configure in chrome://flags or settings for corporate networks
- Option 3: Add to OS-level certificate store

---

## Certificate Renewal (Annual)

### When to Renew

Certificate expires: **Jan 9 2027**

Renewal window: **Start Dec 2026** (30 days before expiration)

### Renewal Procedure

**Step 1: Generate new certificate**
```bash
cd certs && \
mkdir -p archive && \
# Backup old certificate
cp fluxibri-wildcard.crt archive/fluxibri-wildcard_2026-01-09.crt && \
cp fluxibri-wildcard.key archive/fluxibri-wildcard_2026-01-09.key && \
# Generate new certificate
openssl genrsa -out fluxibri-wildcard.key 2048 && \
openssl req -new -x509 \
  -key fluxibri-wildcard.key \
  -out fluxibri-wildcard.crt \
  -days 365 \
  -subj "/C=DE/O=Fluxibri/CN=*.fluxibri.lan"
```

**Step 2: Update Kubernetes secret**
```bash
# Delete old secret (will force regeneration)
kubectl delete secret fluxibri-wildcard-tls -n default
kubectl delete secret fluxibri-wildcard-tls -n search

# Create new secret
kubectl create secret tls fluxibri-wildcard-tls \
  --cert=certs/fluxibri-wildcard.crt \
  --key=certs/fluxibri-wildcard.key \
  --namespace=default \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl create secret tls fluxibri-wildcard-tls \
  --cert=certs/fluxibri-wildcard.crt \
  --key=certs/fluxibri-wildcard.key \
  --namespace=search \
  --dry-run=client -o yaml | kubectl apply -f -
```

**Step 3: Restart Traefik to reload certificate**
```bash
kubectl rollout restart deployment/traefik -n kube-system
kubectl rollout status deployment/traefik -n kube-system --timeout=30s
```

**Step 4: Verify**
```bash
curl -k https://search.fluxibri.lan/ && echo "✅ Certificate renewal successful"
```

**Step 5: Update this documentation**
```bash
# Update the "Certificate expires" date above
# Update CHANGELOG.md with renewal note
# Commit changes
git add . && git commit -m "docs: Update TLS certificate after renewal (valid Jan 9 2027)"
```

---

## Troubleshooting

### Issue: `ERR Error configuring TLS error="secret <namespace>/<name> does not exist"`

**Symptoms:**
- Traefik logs show TLS configuration errors
- HTTPS requests might still work (uses default TLS)
- Specific hostname TLS might fail

**Root Cause:**
- Ingress references TLS secret that doesn't exist in that namespace
- Wrong secret name (e.g., `fluxibri-tls` instead of `fluxibri-wildcard-tls`)

**Solution:**
1. Check which secret the ingress is referencing:
   ```bash
   grep -r "secretName:" deploy/k3s --include="*.yaml" | grep -v fluxibri-wildcard-tls
   ```

2. Update ingress to use `fluxibri-wildcard-tls`:
   ```bash
   sed -i 's/secretName: fluxibri-tls/secretName: fluxibri-wildcard-tls/g' \
     deploy/k3s/**/*ingress*.yaml
   ```

3. Ensure secret exists in the namespace:
   ```bash
   kubectl get secret fluxibri-wildcard-tls -n <namespace>
   # If missing, create it:
   kubectl create secret tls fluxibri-wildcard-tls \
     --cert=certs/fluxibri-wildcard.crt \
     --key=certs/fluxibri-wildcard.key \
     --namespace=<namespace> \
     --dry-run=client -o yaml | kubectl apply -f -
   ```

4. Restart Traefik:
   ```bash
   kubectl rollout restart deployment/traefik -n kube-system
   ```

### Issue: Browser shows "Connection refused" or "Insecure connection"

**Solution:**
- Use `curl -k` or configure browser to trust self-signed certificates (see Browser Trust Configuration above)
- Verify certificate is actually deployed:
  ```bash
  curl -k -v https://example.fluxibri.lan 2>&1 | grep "subject:"
  ```

### Issue: Certificate expired warning after 1 year

**Solution:**
- Renew certificate (see Certificate Renewal section)
- Generate new certificate and update Kubernetes secret
- Restart Traefik

---

## Security Considerations (Internal Network)

### Risks Mitigated

✅ **Encrypted in transit** - TLS prevents man-in-the-middle attacks on LAN
✅ **Trusted network** - Self-signed acceptable for internal .lan domain
✅ **Private keys protected** - Stored in Kubernetes Secrets with RBAC
✅ **No external exposure** - .lan domain not routable externally

### Risks Remaining

⚠️ **No certificate verification** - Self-signed, so client must trust issuer
⚠️ **Certificate revocation** - Manual renewal process (no OCSP)
⚠️ **Key rotation** - Requires manual intervention annually

### Recommendations

For production .lan deployments:
1. ✅ Keep TLS certificates in git-ignored `certs/` directory
2. ✅ Back up certificates and keys in `certs/archive/`
3. ✅ Store Kubernetes secrets with RBAC protection
4. ✅ Document renewal dates (annual renewal schedule)
5. ⚠️ Consider certificate management service for multi-year deployments

---

## Configuration Files Reference

### Kubernetes Secret Storage

```yaml
# Location: Kubernetes cluster (default & search namespaces)
apiVersion: v1
kind: Secret
metadata:
  name: fluxibri-wildcard-tls
  namespace: default
type: kubernetes.io/tls
data:
  tls.crt: <base64-encoded-certificate>
  tls.key: <base64-encoded-private-key>
```

### Local Certificate Storage

```
certs/
├── fluxibri-wildcard.crt      # Current self-signed certificate
├── fluxibri-wildcard.key      # Current private key
└── archive/
    ├── fluxibri-wildcard_2026-01-09.crt
    ├── fluxibri-wildcard_2026-01-09.key
    └── ... (previous years)
```

### Ingress Files Using the Certificate

- `deploy/k3s/apps/immich/ingress-immich.yaml`
- `deploy/k3s/apps/open-webui/ingress-openwebui.yaml`
- `deploy/k3s/apps/searxng/searxng.yaml` (IngressRoute)
- `See deploy/k3s/llama-box/ for current LLM ingress configuration`
- `deploy/k3s/core/mcp-gateway/ingress.yaml`

---

## Links & References

- **Implementation Plan:** [docs/7_archive/TRAEFIK_TLS_IMPLEMENTATION_PLAN_2026-01-09.md](../7_archive/TRAEFIK_TLS_IMPLEMENTATION_PLAN_2026-01-09.md)
- **Traefik Documentation:** https://doc.traefik.io/traefik/
- **Kubernetes Ingress TLS:** https://kubernetes.io/docs/concepts/services-networking/ingress/#tls
- **OpenSSL Manual:** https://www.openssl.org/docs/man3.0/man1/openssl.html
- **Self-Signed Certificates Best Practices:** https://en.wikipedia.org/wiki/Self-signed_certificate

---

## Maintenance Checklist

**Quarterly Review:**
- [ ] Verify TLS secret exists in all required namespaces
- [ ] Check Traefik logs for TLS configuration errors
- [ ] Test at least 3 HTTPS endpoints

**Annually (before Jan 9):**
- [ ] Generate new certificate (365 days validity)
- [ ] Backup old certificate to `certs/archive/`
- [ ] Update Kubernetes secrets
- [ ] Restart Traefik
- [ ] Verify HTTPS endpoints working
- [ ] Update documentation with new expiration date

**On Deployment Changes:**
- [ ] If adding new ingress, ensure it references `fluxibri-wildcard-tls`
- [ ] If adding new namespace, create TLS secret in that namespace
- [ ] Test HTTPS endpoint after deployment

---

**Last Updated:** 2026-01-09
**Next Review:** 2026-02-09
**Certificate Expiration:** Jan 9 2027
**Renewal Deadline:** Dec 9 2026
