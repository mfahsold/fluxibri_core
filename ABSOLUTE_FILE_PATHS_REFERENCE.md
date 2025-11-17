# Absolute File Paths Reference

## Configuration Files Analyzed

### Core Environment Configuration
```
/home/codeai/fluxibri_core/.env                                    (66 KB)
/home/codeai/fluxibri_core/.env.example                            (66 KB)
/home/codeai/fluxibri_core/.env.local                              (2.7 KB)
/home/codeai/fluxibri_core/.env.local.backup_2025_11_09            (2.7 KB)
```

### Open WebUI Configuration
```
/home/codeai/fluxibri_core/deploy/k3s/bases/openwebui/openwebui-config-seed.json   (Kustomize-managed DB seed)
/home/codeai/fluxibri_core/deploy/k3s/bases/openwebui/open-webui-config-seed-job.yaml (Job wiring seed config)
/home/codeai/fluxibri_core/deploy/k3s/bases/openwebui/open-webui-pipelines-pvc.yaml   (Pipelines PVC via base)
/home/codeai/fluxibri_core/deploy/k3s/ingress-openwebui.yaml              (Kubernetes)
/home/codeai/fluxibri_core/deploy/k3s/kubeai-values-open-webui-enhanced.yaml
/home/codeai/fluxibri_core/deploy/configs/open-webui-config.json           (Legacy JSON template; retained for reference)
```

### n8n Configuration
```
/home/codeai/fluxibri_core/deploy/k3s/n8n.yaml                    (Complete K3s manifest)
/home/codeai/fluxibri_core/docs/how-to/n8n_Setup.md
/home/codeai/fluxibri_core/docs/how-to/n8n_KubeAI_Workflow.md
/home/codeai/fluxibri_core/docs/how-to/n8n_Frontend_Integration_Plan.md
```

### ComfyUI Configuration
```
/home/codeai/fluxibri_core/deploy/k3s/comfyui-gpu.yaml            (K3s manifest - not deployed)
/home/codeai/fluxibri_core/deploy/k3s/comfyui-test-workflow.json  (Sample workflow)
```

### KubeAI & Ingress Configuration
```
/home/codeai/fluxibri_core/deploy/k3s/ingress-kubeai.yaml
/home/codeai/fluxibri_core/deploy/k3s/ingress-openwebui.yaml
/home/codeai/fluxibri_core/deploy/k3s/ingress-searxng.yaml
/home/codeai/fluxibri_core/deploy/k3s/ingress-grafana.yaml
/home/codeai/fluxibri_core/deploy/k3s/ingress-services-consolidated.yaml

KubeAI Model Configurations:
/home/codeai/fluxibri_core/deploy/k3s/kubeai-cpu-models.yaml
/home/codeai/fluxibri_core/deploy/k3s/kubeai-ollama-models.yaml
/home/codeai/fluxibri_core/deploy/k3s/kubeai-models-extended.yaml
/home/codeai/fluxibri_core/deploy/k3s/kubeai-models-optimized.yaml
/home/codeai/fluxibri_core/deploy/k3s/kubeai-prometheus-rules.yaml
/home/codeai/fluxibri_core/deploy/k3s/kubeai-resource-profiles-enhanced.yaml
/home/codeai/fluxibri_core/deploy/k3s/kubeai-values-cpu-x86.yaml
/home/codeai/fluxibri_core/deploy/k3s/kubeai-values-open-webui-enhanced.yaml
```

### Docker Compose Files
```
/home/codeai/fluxibri_core/docker-compose.yml                      (Root level)
/home/codeai/fluxibri_core/docker-compose.minimal-llmd.yml
/home/codeai/fluxibri_core/deploy/compose/docker-compose.yml      (Main compose)
/home/codeai/fluxibri_core/deploy/compose/docker-compose.minimal.yml
/home/codeai/fluxibri_core/deploy/compose/docker-compose.multinode.yml
/home/codeai/fluxibri_core/deploy/compose/docker-compose.worker.yml
/home/codeai/fluxibri_core/deploy/compose/docker-compose.axera-worker.yml
/home/codeai/fluxibri_core/deploy/compose/docker-compose.redis-cluster.yml
/home/codeai/fluxibri_core/deploy/compose/docker-compose.override.multinode.yml
/home/codeai/fluxibri_core/deploy/compose/.env.compose
/home/codeai/fluxibri_core/deploy/compose/.env.production
/home/codeai/fluxibri_core/deploy/compose/searxng.yml
/home/codeai/fluxibri_core/deploy/compose/simple-compose.yml
/home/codeai/fluxibri_core/deploy/compose/searxng/settings.yml
```

### Monitoring & Dashboard Configuration
```
/home/codeai/fluxibri_core/deploy/k3s/monitoring/values.tmpl.yaml
/home/codeai/fluxibri_core/deploy/k3s/monitoring/kustomization.yaml
/home/codeai/fluxibri_core/deploy/k3s/monitoring/provisioning/datasources/fluxibri-prometheus.yaml
/home/codeai/fluxibri_core/docs/monitoring/grafana/fluxibri-kubeai-overview-dashboard.json
/home/codeai/fluxibri_core/infra/monitoring/fluxibri_workers_dashboard.json
/home/codeai/fluxibri_core/infra/monitoring/fluxibri_scheduler_dashboard.json
/home/codeai/fluxibri_core/infra/monitoring/fluxibri_orchestrator_dashboard.json
/home/codeai/fluxibri_core/infra/monitoring/fluxibri_health_dashboard.json
/home/codeai/fluxibri_core/deploy/k3s/vllm-grafana-dashboard.json
```

### Infrastructure & Documentation
```
/home/codeai/fluxibri_core/INFRASTRUCTURE_AUDIT_2025_11_09.md
/home/codeai/fluxibri_core/HARDWARE_REALITY_SESSION_SUMMARY.md
/home/codeai/fluxibri_core/NEXT_STEPS_AFTER_HARDWARE_DISCOVERY.md
/home/codeai/fluxibri_core/CODEBASE_CONFIGURATION_INVENTORY.md          (NEW - Generated)
```

### K3s Infrastructure Files
```
/home/codeai/fluxibri_core/deploy/k3s/registries.yaml
/home/codeai/fluxibri_core/deploy/k3s/redis.yaml
/home/codeai/fluxibri_core/deploy/k3s/dnsmasq.yaml
/home/codeai/fluxibri_core/deploy/k3s/orchestrator.yaml
/home/codeai/fluxibri_core/deploy/k3s/voice-service.yaml
/home/codeai/fluxibri_core/deploy/k3s/mcpo.yaml
/home/codeai/fluxibri_core/deploy/k3s/storage-local.yaml
/home/codeai/fluxibri_core/deploy/k3s/storage-smb.yaml
/home/codeai/fluxibri_core/deploy/k3s/worker-small.yaml
/home/codeai/fluxibri_core/deploy/k3s/splash-screen.yaml
/home/codeai/fluxibri_core/deploy/k3s/coredns-custom.yaml
```

### Helm Charts
```
/home/codeai/fluxibri_core/deploy/helm/fluxibri/values.yaml
/home/codeai/fluxibri_core/deploy/helm/fluxibri/templates/orchestrator.yaml
/home/codeai/fluxibri_core/deploy/helm/fluxibri/templates/llmd-httproute.yaml
/home/codeai/fluxibri_core/deploy/helm/fluxibri/templates/llmd-inferencepools.yaml
/home/codeai/fluxibri_core/deploy/helm/fluxibri/templates/_helpers.tpl
```

### SearxNG Configuration
```
/home/codeai/fluxibri_core/deploy/k3s/searxng/values.yaml
/home/codeai/fluxibri_core/deploy/k3s/searxng/Chart.yaml
/home/codeai/fluxibri_core/deploy/k3s/searxng/README.md
/home/codeai/fluxibri_core/deploy/k3s/searxng/templates/deployment.yaml
/home/codeai/fluxibri_core/deploy/k3s/searxng/templates/service.yaml
/home/codeai/fluxibri_core/deploy/k3s/searxng/templates/ingress.yaml
/home/codeai/fluxibri_core/deploy/k3s/searxng/templates/configmap.yaml
/home/codeai/fluxibri_core/deploy/k3s/searxng/templates/secret.yaml
```

## Documentation References

### Open WebUI Documentation
```
/home/codeai/fluxibri_core/docs/how-to/deploy/Open_WebUI_Quick_Wins_Phase_1_5.md
/home/codeai/fluxibri_core/docs/how-to/deploy/OPEN_WEBUI_LOCAL_SETUP.md
/home/codeai/fluxibri_core/docs/how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md
/home/codeai/fluxibri_core/docs/how-to/deploy/Open_WebUI_Community_Tools_Guide.md
/home/codeai/fluxibri_core/docs/how-to/deploy/Open_WebUI_IaC_Configuration.md
/home/codeai/fluxibri_core/docs/how-to/deploy/Open_WebUI_Configuration_After_Setup.md
/home/codeai/fluxibri_core/docs/technical/guides/Open_WebUI_Configuration_Guide.md
/home/codeai/fluxibri_core/docs/2_how-to/setup/quickstart_open_webui.md
```

### Infrastructure & Deployment Documentation
```
/home/codeai/fluxibri_core/docs/how-to/deploy/INFRASTRUCTURE_INDEX.md
/home/codeai/fluxibri_core/docs/how-to/deploy/Repository_Idempotency_Guide.md
/home/codeai/fluxibri_core/docs/how-to/deploy/Multinode_Quick_Reference.md
/home/codeai/fluxibri_core/docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md
/home/codeai/fluxibri_core/docs/how-to/deploy/K3s_Worker_Quick_Start.md
/home/codeai/fluxibri_core/docs/how-to/deploy/K3s_Worker_Node_Setup.md
/home/codeai/fluxibri_core/docs/deployment/DEPLOYMENT_STATUS.md
```

### Archived Documentation (Legacy)
```
/home/codeai/fluxibri_core/docs/general/archive/legacy/deprecated_env_fragments/
  ├── .env.energy
  ├── .env.timeouts
  ├── .env.warp
  ├── .env.redis
  ├── .env.system
  ├── .env.models
  ├── .env.local.example
  └── .env.multinode

/home/codeai/fluxibri_core/docs/general/archive/legacy/outdated_configs/
  ├── .env.cascade-minimal
  ├── .env.cascade
  ├── .env.workers
  ├── .env.grpc
  └── .env.worker.example

/home/codeai/fluxibri_core/docs/general/archive/legacy/deploy_guides_2025_11_04/
  ├── Open_WebUI_KubeAI_Configuration_Guide.md
  ├── OPEN_WEBUI_KubeAI_Configuration.md
  └── KubeAI_Cluster_Status_2025_11_04.md
```

## Configuration Variable Reference Locations

### KUBEAI_ENDPOINT References
```
/home/codeai/fluxibri_core/.env.example                           (Line 762)
/home/codeai/fluxibri_core/.env.local                             (Line 78)
/home/codeai/fluxibri_core/INFRASTRUCTURE_AUDIT_2025_11_09.md     (Documentation)
/home/codeai/fluxibri_core/NEXT_STEPS_AFTER_HARDWARE_DISCOVERY.md (Example curl)
/home/codeai/fluxibri_core/deploy/k3s/kubeai-values-open-webui-enhanced.yaml
/home/codeai/fluxibri_core/deploy/configs/open-webui-config.json  (Hardcoded)
```

### OPENAI_API_BASE_URL References
```
/home/codeai/fluxibri_core/.env.example                           (Not documented)
/home/codeai/fluxibri_core/deploy/compose/docker-compose.yml      (Line 200)
/home/codeai/fluxibri_core/deploy/k3s/kubeai-values-open-webui-enhanced.yaml
```

### N8N Configuration References
```
/home/codeai/fluxibri_core/.env.example                           (Lines 45-51)
/home/codeai/fluxibri_core/.env                                   (Lines 45-51)
/home/codeai/fluxibri_core/.env.local                             (Lines 120-131)
/home/codeai/fluxibri_core/deploy/k3s/n8n.yaml                    (Complete secret)
```

### REGISTRY References
```
/home/codeai/fluxibri_core/.env.example                           (Line 80: localhost:5000)
/home/codeai/fluxibri_core/.env                                   (Line 80: localhost:5000)
/home/codeai/fluxibri_core/.env.local                             (Line 12: 192.168.1.13:5000)
/home/codeai/fluxibri_core/deploy/k3s/registries.yaml
```

## Scripts and Tools

### Quickstart Scripts
```
/home/codeai/fluxibri_core/scripts/quickstart/prepare.sh
/home/codeai/fluxibri_core/scripts/test/test_open_webui_integration.sh
/home/codeai/fluxibri_core/scripts/utils/update-openwebui-config.sh
/home/codeai/fluxibri_core/scripts/utils/import-openwebui-tools.sh
```

### K3s Scripts
```
/home/codeai/fluxibri_core/scripts/k3s/apply_hf_secret.sh
/home/codeai/fluxibri_core/scripts/k3s/prepare_local_path_storage.sh
/home/codeai/fluxibri_core/deploy/k3s/test-resource-profiles.sh
```

---

**Report Generated**: 2025-11-09
**Total Configuration Files Analyzed**: 150+
**New Report Generated**: CODEBASE_CONFIGURATION_INVENTORY.md (20 KB)
