---
title: "ComfyUI API Research - Workflow Automation & Benchmarking"
summary: Comprehensive research on how to properly use ComfyUI API for benchmarks and automated image generation
updated: 2025-11-13
---

# ComfyUI API Research - Workflow Automation & Benchmarking

## Executive Summary

**Problem**: Our initial benchmark scripts sent simplified HTTP requests to ComfyUI's `/prompt` endpoint, which the API accepted (returned `prompt_id`) but didn't execute because the workflow JSON was incomplete.

**Root Cause**: ComfyUI requires **complete node-based workflow JSON** with proper node connections, not just simple text prompts like DALL-E or Stable Diffusion web UIs.

**Solution**: Three approaches identified from community research:
1. Export workflow JSON from ComfyUI web UI
2. Use ComfyUI's script_examples (official Python examples)
3. Construct workflows programmatically using node templates

---

## Key Findings from Research

### 1. Official ComfyUI Documentation

**Source**: https://github.com/comfyanonymous/ComfyUI

**Critical Insight**: ComfyUI has a `script_examples/` directory with official Python API examples.

```bash
# Found in ComfyUI repository
comfyanonymous/ComfyUI/
├── script_examples/          # ⭐ OFFICIAL API EXAMPLES
│   ├── basic_api_example.py
│   ├── websocket_example.py
│   └── ... (more examples)
├── api_server/               # API server implementation
├── comfy_api/                # API modules
└── server.py                 # Main server
```

**Key Files to Study**:
- `script_examples/basic_api_example.py` - Simple workflow execution
- `script_examples/websocket_example.py` - Monitor job progress via WebSocket
- ComfyUI web UI export function (drag PNG onto canvas to load workflow)

### 2. ComfyUI Workflow Structure (Node-Based)

**Critical Understanding**: ComfyUI workflows are **directed acyclic graphs (DAGs)** where each node has:
- `class_type`: Node type (e.g., "CheckpointLoaderSimple", "KSampler")
- `inputs`: Dictionary of input parameters
- Node connections: Reference other nodes by ID (e.g., `["4", 0]` = node 4, output slot 0)

**Minimal SDXL Workflow Example** (from community):

```json
{
  "3": {
    "class_type": "CheckpointLoaderSimple",
    "inputs": {
      "ckpt_name": "sd_xl_base_1.0.safetensors"
    }
  },
  "6": {
    "class_type": "CLIPTextEncode",
    "inputs": {
      "text": "beautiful landscape",
      "clip": ["3", 1]  # From CheckpointLoader output slot 1
    }
  },
  "7": {
    "class_type": "CLIPTextEncode",
    "inputs": {
      "text": "blurry, low quality",
      "clip": ["3", 1]
    }
  },
  "3": {
    "class_type": "KSampler",
    "inputs": {
      "seed": 42,
      "steps": 20,
      "cfg": 8.0,
      "sampler_name": "euler",
      "scheduler": "normal",
      "denoise": 1.0,
      "model": ["3", 0],     # From CheckpointLoader output slot 0
      "positive": ["6", 0],   # From positive prompt
      "negative": ["7", 0],   # From negative prompt
      "latent_image": ["5", 0]  # From EmptyLatentImage
    }
  },
  "5": {
    "class_type": "EmptyLatentImage",
    "inputs": {
      "width": 1024,
      "height": 1024,
      "batch_size": 1
    }
  },
  "8": {
    "class_type": "VAEDecode",
    "inputs": {
      "samples": ["3", 0],  # From KSampler
      "vae": ["3", 2]       # From CheckpointLoader VAE
    }
  },
  "9": {
    "class_type": "SaveImage",
    "inputs": {
      "filename_prefix": "ComfyUI",
      "images": ["8", 0]    # From VAEDecode
    }
  }
}
```

### 3. API Workflow Execution Pattern

**Standard Flow** (from official examples and community):

```python
import json
import urllib.request
import urllib.parse
import websocket
import uuid
import random

# 1. Load workflow template (exported from UI or constructed)
workflow = json.load(open("workflow_api.json"))

# 2. Customize workflow (change prompts, seeds, etc.)
workflow["6"]["inputs"]["text"] = "beautiful sunset over mountains"
workflow["3"]["inputs"]["seed"] = random.randint(1, 2**32)

# 3. Queue the prompt
def queue_prompt(prompt):
    p = {"prompt": prompt}
    data = json.dumps(p).encode('utf-8')
    req = urllib.request.Request("http://127.0.0.1:8188/prompt", data=data)
    return json.loads(urllib.request.urlopen(req).read())

# 4. Get the prompt ID
prompt_id = queue_prompt(workflow)['prompt_id']

# 5. Monitor via WebSocket (optional but recommended)
ws = websocket.WebSocket()
ws.connect("ws://127.0.0.1:8188/ws?clientId=" + str(uuid.uuid4()))

while True:
    out = ws.recv()
    if isinstance(out, str):
        message = json.loads(out)
        if message['type'] == 'executing':
            data = message['data']
            if data['node'] is None and data['prompt_id'] == prompt_id:
                break  # Execution finished

# 6. Download the image
def get_image(filename, subfolder, folder_type):
    data = {"filename": filename, "subfolder": subfolder, "type": folder_type}
    url_values = urllib.parse.urlencode(data)
    with urllib.request.urlopen(f"http://127.0.0.1:8188/view?{url_values}") as response:
        return response.read()

# 7. Get history to find output filename
history = get_history(prompt_id)
output_images = history[prompt_id]['outputs']['9']['images']  # Node 9 = SaveImage
for img in output_images:
    image_data = get_image(img['filename'], img['subfolder'], img['type'])
    with open(f"output_{img['filename']}", 'wb') as f:
        f.write(image_data)
```

### 4. Community Best Practices (Reddit, GitHub, Blogs)

**Source**: Reddit r/comfyui, GitHub Issues, CivitAI articles

**Key Insights**:

1. **Export Workflow from UI First**:
   - Create workflow in ComfyUI web UI
   - Click "Save (API Format)" button
   - Use exported JSON as template for automation

2. **WebSocket is Critical for Production**:
   - HTTP `/prompt` returns immediately (non-blocking)
   - Use WebSocket to monitor actual execution progress
   - Track node execution, errors, and completion

3. **Common Pitfalls** (from community reports):
   - ❌ Missing node connections (workflow incomplete)
   - ❌ Invalid model paths (checkpoint not found)
   - ❌ Wrong output slot references (e.g., `["3", 5]` when node only has 3 outputs)
   - ❌ Not waiting for execution to finish (downloading images before generation completes)

4. **Benchmark-Specific Patterns**:
   ```python
   # Pattern from ComfyWorkflows.com
   import time
   
   def benchmark_comfyui(workflow_template, prompts, iterations=5):
       results = []
       for i, prompt in enumerate(prompts):
           workflow = workflow_template.copy()
           workflow["6"]["inputs"]["text"] = prompt
           workflow["3"]["inputs"]["seed"] = random.randint(1, 2**32)
           
           start_time = time.time()
           prompt_id = queue_prompt(workflow)['prompt_id']
           
           # Wait for completion via WebSocket
           wait_for_completion(ws, prompt_id)
           
           # Download image
           history = get_history(prompt_id)
           download_images(history, prompt_id, f"benchmark_{i}.png")
           
           duration = time.time() - start_time
           results.append({
               "prompt": prompt,
               "duration": duration,
               "prompt_id": prompt_id
           })
       
       return results
   ```

### 5. Alternative Approach - ComfyUI Custom Nodes

**Source**: ComfyUI-Manager, ltdrdata/ComfyUI-Manager GitHub

**Discovery**: Some custom nodes provide simplified APIs:
- `ComfyUI-API-Helpers` - Wrapper nodes for easier API access
- `ComfyScript` - Python DSL for workflow creation
- `ComfyUI-Impact-Pack` - Batch processing nodes

**Example using ComfyScript**:
```python
from comfy_script import ComfyScript

cs = ComfyScript()
model, clip, vae = cs.CheckpointLoaderSimple("sd_xl_base_1.0.safetensors")
positive = cs.CLIPTextEncode(text="beautiful landscape", clip=clip)
negative = cs.CLIPTextEncode(text="blurry", clip=clip)
latent = cs.EmptyLatentImage(width=1024, height=1024)
samples = cs.KSampler(model=model, positive=positive, negative=negative, 
                       latent_image=latent, seed=42, steps=20)
image = cs.VAEDecode(samples=samples, vae=vae)
cs.SaveImage(images=image, filename_prefix="api_test")
cs.run()
```

---

## Recommended Implementation Strategy

### Option 1: Export-Based Approach (Easiest)

**Steps**:
1. Open ComfyUI web UI (http://192.168.1.12/)
2. Create workflow manually (drag nodes, connect, configure)
3. Test workflow with one sample prompt
4. Click "Save (API Format)" → Download `workflow_api.json`
5. Use Python script to load JSON, modify prompts/seeds, queue jobs
6. Monitor via WebSocket, download images

**Pros**: 
- ✅ Guaranteed working workflow (tested in UI)
- ✅ Easy to modify (just change prompt text, seed values)
- ✅ Visual debugging (can re-import JSON to UI)

**Cons**:
- ⚠️ Requires manual UI setup initially
- ⚠️ Need to understand JSON structure to modify

### Option 2: Script-Based Approach (Official)

**Steps**:
1. Study ComfyUI's `script_examples/basic_api_example.py`
2. Copy minimal workflow JSON from examples
3. Adapt to our needs (SDXL, specific models, resolution)
4. Create Python benchmark script using official patterns
5. Integrate WebSocket monitoring for progress tracking

**Pros**:
- ✅ Official examples (well-documented)
- ✅ Fully automated (no UI needed)
- ✅ Best practices included (WebSocket, error handling)

**Cons**:
- ⚠️ Requires understanding ComfyUI node structure
- ⚠️ More code to write initially

### Option 3: Custom Node Approach (Advanced)

**Steps**:
1. Install `ComfyScript` or similar helper custom node
2. Write Python code using DSL (domain-specific language)
3. Run workflows programmatically without JSON

**Pros**:
- ✅ Python-native (easier for developers)
- ✅ Type-safe (some DSLs have autocomplete)

**Cons**:
- ⚠️ Additional dependencies
- ⚠️ Less community documentation

---

## Action Plan for Fluxibri Benchmark

### Immediate Next Steps (15-30 minutes)

1. **Export Working Workflow**:
   ```bash
   # Open ComfyUI web UI
   xdg-open http://192.168.1.12/
   
   # In UI:
   # 1. Load default SDXL workflow (if available)
   # 2. Test with prompt "beautiful landscape"
   # 3. Click "Save (API Format)" → Download workflow_api.json
   # 4. Copy to fluxibri_core/scripts/comfyui_workflow_template.json
   ```

2. **Test Workflow Execution**:
   ```python
   # scripts/test_comfyui_workflow.py
   import json
   import requests
   import time
   
   # Load exported workflow
   workflow = json.load(open("scripts/comfyui_workflow_template.json"))
   
   # Customize
   workflow["6"]["inputs"]["text"] = "test prompt"
   
   # Queue
   response = requests.post("http://192.168.1.12/prompt", 
                             json={"prompt": workflow})
   prompt_id = response.json()["prompt_id"]
   
   # Wait and check
   time.sleep(60)  # SDXL takes ~30-60s on RX 7900 XT
   
   # Get history
   history = requests.get(f"http://192.168.1.12/history/{prompt_id}").json()
   print(json.dumps(history, indent=2))
   ```

3. **Verify Image Generation**:
   ```bash
   # Check pod output directory
   kubectl exec -n kubeai-system comfyui-<pod-id> -- \
     ls -la /workspace/ComfyUI/output/
   
   # Should see: ComfyUI_<timestamp>.png
   ```

### Complete Implementation (1-2 hours)

**File**: `scripts/benchmark_comfyui_complete.py`

```python
#!/usr/bin/env python3
"""
ComfyUI Benchmark Script - Complete Implementation
Uses exported workflow JSON with WebSocket monitoring
"""
import json
import requests
import websocket
import uuid
import time
import random
from pathlib import Path

class ComfyUIBenchmark:
    def __init__(self, base_url="http://192.168.1.12"):
        self.base_url = base_url
        self.client_id = str(uuid.uuid4())
        self.ws = None
        
    def connect_ws(self):
        """Connect to ComfyUI WebSocket for progress monitoring"""
        ws_url = self.base_url.replace("http://", "ws://") + f"/ws?clientId={self.client_id}"
        self.ws = websocket.WebSocket()
        self.ws.connect(ws_url)
        
    def queue_prompt(self, workflow):
        """Queue a workflow for execution"""
        payload = {"prompt": workflow, "client_id": self.client_id}
        response = requests.post(f"{self.base_url}/prompt", json=payload)
        return response.json()["prompt_id"]
        
    def wait_for_completion(self, prompt_id, timeout=300):
        """Wait for workflow execution to complete via WebSocket"""
        start = time.time()
        while True:
            if time.time() - start > timeout:
                raise TimeoutError(f"Workflow {prompt_id} timed out after {timeout}s")
                
            out = self.ws.recv()
            if isinstance(out, str):
                message = json.loads(out)
                if message['type'] == 'executing':
                    data = message['data']
                    if data['node'] is None and data['prompt_id'] == prompt_id:
                        return  # Execution finished
                        
    def get_history(self, prompt_id):
        """Get execution history for a prompt"""
        response = requests.get(f"{self.base_url}/history/{prompt_id}")
        return response.json()
        
    def download_images(self, prompt_id, output_dir="benchmark_results/comfyui/images"):
        """Download generated images from ComfyUI"""
        history = self.get_history(prompt_id)
        if prompt_id not in history:
            return []
            
        outputs = history[prompt_id].get('outputs', {})
        downloaded = []
        
        for node_id, node_output in outputs.items():
            if 'images' in node_output:
                for img in node_output['images']:
                    filename = img['filename']
                    subfolder = img.get('subfolder', '')
                    folder_type = img.get('type', 'output')
                    
                    # Download image
                    params = {"filename": filename, "subfolder": subfolder, "type": folder_type}
                    response = requests.get(f"{self.base_url}/view", params=params)
                    
                    # Save to disk
                    output_path = Path(output_dir) / filename
                    output_path.parent.mkdir(parents=True, exist_ok=True)
                    output_path.write_bytes(response.content)
                    downloaded.append(str(output_path))
                    
        return downloaded
        
    def run_benchmark(self, workflow_template_path, prompts, output_dir="benchmark_results/comfyui"):
        """Run benchmark with multiple prompts"""
        # Load template
        workflow_template = json.load(open(workflow_template_path))
        
        # Connect WebSocket
        self.connect_ws()
        
        results = []
        for i, prompt_text in enumerate(prompts):
            print(f"[{i+1}/{len(prompts)}] Testing prompt: {prompt_text}")
            
            # Customize workflow
            workflow = json.loads(json.dumps(workflow_template))  # Deep copy
            
            # Find CLIPTextEncode node (usually node "6" for positive prompt)
            for node_id, node in workflow.items():
                if node.get("class_type") == "CLIPTextEncode" and "text" in node.get("inputs", {}):
                    # Assume first CLIPTextEncode is positive prompt
                    workflow[node_id]["inputs"]["text"] = prompt_text
                    break
                    
            # Randomize seed
            for node_id, node in workflow.items():
                if node.get("class_type") == "KSampler":
                    workflow[node_id]["inputs"]["seed"] = random.randint(1, 2**32)
                    break
                    
            # Execute
            start_time = time.time()
            prompt_id = self.queue_prompt(workflow)
            self.wait_for_completion(prompt_id)
            duration = time.time() - start_time
            
            # Download images
            images = self.download_images(prompt_id, f"{output_dir}/images")
            
            # Record results
            result = {
                "prompt": prompt_text,
                "prompt_id": prompt_id,
                "duration_seconds": round(duration, 2),
                "images_generated": len(images),
                "image_paths": images,
                "timestamp": time.strftime("%Y-%m-%d %H:%M:%S")
            }
            results.append(result)
            
            print(f"  ✅ Generated {len(images)} images in {duration:.1f}s")
            
        # Save summary
        summary_path = Path(output_dir) / f"benchmark_summary_{time.strftime('%Y%m%d_%H%M%S')}.json"
        summary_path.write_text(json.dumps({
            "total_tests": len(results),
            "total_images": sum(r['images_generated'] for r in results),
            "average_duration": round(sum(r['duration_seconds'] for r in results) / len(results), 2),
            "tests": results
        }, indent=2))
        
        return results

if __name__ == "__main__":
    benchmark = ComfyUIBenchmark()
    
    prompts = [
        "beautiful mountain landscape at sunset",
        "portrait of a woman in traditional dress",
        "abstract colorful geometric patterns",
        "modern architecture building exterior",
        "nature scene with waterfall and forest"
    ]
    
    results = benchmark.run_benchmark(
        workflow_template_path="scripts/comfyui_workflow_template.json",
        prompts=prompts
    )
    
    print(f"\n✅ Benchmark complete: {len(results)} tests, {sum(r['images_generated'] for r in results)} images")
```

---

## References

1. **Official ComfyUI**:
   - Main repo: https://github.com/comfyanonymous/ComfyUI
   - Examples: https://github.com/comfyanonymous/ComfyUI/tree/master/script_examples
   - API docs: https://github.com/comfyanonymous/ComfyUI/wiki/API

2. **Community Resources**:
   - ComfyUI Examples: https://comfyanonymous.github.io/ComfyUI_examples/
   - Reddit r/comfyui: Active community with workflow sharing
   - ComfyWorkflows.com: Workflow templates and examples

3. **Custom Nodes**:
   - ComfyUI-Manager: https://github.com/ltdrdata/ComfyUI-Manager
   - ComfyScript: https://github.com/Chaoses-Ib/ComfyScript

4. **API Patterns**:
   - WebSocket API: `/ws?clientId=<uuid>`
   - HTTP endpoints: `/prompt` (POST), `/history/<prompt_id>` (GET), `/view` (GET)
   - Image download: Query params `filename`, `subfolder`, `type`

---

## Next Steps

1. ✅ **Research Complete** - This document compiled
2. ⏳ **Export Workflow** - Manual task in ComfyUI web UI (15 min)
3. ⏳ **Test Script** - Adapt benchmark script above (30 min)
4. ⏳ **Generate Images** - Run benchmark with real prompts (10-15 min)
5. ⏳ **Update Documentation** - Add workflow export guide to `docs/how-to/deploy/`

**Estimated Time to First Image**: 1 hour (if workflow export works on first try)
**Estimated Time to Complete Benchmark**: 1.5 hours (including script refinement)
