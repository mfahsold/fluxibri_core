---
title: "TLS Certificate Management"
summary: "Points to Registry TLS Complete Setup Guide"
updated: 2026-01-09
---

# TLS Certificate Management

**For complete TLS setup (registry, ingress, cluster certificates), see:**

[Registry TLS Complete Setup Guide](Registry_TLS_Complete_Setup.md)

## Quick Reference

```bash
# Check registry certificate
curl -v https://registry.fluxibri.lan:5000/v2/_catalog

# Verify ingress TLS
kubectl get certificate -A
kubectl describe certificate <cert-name>

# Check cert expiration
openssl s_client -connect registry.fluxibri.lan:5000 </dev/null 2>/dev/null | openssl x509 -noout -dates
```
