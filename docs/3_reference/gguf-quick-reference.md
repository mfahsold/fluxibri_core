---
title: "GGUF Quick Reference"
summary: "Quick reference guide for testing Axera GGUF integration"
updated: 2025-10-28
---

## GGUF Quick Reference

### Offline Testing (Works NOW)

```bash
# Run complete offline test suite
cd /home/codeai/fluxibri_core
python3 test_offline.py

# Expected: 5/6 tests PASS (validation fails on small files - expected)
```

### Manual Testing (Works NOW)

```bash
# Test GGUF parsing
python3 << 'EOF'
import sys
sys.path.insert(0, '/home/codeai/fluxibri_core/pkg')
from worker.backends.gguf_bridge import GGUFModelBridge

bridge = GGUFModelBridge('/home/codeai/fluxibri_core/pkg/gguf/testdata/dummy.gguf')
print(f"Model: {bridge.summary()['model_name']}")
print(f"Backend: {bridge.get_backend_recommendation()}")
EOF

# Test NPU/CPU selection
python3 << 'EOF'
import sys
sys.path.insert(0, '/home/codeai/fluxibri_core/cmd')
from axera_gguf_inference import AxeraEngine

engine = AxeraEngine(npu_only=False)
print(f"Backend: {engine.backend}")
print(f"NPU Available: {engine.npu_available}")
EOF

# Test configuration generation
python3 << 'EOF'
import sys
sys.path.insert(0, '/home/codeai/fluxibri_core/pkg')
from worker.backends.gguf_bridge import GGUFModelBridge

bridge = GGUFModelBridge('/home/codeai/fluxibri_core/pkg/gguf/testdata/dummy.gguf')
config = bridge.get_inference_config()
print(f"Config: {config}")
EOF
```

### When Network Becomes Available

```bash
# Step 1: Download model
mkdir -p ~/models
wget -O ~/models/tinyllama.gguf \
  'https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf'

# Step 2: Test with real model
python3 << 'EOF'
import sys
sys.path.insert(0, '/home/codeai/fluxibri_core/pkg')
from worker.backends.gguf_bridge import GGUFModelBridge

bridge = GGUFModelBridge('/home/codeai/models/tinyllama.gguf')
print(bridge.summary())
EOF

# Step 3: Run inference
python3 /home/codeai/fluxibri_core/cmd/axera_gguf_inference.py \
  --model ~/models/tinyllama.gguf \
  --prompt "What is machine learning?" \
  --max_tokens 100

# Step 4: Run full test suite
cd /home/codeai/fluxibri_core
python3 tests/axera_gguf_integration_test.py --all
```

### Available Test GGUF Files

| Location                                                                    | Size   | Use                   |
| --------------------------------------------------------------------------- | ------ | --------------------- |
| `/home/codeai/models/test_model.gguf`                                       | 396 B  | Minimal synthetic     |
| `/home/codeai/fluxibri_core/pkg/gguf/testdata/dummy.gguf`                   | 14 KB  | Test with metadata    |
| `/home/codeai/fluxibri_core/third_party/llama.cpp/models/ggml-vocab-*.gguf` | 500KB+ | Real vocabulary files |

### Test Phases

```bash
# Phase 0: Environment validation
python3 tests/axera_gguf_integration_test.py --phases 0

# Phase 1: GGUF parsing
python3 tests/axera_gguf_integration_test.py --phases 1

# Phase 2: NPU initialization
python3 tests/axera_gguf_integration_test.py --phases 2

# Phase 3-5: Require model weights (when network available)
python3 tests/axera_gguf_integration_test.py --model ~/models/tinyllama.gguf --all
```

### Current Status

✅ GGUF parsing: **Working**  
✅ Backend selection: **Working**  
✅ NPU init strategies: **Working** (fallback to CPU)  
✅ CPU inference: **Working**  
⏳ NPU inference: **Blocked** (error 127 from SDK)  
⏳ Full test suite: **Ready** (needs real model)  

### Code Locations

- Main engine: `cmd/axera_gguf_inference.py`
- GGUF bridge: `pkg/worker/backends/gguf_bridge.py`
- Test suite: `tests/axera_gguf_integration_test.py`
- Offline tests: `test_offline.py`

### Documentation

- Full status report: `docs/general/archive/status_archives_2025/AXERA_GGUF_STATUS_20251028.md`
- Offline testing guide: `docs/technical/guides/Testing_Offline.md`
- Complete implementation: `docs/technical/architecture/Axera_GGUF_Implementation.md`

---

**Last tested**: 2025-10-28  
**Status**: Offline-ready ✅
