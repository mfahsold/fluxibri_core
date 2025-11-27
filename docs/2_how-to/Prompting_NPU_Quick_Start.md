------------------------------------------------------------------------

title: "Prompting the Fluxibri NPU on Raspberry Pi 5"title: "Prompting
the Fluxibri NPU on Raspberry Pi 5"

summary: "Quick guide to send prompts to the AX8850 NPU using the mock
ax-llm API"summary: "Quick guide to send prompts to the AX8850 NPU using
the mock ax-llm API"

updated: 2025-10-27updated: 2025-10-27

------------------------------------------------------------------------

# # How to Prompt the NPU## How to Prompt the NPU

Your Raspberry Pi 5 is now ready to accept prompts! The NPU mock server
is running and configured for hybrid ax-llm + llama.cpp inference.Your
Raspberry Pi 5 is now ready to accept prompts! The NPU mock server is
running and configured for hybrid ax-llm + llama.cpp inference.

# ## Prerequisites## Prerequisites

Make sure the mock NPU server is running:Make sure the mock NPU server
is running:

`bash`bash

# Check if already running# Check if already running

ps aux \| grep mock_ax_llm \| grep -v grepps aux \| grep mock_ax_llm \|
grep -v grep

# If not running, start it:# If not running, start it:

python3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &python3
cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &


# # Option 1: Simple Shell Wrapper (Easiest)## Option 1: Simple Shell Wrapper (Easiest)

    ```bash```bash

    cd /home/codeai/fluxibri_corecd /home/codeai/fluxibri_core

# Basic query# Basic query

    ./ask.sh "What is Python?"./ask.sh "What is Python?"

# With more tokens# With more tokens

    ./ask.sh "Explain machine learning" --max-tokens 100./ask.sh "Explain machine learning" --max-tokens 100

# Verbose output# Verbose output

    ./ask.sh "Hello world" --verbose./ask.sh "Hello world" --verbose

# Check NPU health# Check NPU health

    ./ask.sh --health./ask.sh --health

# # Option 2: Python Script (More Control)## Option 2: Python Script (More Control)

`bash`bash

cd /home/codeai/fluxibri_corecd /home/codeai/fluxibri_core

# Basic query# Basic query

python3 cmd/npu_prompt/main.py "What is Python?"python3
cmd/npu_prompt/main.py "What is Python?"

# With options# With options

python3 cmd/npu_prompt/main.py "Explain AI" --max-tokens 100
--temperature 0.9 --verbosepython3 cmd/npu_prompt/main.py "Explain AI"
--max-tokens 100 --temperature 0.9 --verbose

# Health check# Health check

python3 cmd/npu_prompt/main.py --healthpython3 cmd/npu_prompt/main.py
--health


# # Option 3: Python Script from Anywhere## Option 3: Python Script from Anywhere

    ```bash```bash

    python3 /tmp/prompt_npu.py "What is machine learning?"python3 /tmp/prompt_npu.py "What is machine learning?"

# # Example Prompts## Example Prompts

`bash`bash

# Technical questions# Technical questions

./ask.sh "What is a neural network?"./ask.sh "What is a neural network?"

./ask.sh "How does backpropagation work?"./ask.sh "How does
backpropagation work?"

./ask.sh "Explain transformer architecture"./ask.sh "Explain transformer
architecture"

# Creative# Creative

./ask.sh "Write a short poem about technology"./ask.sh "Write a short
poem about technology"

./ask.sh "Tell me a joke"./ask.sh "Tell me a joke"

# Health & System# Health & System

./ask.sh --health./ask.sh --health

./ask.sh "What are your capabilities?"./ask.sh "What are your
capabilities?"


# # Output Format## Output Format

    Each response shows:Each response shows:

    ```text```

    ============================================================================================================================================

    Query: <your prompt>Query: <your prompt>

    ============================================================================================================================================

    <generated response><generated response>

    ============================================================================================================================================

    Metrics:Metrics:

      TTFT (Time to First Token): 539ms  TTFT (Time to First Token): 539ms

      Speed: 10.6 tok/s  Speed: 10.6 tok/s

      Total Tokens Generated: 28  Total Tokens Generated: 28

    ============================================================================================================================================

-   **TTFT**: First token latency (typically 539ms for mock server)-
    **TTFT**: First token latency (typically 539ms for mock server)

-   **Speed**: Tokens generated per second- **Speed**: Tokens generated
    per second

-   **Tokens**: Total tokens in the response- **Tokens**: Total tokens
    in the response

# # Available Options## Available Options

`bash`bash

./ask.sh --help./ask.sh --help


# Shows:

    Shows:# --max-tokens N      : Maximum tokens to generate (default: 50)

# --temperature T     : Sampling temperature 0.0-1.0 (default: 0.7)

    ```text# --verbose, -v       : Show timestamps and detailed output

    --max-tokens N      : Maximum tokens to generate (default: 50)# --health            : Check NPU health status

    --temperature T     : Sampling temperature 0.0-1.0 (default: 0.7)```

    --verbose, -v       : Show timestamps and detailed output

    --health            : Check NPU health status## Configuration

The NPU is configured in `.env.local`:

# # Configuration

``` bash

The NPU is configured in `.env.local`:# Check current config

cat .env.local | grep AXERA

```bash

# Check current config# You should see:

cat .env.local | grep AXERA# AXERA_API_ADDR=http://localhost:8888

```# AXERA_API_PORT=8888

# BACKEND_PRIORITY=axera,llamacpp

You should see:# CIRCUIT_BREAKER_THRESHOLD=5
```

``` bash

AXERA_API_ADDR=http://localhost:8888## Troubleshooting

AXERA_API_PORT=8888

BACKEND_PRIORITY=axera,llamacpp### NPU not responding

CIRCUIT_BREAKER_THRESHOLD=5```bash

```# Check if mock server is running

ps aux | grep mock_ax_llm | grep -v grep

# # Troubleshooting

# If not, start it

# ## NPU not respondingpython3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &

```bash# Test connection

# Check if mock server is runningcurl -X POST http://localhost:8888/health

ps aux | grep mock_ax_llm | grep -v grep```

# If not, start it### Connection refused

python3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &```bash

# Verify port 8888 is open

# Test connectionnetstat -tln | grep 8888

curl -X POST http://localhost:8888/health

```# Or use lsof

lsof -i :8888

# ## Connection refused```

```bash### Python requests module not found

# Verify port 8888 is open```bash

netstat -tln | grep 8888pip3 install requests
```

# Or use lsof

lsof -i :8888## Next Steps


    Once the full Fluxibri stack is deployed (requires Docker):

# ## Python requests module not found

    ```bash

    ```bash# Build everything

    pip3 install requests./scripts/quickstart.sh

# Start the full stack

# # Next Steps./fluxibri up

Once the full Fluxibri stack is deployed (requires Docker):# Prompt via
CLI

./fluxibri ask "Your prompt here"

`bash`

# Build everything

./scripts/quickstart.shFor now, use `./ask.sh` for direct NPU testing!
\# Start the full stack ./fluxibri up

# Prompt via CLI

./fluxibri ask "Your prompt here" \`\`\`

For now, use `./ask.sh` for direct NPU testing!
