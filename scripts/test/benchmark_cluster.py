#!/usr/bin/env python3
import subprocess
import json
import time
import sys
import os
import argparse
from datetime import datetime

def get_service_ip(name, namespace="llama-box-system"):
    cmd = f"kubectl get svc -n {namespace} {name} -o jsonpath='{{.spec.clusterIP}}'"
    try:
        res = subprocess.check_output(cmd, shell=True, text=True).strip()
        return res
    except:
        return None

# --- Configuration (SOTA 2026 - Dynamic Discovery) ---
def get_config():
    return {
        "endpoints": {
            "Eco (0.5B)": f"http://{get_service_ip('llama-box-api-eco')}:8080",
            "Performance (2B-VL)": f"http://{get_service_ip('llama-box-api-performance')}:8080",
            "Distributed (32B)": f"http://{get_service_ip('llama-box-api-distributed')}:8080"
        },
        "prom_url": f"http://{get_service_ip('monitoring-kube-prometheus-prometheus', 'monitoring')}:9090",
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
    # Escape single quotes for sh -c
    escaped_cmd = cmd.replace("'", "'\\''")
    full_cmd = f"kubectl exec -n kube-system {pod_name} -- chroot /host /bin/sh -c '{escaped_cmd}'"
    try:
        res = subprocess.run(full_cmd, shell=True, check=True, capture_output=True, text=True, timeout=timeout)
        return res.stdout.strip()
    except Exception as e:
        if isinstance(e, subprocess.TimeoutExpired):
            return f"Error: Timeout after {timeout}s"
        return f"Error: {str(e)}"

def exec_in_inference_pod(cmd, timeout=300):
    # Use the Eco pod as a benchmark client since it has curl and cluster access
    # Specify container to avoid "Defaulted container" warning noise
    full_cmd = f"kubectl exec -n llama-box-system deployment/llama-box-eco -c llama-server -- {cmd}"
    try:
        res = subprocess.run(full_cmd, shell=True, check=True, capture_output=True, text=True, timeout=timeout)
        # Clean up any potential kubectl noise (redundant but safe)
        output = res.stdout.strip()
        if "Defaulted container" in output:
             output = "\n".join([line for line in output.split("\n") if "Defaulted container" not in line])
        return output.strip()
    except Exception as e:
        if isinstance(e, subprocess.TimeoutExpired):
            return f"Error: Timeout after {timeout}s"
        return f"Error: {str(e)}"

def get_prom_metric(query, config):
    # Query Prometheus via curl on the first pod
    encoded_query = query.replace(' ', '%20').replace('"', '%22').replace('{', '%7B').replace('}', '%7D').replace('=', '%3D')
    cmd = f"curl -s '{config['prom_url']}/api/v1/query?query={encoded_query}'"
    res = exec_in_inference_pod(cmd)
    try:
        data = json.loads(res)
        if data['status'] == 'success' and data['data']['result']:
            return data['data']['result'][0]['value'][1]
    except Exception as e:
        # print(f"DEBUG: get_prom_metric error: {e}, res: {res}")
        pass
    return "0"

def get_baseline_pods():
    raw = run_local("kubectl get pods -n kube-system -l app=node-baseline -o json")
    if "Error" in raw: return []
    try:
        data = json.loads(raw)
        return [{"pod": p['metadata']['name'], "node": p['spec']['nodeName'], "ip": p['status']['podIP']} for p in data['items']]
    except: return []

class BenchmarkSuite:
    def __init__(self, output_md=None):
        self.output_md = output_md
        self.config = get_config()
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
            fio_cmd = f"fio --name=bench --ioengine=libaio --direct=1 --rw=randrw --bs=4k --size={self.config['fio_size']} --numjobs=1 --runtime={self.config['fio_runtime']} --group_reporting --output-format=json"
            fio_res = exec_on_node(pod, fio_cmd)
            disk_stats = {"read_iops": 0, "write_iops": 0}
            try:
                fdata = json.loads(fio_res)
                disk_stats["read_iops"] = round(fdata['jobs'][0]['read']['iops'], 1)
                disk_stats["write_iops"] = round(fdata['jobs'][0]['write']['iops'], 1)
            except: pass

            # Storage Type Detection
            lsblk_res = exec_on_node(pod, "lsblk -d -o NAME,MODEL,TRAN,TYPE -n")
            storage_type = "Unknown"
            if "mmcblk" in lsblk_res:
                if "usb" in lsblk_res.lower() or "nvme" in lsblk_res.lower() or "sata" in lsblk_res.lower():
                    storage_type = "Hybrid (SD+SSD/HDD)"
                else:
                    storage_type = "SD Card ONLY"
            elif "nvme" in lsblk_res.lower(): storage_type = "NVMe SSD"
            elif "sata" in lsblk_res.lower(): storage_type = "SATA SSD/HDD"
            elif "usb" in lsblk_res.lower(): storage_type = "USB SSD/HDD"

            # Diagnostics
            temp = exec_on_node(pod, "cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null")
            temp_c = f"{int(temp)/1000:.1f}" if temp and temp.isdigit() else "N/A"
            
            self.results["nodes"][nname] = {
                "cpu_eps": eps,
                "ram_bw": bw,
                "disk": disk_stats,
                "storage": storage_type,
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
        for name, url in self.config['endpoints'].items():
            print(f"  -> Testing {name}...")
            payload_dict = {"messages": [{"role": "user", "content": self.config['prompt']}], "max_tokens": 64, "stream": False}
            payload = json.dumps(payload_dict)
            
            # Request timing and response body
            # Using single quotes for the outer sh -c in exec_on_node, so inner payload with double quotes is safe
            curl_cmd = f"curl -s -w '\\n%{{time_starttransfer}} %{{time_total}} %{{http_code}}' -X POST {url}/v1/chat/completions -H 'Content-Type: application/json' -d '{payload}'"
            
            e_query = 'sum(kepler_container_joules_total{container_namespace="llama-box-system"})'
            e_start = float(get_prom_metric(e_query, self.config))
            
            print(f"     [DEBUG] e_start: {e_start}")
            # Distributed reasoning (32B) might take up to 5 minutes to respond the first time
            curr_timeout = 300 if "Distributed" in name else 120
            res_raw = exec_in_inference_pod(curl_cmd, timeout=curr_timeout)
            print(f"     [DEBUG] Request finished. Raw output length: {len(res_raw)}")
            if len(res_raw) > 0:
                 print(f"     [DEBUG] Response tail: ...{res_raw[-50:].strip()}")
            print(f"     [DEBUG] Waiting for energy scrape...")
            time.sleep(15) # Wait for Kepler/Prometheus to scrape 
            e_end = float(get_prom_metric(e_query, self.config))
            print(f"     [DEBUG] e_end: {e_end}")
            
            energy_diff = round(e_end - e_start, 2)
            metrics = {"ttft": "N/A", "tps": "N/A", "energy_j": energy_diff if energy_diff > 0 else 0}
            try:
                # Split body from the -w output (last line)
                lines = res_raw.strip().split('\n')
                stats_line = ""
                body_json = ""
                for i in range(len(lines)-1, -1, -1):
                    parts = lines[i].split()
                    if len(parts) == 3 and parts[2].isdigit():
                        stats_line = lines[i]
                        body_json = "\n".join(lines[:i])
                        break
                
                if stats_line:
                    parts = stats_line.split()
                    status_code = parts[2]
                    if status_code == "200":
                        # Parse body for real token count and timings
                        data = json.loads(body_json)
                        
                        # prefer llama-box timings if available
                        if 'timings' in data:
                            t = data['timings']
                            ttft = t.get('prompt_ms', 0) / 1000.0
                            tps = t.get('predicted_per_second', 0)
                            if tps == 0 and t.get('predicted_ms', 0) > 0:
                                tps = t.get('predicted_n', 0) / (t.get('predicted_ms', 0) / 1000.0)
                        else:
                            # Fallback to curl timings if timings not in JSON
                            ttft = float(parts[0])
                            total = float(parts[1])
                            tokens = data.get('usage', {}).get('completion_tokens', 64)
                            tps = tokens / (total - ttft) if (total - ttft) > 0 else 0
                            
                        metrics.update({"ttft": f"{ttft:.3f}s", "tps": f"{tps:.2f}"})
                    else:
                        print(f"    [ERROR] {name} returned HTTP {status_code}")
                        # print(f"    [DEBUG] Body: {body_json}")
                else:
                    print(f"    [ERROR] Could not find stats line in response for {name}")
                    if "Error:" in res_raw:
                         print(f"    [DEBUG] Execution Error: {res_raw}")
            except Exception as e:
                print(f"    Error parsing {name} response: {e}")
                print(f"    [DEBUG] Raw response: {res_raw}")
                pass
            self.results["inference"][name] = metrics

    def generate_report(self):
        report = []
        report.append("# Fluxibri Cluster Performance & Sustainability Report (Post-Harmonization)")
        report.append(f"**Date:** {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}")
        report.append("\n## 1. Hardware Performance Matrix")
        report.append("| Node Name | Storage Type | CPU (EPS) | RAM (BW) | Disk IOPS (R/W) | Thermal |")
        report.append("| :--- | :--- | :--- | :--- | :--- | :--- |")
        for node, data in self.results["nodes"].items():
            report.append(f"| **{node}** | {data['storage']} | {data['cpu_eps']} | {data['ram_bw']} | {data['disk']['read_iops']} / {data['disk']['write_iops']} | {data['thermal']} °C |")
        
        report.append("\n## 2. Network Mesh Analysis")
        report.append("| Link Path | Bandwidth (Mbps) |")
        report.append("| :--- | :--- |")
        for link, bw in self.results["network"].items():
            report.append(f"| {link} | {bw} |")

        report.append("\n## 3. Inference Benchmarks")
        report.append("| Tier | TTFT | TPS | Energy (J) |")
        report.append("| :--- | :--- | :--- | :--- |")
        for tier, m in self.results["inference"].items():
            report.append(f"| {tier} | {m['ttft']} | {m['tps']} | {m['energy_j']} |")
        
        return "\n".join(report)

    def run(self):
        start = time.time()
        self.phase_hardware()
        self.phase_network()
        self.phase_inference()
        self.results["metadata"]["duration_sec"] = round(time.time() - start, 2)
        
        with open("cluster_benchmark_results.json", "w") as f:
            json.dump(self.results, f, indent=2)
            
        if self.output_md:
            with open(self.output_md, "w") as f:
                f.write(self.generate_report())
        
        print("\n\nBENCHMARK COMPLETE - REPORT SAVED")

if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", help="Path to save markdown report")
    args = parser.parse_args()
    
    suite = BenchmarkSuite(output_md=args.output)
    suite.run()
