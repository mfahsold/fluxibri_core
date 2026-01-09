---
title: "RBAC Configuration Guide"
summary: "Kubernetes Role-Based Access Control setup"
updated: 2026-01-09
---

# RBAC Configuration Guide

**WIP:** Placeholder for RBAC configuration documentation.

## Quick Reference

```bash
# Create service account
kubectl create serviceaccount <sa-name> -n <namespace>

# Create role
kubectl create role <role-name> --verb=get,list --resource=pods -n <namespace>

# Bind role to service account
kubectl create rolebinding <binding-name> --role=<role-name> --serviceaccount=<namespace>:<sa-name> -n <namespace>

# Verify permissions
kubectl auth can-i get pods --as=system:serviceaccount:<namespace>:<sa-name> -n <namespace>
```

## 🔗 See Also

- [Kubernetes RBAC Docs](https://kubernetes.io/docs/reference/access-authn-authz/rbac/)
- [Cluster Operations Runbook](../Cluster_Operations_Runbook.md)
