# How to Prompt the Fluxibri NPU on Raspberry Pi 5

Your NPU is ready! Here are the 3 easiest ways to send prompts:

## 🚀 FASTEST: Shell Wrapper

```bash
cd /home/codeai/fluxibri_core
./ask.sh "What is Python?"
```

## ⚙️ FLEXIBLE: Python Script  

```bash
cd /home/codeai/fluxibri_core
python3 cmd/npu_prompt/main.py "Explain machine learning" --max-tokens 100 --verbose
```

## 🔧 DIRECT: Direct API Call

```bash
python3 /tmp/prompt_npu.py "Hello, NPU!"
```

---

## Examples

```bash
# Check NPU health
./ask.sh --health

# Simple query
./ask.sh "What is AI?"

# Longer response
./ask.sh "Explain neural networks" --max-tokens 150

# With verbose output (shows timestamps)
./ask.sh "Hello world" --verbose

# High temperature (more creative)
./ask.sh "Write a poem" --temperature 0.9
```

---

## Response Format

```
======================================================================
Query: What is Python?
======================================================================

Python is a high-level, interpreted programming language...

======================================================================
Metrics:
  TTFT (Time to First Token): 539ms
  Speed: 10.6 tok/s
  Total Tokens Generated: 28
======================================================================
```

---

## Verify Setup

```bash
# Check mock server running
ps aux | grep mock_ax_llm | grep -v grep

# Check NPU health
./ask.sh --health

# Test inference
./ask.sh "Test"
```

---

## Troubleshooting

| Problem | Solution |
|---------|----------|
| Command not found | `cd /home/codeai/fluxibri_core` first |
| Connection refused | Start mock server: `python3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &` |
| Module not found | `pip3 install requests` |

---

**That's it! You can now prompt the NPU.** 

When Docker is available, run `./scripts/quickstart.sh` and `./fluxibri up` for the full stack.
