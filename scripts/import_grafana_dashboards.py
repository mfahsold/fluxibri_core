#!/usr/bin/env python3
"""Import Grafana Dashboards from Kubernetes ConfigMaps"""
import json
import subprocess
import sys
import base64

GRAFANA_URL = "http://localhost:3000"
GRAFANA_USER = "admin"
NAMESPACE = "monitoring"

DASHBOARDS = [
    ("node-resources-dashboard", "node-resources-dashboard.json"),
    ("orchestrator-health-dashboard", "orchestrator-health-dashboard.json"),
    ("retriever-performance-dashboard", "retriever-performance-dashboard.json"),
    ("redis-backend-dashboard", "redis-backend-dashboard.json"),
    ("pod-monitoring-dashboard", "pod-monitoring-dashboard.json"),
    ("inference-benchmarks-dashboard", "inference-benchmarks-dashboard.json"),
    ("fluxibri-grafana-dashboard", "fluxibri-kubeai-overview-dashboard.json"),
]

def get_grafana_password():
    """Get Grafana admin password from Kubernetes secret"""
    cmd = f"kubectl get secret monitoring-grafana -n {NAMESPACE} -o jsonpath='{{.data.admin-password}}'"
    result = subprocess.run(cmd, shell=True, capture_output=True, text=True)
    if result.returncode != 0:
        print(f"❌ Failed to get Grafana password: {result.stderr}")
        sys.exit(1)
    return base64.b64decode(result.stdout).decode('utf-8')

def get_configmap_data(configmap_name, key):
    """Get dashboard JSON from ConfigMap"""
    cmd = f"kubectl get configmap {configmap_name} -n {NAMESPACE} -o json"
    result = subprocess.run(cmd, shell=True, capture_output=True, text=True)
    if result.returncode != 0:
        return None
    
    try:
        cm = json.loads(result.stdout)
        return cm.get('data', {}).get(key)
    except json.JSONDecodeError:
        return None

def import_dashboard(grafana_pass, dashboard_json):
    """Import dashboard via Grafana API (inside Grafana pod)"""
    # Create import payload
    payload = {
        "dashboard": json.loads(dashboard_json),
        "folderId": 0,
        "overwrite": True
    }
    
    # Save to temp file and curl from inside pod
    import_cmd = f"""kubectl exec -n {NAMESPACE} deployment/monitoring-grafana -c grafana -- sh -c '
cat > /tmp/dashboard.json <<EOF
{json.dumps(payload)}
EOF
curl -X POST -H "Content-Type: application/json" -u "{GRAFANA_USER}:{grafana_pass}" "{GRAFANA_URL}/api/dashboards/db" -d @/tmp/dashboard.json
rm /tmp/dashboard.json
'"""
    
    result = subprocess.run(import_cmd, shell=True, capture_output=True, text=True)
    return result.stdout

def main():
    print("🔧 Importing Fluxibri Dashboards to Grafana...")
    print()
    
    grafana_pass = get_grafana_password()
    
    success_count = 0
    for configmap_name, key in DASHBOARDS:
        print(f"  📊 Importing: {configmap_name}")
        
        dashboard_json = get_configmap_data(configmap_name, key)
        if not dashboard_json:
            print(f"     ❌ ConfigMap not found or empty (key: {key})")
            continue
        
        try:
            result = import_dashboard(grafana_pass, dashboard_json)
            result_json = json.loads(result)
            
            if result_json.get('status') == 'success':
                print(f"     ✅ Imported successfully (ID: {result_json.get('id')})")
                success_count += 1
            else:
                print(f"     ⚠️  Import failed: {result_json.get('message', 'Unknown error')}")
        except Exception as e:
            print(f"     ❌ Exception: {str(e)}")
    
    print()
    print(f"✨ Dashboard Import Complete! ({success_count}/{len(DASHBOARDS)} imported)")
    print("   Access Grafana: http://grafana.fluxibri.lan")
    print("   Navigate to: Dashboards → General")

if __name__ == "__main__":
    main()
