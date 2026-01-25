#!/bin/bash
#
# audit_gdpr.sh - Automated GDPR Compliance Check for Fluxibri Cluster
#
# Checks:
# 1. Data Sovereignty: Verifies no external OpenAI URLs are configured.
# 2. Encryption: Checks if Ingress has TLS configured.
# 3. Isolation: Checks if NetworkPolicies are present.
#

set -e

echo "🔒 Starting Fluxibri GDPR Compliance Audit..."
echo "=============================================="

FAILURES=0

# 1. Check Data Sovereignty (OPENAI_API_BASE_URL)
echo -n "[CHECK] Data Sovereignty (Internal API URLs)... "
EXTERNAL_URLS=$(kubectl get deployments -A -o jsonpath='{range .items[*]}{.metadata.namespace}/{.metadata.name}: {.spec.template.spec.containers[*].env[?(@.name=="OPENAI_API_BASE_URL")].value}{"\n"}{end}' | grep "api.openai.com" || true)

if [ -z "$EXTERNAL_URLS" ]; then
    echo "✅ PASS"
else
    echo "❌ FAIL"
    echo "   CRITICAL: Found external API URLs:"
    echo "$EXTERNAL_URLS"
    FAILURES=$((FAILURES+1))
fi

# 2. Check TLS on Ingress
echo -n "[CHECK] Encryption (TLS on Ingress)... "
# This is a heuristic. We expect all ingresses to have TLS.
# If we find an ingress without a TLS section, it might be an issue.
INGRESS_COUNT=$(kubectl get ingress -A --no-headers 2>/dev/null | wc -l)
TLS_COUNT=$(kubectl get ingress -A -o jsonpath='{.items[*].spec.tls}' 2>/dev/null | grep -o "hosts" | wc -l)

if [ "$INGRESS_COUNT" -eq "$TLS_COUNT" ]; then
     echo "✅ PASS"
else
     echo "⚠️  WARNING"
     echo "   Some Ingress resources might be missing TLS configuration."
fi

# 3. Check Network Policies
echo -n "[CHECK] Network Isolation (NetworkPolicies)... "
POLICIES=$(kubectl get networkpolicies -A --no-headers 2>/dev/null | wc -l)

if [ "$POLICIES" -gt 0 ]; then
    echo "✅ PASS ($POLICIES policies active)"
else
    echo "❌ FAIL"
    echo "   No NetworkPolicies found. Namespace isolation is not enforced."
    FAILURES=$((FAILURES+1))
fi

echo "=============================================="
if [ "$FAILURES" -eq 0 ]; then
    echo "🎉 AUDIT PASSED: System configuration complies with security concept."
    exit 0
else
    echo "uwu AUDIT FAILED: $FAILURES critical issues found."
    exit 1
fi
