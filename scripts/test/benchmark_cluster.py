#!/usr/bin/env python3
import subprocess
import json
import time
import sys
import os
from datetime import datetime

# --- Configuration (SOTA 2026 - ClusterIP Stabilized) ---
CONFIG = {
    "endpoints": {
        "Eco (0.5B)": "http://10.43.74.49:8080",
        "Performance (7B-VL)": "http://10.43.167.82:8080",
        "Distributed (32B)": "http://10.43.193.157:8080"
    },
    "prom_url": "http://10.43.248.4:9090",
    "prompt": "Explain the architecture of a distributed Kubernetes cluster for AI inference.",
    "iterations": 1,
    "fio_size": "64M",
    "fio_runtime": 5
}

def run_local(cmd):
    try:
        res = subprocess.run(cmd, shell=True, check=True, capture_output=True, text=True)
        return res.stdout.strip()
    except Exception as e:
        return f"Error: {str(e)}"

def exec_on_node(pod_name, cmd, timeout=30):
    full_cmd = f'kubectl exec -n kube-system {pod_name} -- chroot /host /bin/sh -c "{cmd}"'
    try:
        res = subprocess.run(full_cmd, shell=True, check=True, capture_output=True, text=True, timeout=timeout)
        return res.stdout.strip()
    except Exception as e:
        return f"Error: {str(e)}"

def get_prom_metric(query):
    # Query Prometheus via curl on the first pod
    pods = get_baseline_pods()
    if not pods: return "0"
    encoded_query = query.replace(' ', '%20').replace('"', '%22')
    cmd = f"curl -s '{CONFIG['prom_url']}/api/v1/query?query={encoded_query}'"
    res = exec_on_node(pods[0]['pod'], cmd)
    try:
        data = json.loads(res)
        if data['status'] == 'success' and data['data']['result']:
            return data['data']['result'][0]['value'][1]
    except: pass
    return "0"

def get_baseline_pods():
    raw = run_local("kubectl get pods -n kube-system -l app=node-baseline -o json")
    if "Error" in raw: return []
    try:
        data = json.loads(raw)
        return [{"pod": p['metadata']['name'], "node": p['spec']['nodeName'], "ip": p['status']['podIP']} for p in data['items']]
    except: return []

class BenchmarkSuite:
    def __init__(self):
        self.results = {
            "metadata": {
                "timestamp": datetime.now().isoformat(),
                "duration_sec": 0
            },
            "nodes": {},
            "network": {},
            "inference": {}
        }
        self.pods = get_baseline_pods()

    def phase_hardware(self):
        print("\n[Phase 1: Hardware Stress & Baseline]")
        for node in self.pods:
            nname = node['node']
            pod = node['pod']
            print(f"  -> Profiling {nname}...")
            
            # CPU
            cpu_res = exec_on_node(pod, "sysbench cpu --cpu-max-prime=20000 run --threads=4")
            eps = "N/A"
            for line in cpu_res.split('\n'):
                if "events per second:" in line: eps = line.split(':')[-1].strip()
            
            # RAM
            mem_res = exec_on_node(pod, "sysbench memory run")
            bw = "N/A"
            for line in mem_res.split('\n'):
                if "transferred (" in line: bw = line.split('(')[-1].split(')')[0].strip()

            # Disk
            fio_cmd = f"fio --name=bench --ioengine=libaio --direct=1 --rw=randrw --bs=4k --size={CONFIG['fio_size']} --numjobs=1 --runtime={CONFIG['fio_runtime']} --group_reporting --output-format=json"
            fio_res = exec_on_node(pod, fio_cmd)
            disk_stats = {"read_iops": 0, "write_iops": 0}
            try:
                fdata = json.loads(fio_res)
                disk_stats["read_iops"] = round(fdata['jobs'][0]['read']['iops'], 1)
                disk_stats["write_iops"] = round(fdata['jobs'][0]['write']['iops'], 1)
            except: pass

            # Diagnostics
            temp = exec_on_node(pod, "cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null")
            temp_c = f"{int(temp)/1000:.1f}" if temp and temp.isdigit() else "N/A"
            
            self.results["nodes"][nname] = {
                "cpu_eps": eps,
                "ram_bw": bw,
                "disk": disk_stats,
                "thermal": temp_c
            }

    def phase_network(self):
        print("\n[Phase 2: Network Mesh Analysis]")
        for i in range(len(self.pods)):
            src = self.pods[i]
            dst = self.pods[(i + 1) % len(self.pods)]
            print(f"  -> {src['node']} -> {dst['node']}...")
            exec_on_node(dst['pod'], "iperf3 -s -1 --daemon")
            time.sleep(1)
            iperf_res = exec_on_node(src['pod'], f"iperf3 -c {dst['ip']} -t 3 -J")
            bw_mbps = 0
            try:
                idata = json.loads(iperf_res)
                bw_mbps = idata['end']['sum_sent']['bits_per_second'] / 1e6
            except: pass
            self.results["network"][f"{src['node']}->{dst['node']}"] = round(bw_mbps, 2)

    def phase_inference(self):
        print("\n[Phase 3: Deep Inference Performance]")
        test_pod = self.pods[0]['pod']
        for name, url in CONFIG['endpoints'].items():
            print(f"  -> Testing {name}...")
            payload = json.dumps({"messages": [{"role": "user", "content": CONFIG['prompt']}], "max_tokens": 32, "stream": False})
            escaped_payload = payload.replace('"', '\\"')
            curl_cmd = f"curl -s -o /dev/null -w '%{{time_starttransfer}} %{{time_total}} %{{http_code}}' -X POST {url}/v1/chat/completions -H 'Content-Type: application/json' -d '{escaped_payload}'"
            
            e_query = 'sum(kepler_container_joules_total{namespace="llama-box-system"})'
            e_start = float(get_prom_metric(e_query))
            res = exec_on_node(test_pod, curl_cmd)
            time.sleep(1) # Wait for Kepler to scrape
            e_end = float(get_prom_metric(e_query))
            
            metrics = {"ttft": "N/A", "tps": "N/A", "energy_j": round(e_end - e_start, 2) if e_end > e_start else 0}
            try:
                parts = res.split()
                if len(parts) == 3 and parts[2] == "200":
                    ttft = float(parts[0])
                    total = float(parts[1])
                    tps = 32 / (total - ttft) if (total - ttft) > 0 else 0
                    metrics.update({"ttft": f"{ttft:.3f}s", "tps": f"{tps:.2f}"})
            except: pass
            self.results["inference"][name] = metrics

    def run(self):
        start = time.time()
        self.phase_hardware()
        self.phase_network()
        self.phase_inference()
        self.results["metadata"]["duration_sec"] = round(time.time() - start, 2)
        with open("cluster_benchmark_results.json", "w") as f:
            json.dump(self.results, f, indent=2)
        print("\n\nBENCHMARK COMPLETE - JSON SAVED")

if __name__ == "__main__":
    suite = BenchmarkSuite()
    suite.run()
