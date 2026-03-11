# Robustness Operations Runbook

## Overview

This runbook provides operational procedures for maintaining and troubleshooting the enhanced robustness features in the Fluxibri cluster.

## Quick Reference

### Essential Commands

```bash
# Validate cluster configuration
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# Reconcile cluster baseline
./scripts/ops/reconcile_cluster_baseline.sh --apply

# Monitor cluster health
./scripts/ops/enhanced/enhanced_monitoring.sh health

# Check circuit breaker status
./scripts/ops/enhanced/circuit_breaker.sh list

# Implement robustness improvements
./scripts/ops/enhanced/implement_robustness_improvements.sh all

# Generate health report
./scripts/ops/enhanced/enhanced_monitoring.sh report
```

## Daily Operations

### Morning Health Check

Run this checklist every morning:

```bash
# 1. Validate configuration
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# 2. Check cluster baseline
./scripts/ops/reconcile_cluster_baseline.sh --check

# 3. Run health check
./scripts/ops/enhanced/enhanced_monitoring.sh health

# 4. Check circuit breaker status
./scripts/ops/enhanced/circuit_breaker.sh list

# 5. Generate health report
./scripts/ops/enhanced/enhanced_monitoring.sh report
```

### Weekly Tasks

Every Monday:

```bash
# 1. Full configuration validation
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# 2. Reconcile cluster baseline
./scripts/ops/reconcile_cluster_baseline.sh --apply

# 3. Check for hardcoded values
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml --check

# 4. Review monitoring metrics
kubectl get prometheusrule -n monitoring robustness-rules
```

## Troubleshooting

### Configuration Issues

#### Problem: Configuration validation fails
```bash
# Check YAML syntax
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# Fix hardcoded values
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml --fix

# Reconcile baseline
./scripts/ops/reconcile_cluster_baseline.sh --apply
```

#### Problem: Hardcoded values detected
```bash
# View hardcoded values
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# Fix automatically (if supported)
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml --fix

# Manual fix required for:
# - IP addresses in network policies
# - Service URLs in deployment manifests
```

### Monitoring Issues

#### Problem: High resource usage detected
```bash
# Check current usage
./scripts/ops/enhanced/enhanced_monitoring.sh health

# Check VPA recommendations (if installed)
kubectl get vpa -A

# Scale resources manually if needed
kubectl patch deployment llama-box-performance -n llama-box-system --type='json' -p='[{"op": "replace", "path": "/spec/template/spec/containers/0/resources", "value": {"requests": {"cpu": "2", "memory": "4Gi"}, "limits": {"cpu": "8", "memory": "16Gi"}}}]'
```

#### Problem: Service unavailable
```bash
# Check circuit breaker status
./scripts/ops/enhanced/circuit_breaker.sh list

# Check service health
./scripts/ops/enhanced/circuit_breaker.sh status <service-name>

# Manually close circuit if needed
./scripts/ops/enhanced/circuit_breaker.sh close <service-name>

# Check pod status
kubectl get pods -A -l app=<service-name>
```

### Network Issues

#### Problem: Pods can't reach external services
```bash
# Check network policies
kubectl get networkpolicy -A

# Check egress whitelist
kubectl get networkpolicy -n llama-box-system external-egress-whitelist -o yaml

# Test connectivity
kubectl run test-pod --image=curlimages/curl --rm -it --restart=Never -- curl -s --max-time 10 https://www.google.com
```

#### Problem: Service mesh issues
```bash
# Check Istio status (if installed)
kubectl get pods -n istio-system

# Check service mesh configuration
kubectl get destinationrule -A

# Restart service mesh components if needed
kubectl rollout restart deployment istiod -n istio-system
```

### Autoscaling Issues

#### Problem: VPA not working
```bash
# Check VPA installation
kubectl get crd verticalpodautoscalers.autoscaling.k8s.io

# Check VPA status
kubectl get vpa -A

# Check VPA recommendations
kubectl describe vpa <vpa-name> -n <namespace>

# Apply VPA recommendations manually if needed
kubectl apply -f <vpa-recommendation-file>
```

#### Problem: KEDA scaling not working
```bash
# Check KEDA status
kubectl get pods -n keda

# Check ScaledObject status
kubectl get scaledobject -A

# Check KEDA metrics
kubectl logs -n keda deployment/keda-operator

# Restart KEDA if needed
kubectl rollout restart deployment keda-operator -n keda
```

## Emergency Procedures

### Critical Service Down

1. **Assess the situation**
```bash
# Check which services are affected
./scripts/ops/enhanced/circuit_breaker.sh list

# Check pod status
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
```

2. **Implement immediate fixes**
```bash
# Restart affected services
kubectl rollout restart deployment <service-name> -n <namespace>

# Check circuit breaker status
./scripts/ops/enhanced/circuit_breaker.sh status <service-name>

# Manually override circuit breaker if needed
./scripts/ops/enhanced/circuit_breaker.sh close <service-name>
```

3. **Investigate root cause**
```bash
# Check service logs
kubectl logs -f deployment/<service-name> -n <namespace>

# Check resource usage
kubectl top pods -A

# Check events
kubectl get events -A --sort-by=.metadata.creationTimestamp
```

### Configuration Drift

1. **Detect drift**
```bash
# Validate configuration
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# Check for hardcoded values
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml --check
```

2. **Reconcile configuration**
```bash
# Apply baseline reconciliation
./scripts/ops/reconcile_cluster_baseline.sh --apply

# Verify fixes
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml
```

### Resource Exhaustion

1. **Identify the issue**
```bash
# Check resource usage
./scripts/ops/enhanced/enhanced_monitoring.sh health

# Check resource quotas
kubectl get resourcequota -A

# Check pod limits
kubectl get limitrange -A
```

2. **Implement fixes**
```bash
# Scale down non-critical services
kubectl scale deployment <non-critical-service> --replicas=0 -n <namespace>

# Adjust resource limits if needed
kubectl patch limitrange <limitrange-name> -n <namespace> --type='json' -p='[{"op": "replace", "path": "/spec/limits/0/default", "value": {"cpu": "4", "memory": "8Gi"}}]'

# Restart resource-intensive pods
kubectl delete pod -l app=<resource-intensive-app> -n <namespace>
```

## Maintenance Procedures

### Regular Maintenance

#### Monthly: Update robustness configurations
```bash
# 1. Review current configurations
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# 2. Update thresholds based on usage patterns
# Edit deploy/k3s/config-global.yaml as needed

# 3. Reconcile changes
./scripts/ops/reconcile_cluster_baseline.sh --apply

# 4. Validate changes
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml
```

#### Quarterly: Review and update monitoring
```bash
# 1. Review Prometheus rules
kubectl get prometheusrule -n monitoring robustness-rules -o yaml

# 2. Update alert thresholds based on historical data
# Edit prometheus rules as needed

# 3. Test alerting
kubectl exec -n monitoring deployment/prometheus-k8s -- /bin/sh -c 'curl -X POST http://localhost:9090/api/v1/admin/tsdb/delete_series?match[]=kube_pod_status_ready'

# 4. Review circuit breaker configurations
./scripts/ops/enhanced/circuit_breaker.sh list
```

### Backup and Recovery

#### Daily: Automated backups (if Velero installed)
```bash
# Check backup status
kubectl get backup -n velero

# Verify backup integrity
velero backup describe <backup-name> --details
```

#### Recovery procedure
```bash
# 1. Identify recovery point
kubectl get backup -n velero

# 2. Restore from backup
velero restore create --from-backup <backup-name>

# 3. Verify restoration
kubectl get pods -A
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml
```

## Performance Tuning

### Resource Optimization

#### CPU Optimization
```bash
# Check CPU usage patterns
kubectl top nodes
kubectl top pods -A

# Adjust VPA settings if installed
kubectl edit vpa <vpa-name> -n <namespace>

# Optimize pod resource requests/limits
kubectl patch deployment <deployment-name> -n <namespace> --type='json' -p='[{"op": "replace", "path": "/spec/template/spec/containers/0/resources", "value": {"requests": {"cpu": "500m", "memory": "1Gi"}, "limits": {"cpu": "2", "memory": "4Gi"}}}]'
```

#### Memory Optimization
```bash
# Check memory usage
kubectl top nodes
kubectl top pods -A

# Adjust memory limits
kubectl patch deployment <deployment-name> -n <namespace> --type='json' -p='[{"op": "replace", "path": "/spec/template/spec/containers/0/resources/limits/memory", "value": "8Gi"}]'

# Check for memory leaks
kubectl logs -f deployment/<deployment-name> -n <namespace> | grep -i "out of memory"
```

### Network Optimization

#### Network Policy Optimization
```bash
# Review network policies
kubectl get networkpolicy -A -o yaml

# Optimize egress rules
kubectl edit networkpolicy external-egress-whitelist -n llama-box-system

# Test network connectivity
kubectl run test-pod --image=curlimages/curl --rm -it --restart=Never -- curl -s --max-time 5 https://www.google.com
```

## Documentation and Reporting

### Incident Reports

When an incident occurs, document:

1. **Incident details**
   - Date/time
   - Affected services
   - Impact assessment

2. **Response actions**
   - Commands executed
   - Changes made
   - Time to resolution

3. **Root cause analysis**
   - What caused the issue
   - Contributing factors
   - Prevention measures

4. **Follow-up actions**
   - Configuration changes needed
   - Monitoring improvements
   - Process updates

### Regular Reports

#### Weekly health report
```bash
# Generate health report
./scripts/ops/enhanced/enhanced_monitoring.sh report > /tmp/weekly_health_report_$(date +%Y%m%d).md

# Review key metrics
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
kubectl get events -A --sort-by=.metadata.creationTimestamp | tail -20
```

#### Monthly robustness assessment
```bash
# 1. Run comprehensive validation
./scripts/ops/enhanced/validate_config_schema.sh deploy/k3s/config-global.yaml

# 2. Check all robustness features
./scripts/ops/enhanced/implement_robustness_improvements.sh validate

# 3. Review monitoring effectiveness
kubectl get prometheusrule -n monitoring robustness-rules

# 4. Assess resource optimization
kubectl get vpa -A (if installed)
```

## Contact Information

### Escalation Matrix

1. **Level 1**: Operations Team
   - Initial response and basic troubleshooting
   - Follow runbook procedures

2. **Level 2**: Senior Operations
   - Complex issues requiring manual intervention
   - Configuration changes and system tuning

3. **Level 3**: Architecture Team
   - System design issues
   - Major architectural changes needed

### Emergency Contacts

- **On-call Operations**: [Contact information]
- **Senior Operations**: [Contact information]
- **Architecture Team**: [Contact information]

## Change Log

- **2026-03-11**: Initial runbook creation
- **2026-03-11**: Added emergency procedures
- **2026-03-11**: Added maintenance procedures
- **2026-03-11**: Added performance tuning guidelines

## Notes

- Always test changes in a development environment first
- Document all manual changes for future reference
- Regularly review and update this runbook based on operational experience
- Coordinate with the development team for application-specific issues