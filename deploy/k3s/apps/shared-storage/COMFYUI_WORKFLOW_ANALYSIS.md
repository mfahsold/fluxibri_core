---
title: "ComfyUI Workflow Loading & Model Validation"
updated: 2026-01-09
---

# ComfyUI Workflow Loading & Model Validation

## Research Findings: Was passiert beim Template-Öffnen

### 1. Frontend: Template Öffnen
Wenn ein User auf "Template öffnen" klickt:
```
User → ComfyUI Web UI → Load Workflow JSON → POST /prompt
```

### 2. Backend: Workflow Submission Flow

#### A. **POST /prompt** Endpoint (`server.py`)
```python
async def post_prompt(request):
    json_data = await request.json()

    if "prompt" in json_data:
        prompt = json_data["prompt"]  # Das ist der Workflow als JSON
        prompt_id = str(json_data.get("prompt_id", uuid.uuid4()))

        # VALIDATION STEP
        valid = await execution.validate_prompt(prompt_id, prompt, partial_execution_targets)

        if valid[0]:
            # Queue for execution
            self.prompt_queue.put((number, prompt_id, prompt, extra_data, outputs_to_execute, sensitive))
            return web.json_response({"prompt_id": prompt_id, "number": number})
        else:
            # VALIDATION FAILED
            return web.json_response({"error": valid[1], "node_errors": valid[3]}, status=400)
```

#### B. **validation.validate_prompt()** (`execution.py`)
```python
async def validate_prompt(prompt_id, prompt, partial_execution_list):
    outputs = set()

    # 1. Check if all nodes have valid class_type
    for node_id in prompt:
        class_type = prompt[node_id]['class_type']
        class_ = nodes.NODE_CLASS_MAPPINGS.get(class_type, None)

        if class_ is None:
            return (False, error, [], {})  # Node type doesn't exist

    # 2. Validate inputs for each output node
    for output_node in outputs:
        valid, reasons = await validate_inputs(prompt_id, prompt, output_node, validated)

        if not valid:
            # HIER WERDEN FEHLENDE MODELLE ERKANNT!
            return (False, error, [], node_errors)

    return (True, None, good_outputs, {})
```

#### C. **validate_inputs()** - Model Validation
```python
async def validate_inputs(prompt_id, prompt, node_id, validated):
    node_data = prompt[node_id]
    class_type = node_data['class_type']
    class_ = nodes.NODE_CLASS_MAPPINGS[class_type]

    # Get input types (including model selections)
    input_data = class_.INPUT_TYPES()

    # Validate each input
    for input_name, input_value in node_data['inputs'].items():
        input_type = input_data[input_name]

        # HIER PASSIERT DIE MODEL-VALIDIERUNG
        # Für Model-Loader-Nodes (z.B. CheckpointLoaderSimple):
        if input_name == "ckpt_name":
            # Check if model file exists
            available_models = folder_paths.get_filename_list("checkpoints")

            if input_value not in available_models:
                # MODEL FEHLT!
                error = {
                    "type": "required",
                    "message": "Required input is missing",
                    "details": f"{input_name}: '{input_value}' not in {available_models}",
                    "extra_info": {}
                }
                return (False, [error])

    return (True, [])
```

### 3. Model File Discovery (`model_manager.py` & `folder_paths.py`)

#### Model-Verzeichnis-Scan:
```python
# folder_paths.py
folder_names_and_paths = {
    "checkpoints": (["/app/models/checkpoints"], [".safetensors", ".ckpt", ".pt"]),
    "loras": (["/app/models/loras"], [".safetensors", ".ckpt"]),
    "vae": (["/app/models/vae"], [".safetensors", ".ckpt", ".pt"]),
    # ...
}

def get_filename_list(folder_type):
    """Returns list of available model files"""
    folders = folder_names_and_paths[folder_type][0]
    extensions = folder_names_and_paths[folder_type][1]

    files = []
    for folder in folders:
        files.extend(scan_directory(folder, extensions))

    return files
```

#### Model File Manager API:
```python
# GET /experiment/models/{folder}
# Returns: [{"name": "model.safetensors", "pathIndex": 0, "modified": 123456, "size": 5000000}]

# Example:
GET /experiment/models/checkpoints
→ Returns all available checkpoint files
```

---

## Workflow: Was passiert beim Template öffnen

```
┌─────────────────────────────────────────────────────────┐
│ 1. User klickt "Template öffnen"                        │
└────────────────────┬────────────────────────────────────┘
                     ↓
┌─────────────────────────────────────────────────────────┐
│ 2. Frontend lädt Workflow JSON                          │
│    Example:                                             │
│    {                                                    │
│      "3": {                                             │
│        "class_type": "CheckpointLoaderSimple",          │
│        "inputs": {                                      │
│          "ckpt_name": "sd_xl_base_1.0.safetensors"      │
│        }                                                │
│      },                                                 │
│      "5": {                                             │
│        "class_type": "LoraLoader",                      │
│        "inputs": {                                      │
│          "lora_name": "awesome_lora_v1.safetensors"     │
│        }                                                │
│      }                                                  │
│    }                                                    │
└────────────────────┬────────────────────────────────────┘
                     ↓
┌─────────────────────────────────────────────────────────┐
│ 3. User klickt "Queue Prompt" (oder Auto-Queue)         │
└────────────────────┬────────────────────────────────────┘
                     ↓
┌─────────────────────────────────────────────────────────┐
│ 4. POST /prompt                                         │
│    Workflow wird an Backend gesendet                    │
└────────────────────┬────────────────────────────────────┘
                     ↓
┌─────────────────────────────────────────────────────────┐
│ 5. validate_prompt()                                    │
│    ├─ Prüft Node-Typen                                  │
│    └─ validate_inputs()                                 │
│       ├─ Node 3: CheckpointLoaderSimple                 │
│       │   ├─ Input: ckpt_name = "sd_xl_base_1.0..."    │
│       │   ├─ Available: folder_paths.get_filename_list  │
│       │   │             ("checkpoints")                 │
│       │   │   → ["/models/checkpoints/*.safetensors"]   │
│       │   └─ Check: "sd_xl_base_1.0.safetensors" in list│
│       │       ❌ FEHLT!                                  │
│       │                                                 │
│       └─ Node 5: LoraLoader                             │
│           ├─ Input: lora_name = "awesome_lora_v1..."    │
│           ├─ Available: folder_paths.get_filename_list  │
│           │             ("loras")                        │
│           └─ Check: "awesome_lora_v1.safetensors" in list│
│               ❌ FEHLT!                                  │
└────────────────────┬────────────────────────────────────┘
                     ↓
┌─────────────────────────────────────────────────────────┐
│ 6. Validation Result                                    │
│    ✅ Success → Queue Workflow                          │
│    ❌ Error → Return:                                    │
│       {                                                 │
│         "error": "Prompt outputs failed validation",    │
│         "node_errors": {                                │
│           "3": {                                        │
│             "errors": [{                                │
│               "type": "required",                       │
│               "message": "Required input is missing",   │
│               "details": "ckpt_name: 'sd_xl_base...' not│
│                          in available models"           │
│             }],                                         │
│             "class_type": "CheckpointLoaderSimple"      │
│           },                                            │
│           "5": { ... }                                  │
│         }                                               │
│       }                                                 │
└─────────────────────────────────────────────────────────┘
```

---

## Key Insights

### Model Validation Points:

1. **Node Input Types** (`nodes.py`):
   ```python
   class CheckpointLoaderSimple:
       @classmethod
       def INPUT_TYPES(cls):
           return {
               "required": {
                   "ckpt_name": (folder_paths.get_filename_list("checkpoints"),)
               }
           }
   ```
   - Node definiert, welche Modelle erlaubt sind
   - Liste kommt von `folder_paths.get_filename_list()`

2. **File System Scan** (`folder_paths.py`):
   ```python
   get_filename_list("checkpoints")
   → Scans /app/models/checkpoints/
   → Returns ["model1.safetensors", "model2.ckpt", ...]
   ```

3. **Validation** (`execution.py`):
   ```python
   if user_selected_model not in available_models:
       return ERROR
   ```

### Where Models Are Checked:

| Node Type | Input Name | Folder Type | Model Directory |
|-----------|------------|-------------|-----------------|
| CheckpointLoaderSimple | ckpt_name | checkpoints | /app/models/checkpoints/ |
| LoraLoader | lora_name | loras | /app/models/loras/ |
| VAELoader | vae_name | vae | /app/models/vae/ |
| ControlNetLoader | control_net_name | controlnet | /app/models/controlnet/ |
| UpscaleModelLoader | model_name | upscale_models | /app/models/upscale_models/ |

---

## Auto-Download Integration Points

### Option 1: **Pre-Validation Hook** (Recommended)
Intercept workflow before validation:
```python
# In server.py, before validate_prompt()
async def post_prompt(request):
    json_data = await request.json()
    prompt = json_data["prompt"]

    # NEW: Check for missing models and auto-download
    await auto_download_missing_models(prompt)

    # Continue with validation
    valid = await execution.validate_prompt(prompt_id, prompt)
```

### Option 2: **Validation Error Handler**
Catch validation errors and retry after download:
```python
valid = await execution.validate_prompt(prompt_id, prompt)

if not valid[0]:
    # Parse node_errors for missing models
    missing_models = extract_missing_models(valid[3])

    # Download missing models
    for model in missing_models:
        await download_model_from_manager(model)

    # Retry validation
    valid = await execution.validate_prompt(prompt_id, prompt)
```

### Option 3: **Custom Node Hook**
Create a custom node that validates and downloads:
```python
class ModelAutoDownloader:
    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "workflow": ("WORKFLOW",),
                "auto_download": ("BOOLEAN", {"default": True})
            }
        }

    def execute(self, workflow, auto_download):
        if auto_download:
            download_missing_models(workflow)
        return (workflow,)
```

---

## Next Steps

1. ✅ **Implement Workflow Parser**
   - Extract model references from workflow JSON
   - Identify model types (checkpoint, lora, vae, etc.)

2. ✅ **Integrate with Model Manager API**
   - Check if models exist
   - Trigger downloads for missing models

3. ✅ **Add Pre-Validation Hook**
   - Modify ComfyUI server or create middleware
   - Auto-download before validation

4. **Test with Real Workflows**
   - Load templates with missing models
   - Verify auto-download triggers
   - Confirm successful execution after download
