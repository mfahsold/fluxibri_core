#!/usr/bin/env python3
"""
Grafana Dashboard Sync - Kubernetes CronJob
Imports Fluxibri dashboards from ConfigMaps into Grafana via REST API
"""

import json
import os
import subprocess
import time
import sys
from typing import Optional

# Configuration from environment
GRAFANA_URL = os.getenv("GRAFANA_SERVICE", "http://monitoring-grafana.monitoring.svc.cluster.local:80")
GRAFANA_PASS = os.getenv("GRAFANA_ADMIN_PASSWORD", "")
NAMESPACE = os.getenv("NAMESPACE", "monitoring")

# Dashboard ConfigMaps to sync
DASHBOARDS = [
    ("node-resources-dashboard", "node-resources-dashboard.json"),
    ("orchestrator-health-dashboard", "orchestrator-health-dashboard.json"),
    ("retriever-performance-dashboard", "retriever-performance-dashboard.json"),
    ("redis-backend-dashboard", "redis-backend-dashboard.json"),
    ("pod-monitoring-dashboard", "pod-monitoring-dashboard.json"),
    ("inference-benchmarks-dashboard", "inference-benchmarks-dashboard.json"),
    ("fluxibri-grafana-dashboard", "fluxibri-kubeai-overview-dashboard.json"),
]


def wait_for_grafana(timeout: int = 120) -> bool:
    """Wait for Grafana to be ready"""
    print(f"🔄 Waiting for Grafana at {GRAFANA_URL}...")
    start = time.time()
    
    while (time.time() - start) < timeout:
        try:
            result = subprocess.run(
                ["curl", "-sf", f"{GRAFANA_URL}/api/health"],
                capture_output=True,
                timeout=5
            )
            if result.returncode == 0:
                print(f"✅ Grafana is ready!")
                return True
        except Exception as e:
            pass
        
        print(f"⏳ Grafana not ready yet, waiting 5s... ({int(time.time() - start)}s elapsed)")
        time.sleep(5)
    
    print(f"❌ Timeout waiting for Grafana after {timeout}s")
    return False


def get_configmap_data(configmap_name: str, key: str) -> Optional[dict]:
    """Read dashboard JSON from ConfigMap"""
    try:
        result = subprocess.run(
            [
                "kubectl", "get", "configmap", configmap_name,
                "-n", NAMESPACE,
                "-o", f"jsonpath={{.data['{key}']}}"
            ],
            capture_output=True,
            text=True,
            timeout=10
        )
        
        if result.returncode != 0:
            print(f"❌ Failed to read ConfigMap {configmap_name}: {result.stderr}")
            return None
        
        if not result.stdout.strip():
            print(f"❌ Empty data in ConfigMap {configmap_name} key {key}")
            return None
        
        return json.loads(result.stdout)
    
    except subprocess.TimeoutExpired:
        print(f"❌ Timeout reading ConfigMap {configmap_name}")
        return None
    except json.JSONDecodeError as e:
        print(f"❌ Invalid JSON in ConfigMap {configmap_name}: {e}")
        return None
    except Exception as e:
        print(f"❌ Error reading ConfigMap {configmap_name}: {e}")
        return None


def import_dashboard(dashboard_json: dict, title: str) -> bool:
    """Import dashboard via Grafana API"""
    try:
        # Create import payload
        payload = {
            "dashboard": dashboard_json,
            "folderId": 0,  # General folder
            "overwrite": True
        }
        
        # POST to Grafana
        result = subprocess.run(
            [
                "curl", "-sf", "-X", "POST",
                "-H", "Content-Type: application/json",
                "-u", f"admin:{GRAFANA_PASS}",
                "-d", json.dumps(payload),
                f"{GRAFANA_URL}/api/dashboards/db"
            ],
            capture_output=True,
            text=True,
            timeout=30
        )
        
        if result.returncode != 0:
            print(f"❌ HTTP request failed for {title}: {result.stderr}")
            return False
        
        # Parse response
        try:
            response = json.loads(result.stdout)
            if "id" in response:
                print(f"✅ Imported: {title} (ID: {response['id']})")
                return True
            else:
                error_msg = response.get("message") or response.get("error") or "Unknown error"
                print(f"❌ Failed to import {title}: {error_msg}")
                return False
        except json.JSONDecodeError:
            print(f"❌ Invalid API response for {title}: {result.stdout[:200]}")
            return False
    
    except subprocess.TimeoutExpired:
        print(f"❌ Timeout importing {title}")
        return False
    except Exception as e:
        print(f"❌ Error importing {title}: {e}")
        return False


def main():
    """Main sync logic"""
    print("=" * 60)
    print("Grafana Dashboard Sync - Starting")
    print("=" * 60)
    
    # Validate config
    if not GRAFANA_PASS:
        print("❌ GRAFANA_ADMIN_PASSWORD not set!")
        sys.exit(1)
    
    # Wait for Grafana
    if not wait_for_grafana():
        sys.exit(1)
    
    print(f"\n📊 Syncing {len(DASHBOARDS)} dashboards...")
    print("-" * 60)
    
    imported = 0
    failed = 0
    
    for configmap_name, key in DASHBOARDS:
        print(f"\n📄 Processing: {configmap_name} ({key})")
        
        # Read dashboard
        dashboard_json = get_configmap_data(configmap_name, key)
        if not dashboard_json:
            failed += 1
            continue
        
        # Import to Grafana
        title = dashboard_json.get("title", configmap_name)
        if import_dashboard(dashboard_json, title):
            imported += 1
        else:
            failed += 1
    
    # Summary
    print("\n" + "=" * 60)
    print("📈 Dashboard Sync Summary:")
    print(f"   ✅ Imported: {imported}/{len(DASHBOARDS)}")
    print(f"   ❌ Failed:   {failed}/{len(DASHBOARDS)}")
    print("=" * 60)
    
    # Exit code
    if failed > 0:
        print(f"\n⚠️  {failed} dashboard(s) failed to sync")
        sys.exit(1)
    else:
        print("\n🎉 All dashboards synced successfully!")
        sys.exit(0)


if __name__ == "__main__":
    main()
