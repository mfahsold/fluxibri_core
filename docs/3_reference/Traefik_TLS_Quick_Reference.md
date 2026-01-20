---
title: "Traefik TLS Quick Reference"
summary: "Quick command reference for Traefik TLS certificate operations"
updated: 2026-01-09
---

# Traefik TLS Quick Reference

## Current Status (Jan 9, 2026)

```
✅ Certificate: Generated and deployed
✅ Secret: fluxibri-wildcard-tls (default, search namespaces)
✅ Domain: *.fluxibri.lan (wildcard)
✅ Validity: Jan 9 2026 - Jan 9 2027
✅ Traefik: Running, no TLS errors
✅ HTTPS Endpoints: All tested and working
```

---

## Quick Commands

### Test HTTPS Endpoints
```bash
# Test any HTTPS endpoint
curl -k https://search.fluxibri.lan/
curl -k https://montage-ai.fluxibri.lan/
curl -k https://mcp.fluxibri.lan/

# Expected: HTTP 200 or appropriate service response
```

### Check Certificate Details
```bash
# Local certificate
openssl x509 -in certs/fluxibri-wildcard.crt -noout -text | head -20

# Certificate in Kubernetes secret
kubectl get secret fluxibri-wildcard-tls -o jsonpath='{.data.tls\.crt}' | \
  base64 -d | openssl x509 -noout -subject -dates
```

### Check Traefik TLS Status
```bash
# View TLS-related logs
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik --tail=50 | grep -i tls

# Should show NO errors like "secret ... does not exist"
```

### Verify Secrets Exist
```bash
# Check all namespaces
kubectl get secret fluxibri-wildcard-tls -A

# Output should show: default, search
# If missing in any namespace, create with:
kubectl create secret tls fluxibri-wildcard-tls \
  --cert=certs/fluxibri-wildcard.crt \
  --key=certs/fluxibri-wildcard.key \
  --namespace=<namespace> \
  --dry-run=client -o yaml | kubectl apply -f -
```

---

## Troubleshooting Quick Fixes

### Issue: "secret does not exist" in Traefik logs
```bash
# 1. Find which ingress is misconfigured
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik --tail=50 | grep -i error

# 2. Check ingress file for wrong secret name
grep -r "secretName:" deploy/k3s --include="*.yaml" | grep -v "fluxibri-wildcard-tls"

# 3. Fix secret reference (change fluxibri-tls → fluxibri-wildcard-tls)
# 4. Restart Traefik
kubectl rollout restart deployment/traefik -n kube-system
```

### Issue: HTTPS returns "Connection refused"
```bash
# Check if service is running
curl -k https://your-service.fluxibri.lan/

# If service not running:
kubectl get pods | grep your-service

# If ingress misconfigured:
kubectl get ingress
kubectl describe ingress <ingress-name>
```

### Issue: Certificate validation fails in browser
```bash
# Option 1: Use curl with -k flag
curl -k https://example.fluxibri.lan/

# Option 2: Trust certificate in browser/OS (see setup guide)
# Option 3: Extract and import certificate to system keystore
```

---

## Annual Renewal (Due: Dec 9, 2026)

```bash
# 1. Backup current certificate
mkdir -p certs/archive
cp certs/fluxibri-wildcard.crt certs/archive/fluxibri-wildcard_2026-01-09.crt
cp certs/fluxibri-wildcard.key certs/archive/fluxibri-wildcard_2026-01-09.key

# 2. Generate new certificate
cd certs && \
openssl genrsa -out fluxibri-wildcard.key 2048 && \
openssl req -new -x509 -key fluxibri-wildcard.key \
  -out fluxibri-wildcard.crt -days 365 \
  -subj "/C=DE/O=Fluxibri/CN=*.fluxibri.lan"

# 3. Update Kubernetes secrets
for ns in default search; do
  kubectl delete secret fluxibri-wildcard-tls -n $ns
  kubectl create secret tls fluxibri-wildcard-tls \
    --cert=certs/fluxibri-wildcard.crt \
    --key=certs/fluxibri-wildcard.key \
    --namespace=$ns \
    --dry-run=client -o yaml | kubectl apply -f -
done

# 4. Restart Traefik
kubectl rollout restart deployment/traefik -n kube-system

# 5. Verify
curl -k https://search.fluxibri.lan/ && echo "✅ Renewal successful"

# 6. Update docs
# - Update "Certificate Expiration" dates in setup guide
# - Update CHANGELOG.md
# - Commit changes
```

---

## Common Ingress Patterns

### Kubernetes Ingress (Standard)
```yaml
spec:
  tls:
  - hosts:
    - example.fluxibri.lan
    secretName: fluxibri-wildcard-tls  # ← Always this name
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

### Traefik IngressRoute
```yaml
spec:
  entryPoints:
    - websecure
  tls:
    secretName: fluxibri-wildcard-tls  # ← Always this name
  routes:
  - match: Host(`example.fluxibri.lan`)
    kind: Rule
    services:
    - name: my-service
      port: 8080
```

---

## Operational Checklist

**Monthly (or as needed):**
- [ ] `curl -k https://search.fluxibri.lan/` - Verify endpoint responding
- [ ] Check Traefik logs for TLS errors
- [ ] Verify secrets exist: `kubectl get secret fluxibri-wildcard-tls -A`

**Quarterly (once per season):**
- [ ] Full HTTPS test suite (test 3+ endpoints)
- [ ] Check certificate expiration: `openssl x509 -in certs/fluxibri-wildcard.crt -noout -dates`
- [ ] Review this documentation for accuracy

**Annually (Dec 9, 2026):**
- [ ] Generate new certificate (see renewal steps above)
- [ ] Update Kubernetes secrets
- [ ] Restart Traefik
- [ ] Verify all endpoints
- [ ] Update documentation dates
- [ ] Commit to git

---

## Emergency Procedures

### Traefik Pod Crashed (TLS not loading)
```bash
# 1. Check pod status
kubectl get pod -n kube-system -l app.kubernetes.io/name=traefik

# 2. View logs
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik

# 3. Restart
kubectl rollout restart deployment/traefik -n kube-system

# 4. Verify
kubectl rollout status deployment/traefik -n kube-system --timeout=30s
```

### Certificate File Lost
```bash
# 1. Extract from Kubernetes secret
kubectl get secret fluxibri-wildcard-tls -o jsonpath='{.data.tls\.crt}' | \
  base64 -d > certs/fluxibri-wildcard.crt

kubectl get secret fluxibri-wildcard-tls -o jsonpath='{.data.tls\.key}' | \
  base64 -d > certs/fluxibri-wildcard.key

# 2. Verify files
openssl x509 -in certs/fluxibri-wildcard.crt -noout -subject
```

### Secret Deleted
```bash
# 1. Recreate from local files
kubectl create secret tls fluxibri-wildcard-tls \
  --cert=certs/fluxibri-wildcard.crt \
  --key=certs/fluxibri-wildcard.key \
  --namespace=default \
  --dry-run=client -o yaml | kubectl apply -f -

# 2. Recreate in other namespaces as needed
kubectl create secret tls fluxibri-wildcard-tls \
  --cert=certs/fluxibri-wildcard.crt \
  --key=certs/fluxibri-wildcard.key \
  --namespace=search \
  --dry-run=client -o yaml | kubectl apply -f -

# 3. Restart Traefik
kubectl rollout restart deployment/traefik -n kube-system
```

---

## Configuration Files

**Certificate Files:**
- `certs/fluxibri-wildcard.crt` - Public certificate
- `certs/fluxibri-wildcard.key` - Private key
- `certs/archive/` - Previous certificates

**Kubernetes Secrets:**
- `default/fluxibri-wildcard-tls` - Default namespace
- `search/fluxibri-wildcard-tls` - Search namespace (SearXNG)

**Ingress Files Using This Certificate:**
- `deploy/k3s/apps/immich/ingress-immich.yaml`
- `deploy/k3s/apps/open-webui/ingress-openwebui.yaml`
- `deploy/k3s/apps/searxng/searxng.yaml`
- `See deploy/k3s/llama-box/ for current LLM ingress configuration`
- `deploy/k3s/core/mcp-gateway/ingress.yaml`

---

## Documentation Links

- **Full Setup Guide:** [`Traefik_TLS_Certificate_Setup.md`](./Traefik_TLS_Certificate_Setup.md)
- **Execution Summary:** [`TRAEFIK_TLS_EXECUTION_SUMMARY_2026-01-09.md`](../7_archive/TRAEFIK_TLS_EXECUTION_SUMMARY_2026-01-09.md)
- **Implementation Plan:** [`TRAEFIK_TLS_IMPLEMENTATION_PLAN_2026-01-09.md`](../7_archive/TRAEFIK_TLS_IMPLEMENTATION_PLAN_2026-01-09.md)

---

## Support

**For setup issues:** See `Traefik_TLS_Certificate_Setup.md` Troubleshooting section
**For renewal help:** Use Annual Renewal steps above
**For emergencies:** Use Emergency Procedures section

---

**Last Updated:** 2026-01-09
**Certificate Valid Until:** Jan 9, 2027
**Next Renewal:** Dec 2026
