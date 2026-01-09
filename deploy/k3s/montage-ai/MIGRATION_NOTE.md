---
title: "Montage-AI - Migration to Exo Backend"
updated: 2026-01-09
---

# Montage-AI - Migration to Exo Backend

## Status: Pending Migration

Montage-AI currently references KubeAI in the following files:
- `deployment.yaml` (3 references)
- `KUBEAI_INTEGRATION.md` (22 references)
- `KUBEAI_INTEGRATION_GUIDE.md` (17 references)

## Action Required

To migrate Montage-AI to the v2 stack with Exo:

1. **Update API Endpoint** in `deployment.yaml`:
   ```yaml
   # OLD (KubeAI):
   - name: AI_API_ENDPOINT
     value: "http://kubeai.kubeai-system.svc.cluster.local:80/openai/v1"

   # NEW (Exo):
   - name: AI_API_ENDPOINT
     value: "http://exo-api.exo-system.svc.cluster.local:52415/v1"
   ```

2. **Update Documentation**:
   - Replace `KUBEAI_INTEGRATION.md` with `EXO_INTEGRATION.md`
   - Update `KUBEAI_INTEGRATION_GUIDE.md` references to Exo

3. **Test Compatibility**:
   - Verify Montage-AI works with Exo's OpenAI-compatible API
   - Check model names are compatible (Exo uses different model naming)

## References

- Exo Deployment: `deploy/k3s/exo/README.md`
- Exo Quick Reference: `docs/2_how-to/deploy/Exo_Quick_Reference.md`
- Migration Guide: `docs/5_development/migration_to_v2_stack.md`

---

**Note**: This migration is low priority as Montage-AI is a standalone component.
It will continue to function if KubeAI is still deployed, but should eventually
be updated to use the Exo distributed inference backend.
