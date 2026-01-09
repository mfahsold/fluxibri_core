---
title: "Cline - Fluxibri Integration Guide (2025)"
updated: 2026-01-09
---

# Cline - Fluxibri Integration Guide (2025)

This guide provides a complete setup for using Fluxibri's LLM-D endpoint with Cline (Roo Code) in VS Code.

## Overview

Fluxibri provides an **OpenAI-compatible API** server that exposes local LLM-D inference capabilities. Cline (formerly Roo Code) can be configured to use this API, giving you access to Fluxibri's powerful multimodal models directly within VS Code.

## Prerequisites

1. **Cline Extension**: Install Roo Code from VS Code Marketplace
2. **Fluxibri Stack**: Running orchestrator + workers + API server
3. **Network Access**: API server running on accessible port (default: 8100)

## Quick Setup (Recommended)

Use the automated setup script for the fastest configuration:

### Automated Setup
```bash
# Run the setup script from your project root
./scripts/setup_cline_integration.sh
```

This script will:
- ✅ Check your environment and dependencies
- ✅ Verify Fluxibri API server status
- ✅ Set up VS Code configuration automatically
- ✅ Test the connection
- ✅ Provide step-by-step next steps

### Manual Setup (Alternative)

If you prefer manual configuration, continue reading.

## Starting the API Server

### Option 1: Using Fluxibri CLI (Recommended)
```bash
# If you have a running stack, start API server in background
go run ./cmd/fluxibri api server &
```

### Option 2: Manual Build and Run
```bash
# Build and start API server directly
make build
./build/api_server
```

### Option 3: Using Dev Stack
```bash
# Start full development environment (includes API server)
go run ./cmd/fluxibri dev-up
```

## Verifying API Server Status

Check that the API server is running and accessible:

```bash
# Health check
curl http://localhost:8100/health

# List available models
curl http://localhost:8100/v1/models

# Quick inference test
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llmd-micro",
    "messages": [{"role": "user", "content": "Hello from Fluxibri!"}],
    "temperature": 0.7
  }'
```

## Cline Configuration

### Step 1: Open Cline Settings

1. Open VS Code
2. Open Cline sidebar (Roo Code icon)
3. Click the gear/settings icon
4. Choose "Custom Provider" from the API provider dropdown

### Step 2: Configure Provider Settings

Set the following values:

**Basic Settings:**
- **Provider Name**: `Fluxibri`
- **Base URL**: `http://localhost:8100/v1`
- **API Key**: `dummy` (or any non-empty string, Fluxibri doesn't validate)

**Advanced Settings:**
- **Model**: Leave blank (will use API defaults) or set to `llmd-micro`, `llmd-small`, or `llmd-big`
- **Context Window**: 8192 (adjust based on your models)
- **Max Tokens**: 2048

### Step 3: Model Configuration (Alternative)

You can also configure multiple models via Cline's model settings. Add to your Cline configuration:

```json
{
  "models": {
    "fluxibri-micro": {
      "name": "Fluxibri Micro (Fast)",
      "provider": "Fluxibri",
      "model": "llmd-micro",
      "contextWindow": 8192,
      "temperature": 0.7
    },
    "fluxibri-small": {
      "name": "Fluxibri Small (Balanced)",
      "provider": "Fluxibri",
      "model": "llmd-small",
      "contextWindow": 16384,
      "temperature": 0.3
    },
    "fluxibri-big": {
      "name": "Fluxibri Big (High Quality)",
      "provider": "Fluxibri",
      "model": "llmd-big",
      "contextWindow": 32768,
      "temperature": 0.1
    }
  },
  "defaultModel": "fluxibri-small"
}
```

#### Complete Sample Cline Configuration

Create or update your Cline configuration file at `~/.vscode/settings.json` or your project's `.vscode/settings.json`:

```json
{
  "cline.customProviders": [
    {
      "name": "Fluxibri",
      "provider": "openai-compatible",
      "baseUrl": "http://localhost:8100/v1",
      "apiKey": "dummy",
      "models": [
        {
          "name": "llmd-micro",
          "description": "Fast, lightweight model for quick tasks"
        },
        {
          "name": "llmd-small",
          "description": "Balanced model for general coding and analysis"
        },
        {
          "name": "llmd-big",
          "description": "High-quality model for complex tasks"
        }
      ],
      "defaultModel": "llmd-small",
      "contextWindow": 16384,
      "maxTokens": 2048,
      "temperature": 0.3,
      "supportsStreaming": true
    }
  ],
  "cline.defaultModel": "llmd-small"
}
```

## Testing the Integration

### Basic Test
1. In Cline chat, type: "Hello! Can you help me with some Python code?"
2. Cline should respond using Fluxibri's LLM-D models

### Advanced Testing

Test different capabilities:

**Code Generation:**
```
Write a Python function that calculates fibonacci numbers using memoization.
```

**File Analysis:**
```
Please analyze this code file and suggest improvements: [paste file content]
```

**Streaming Support:**
All responses use streaming by default, providing responsive real-time feedback.

## Available Models

Fluxibri exposes these models via the API:

| Model ID | Description | Use Case |
|----------|-------------|----------|
| `llmd-micro` | Fast, lightweight model | Quick iterations, simple tasks |
| `llmd-small` | Balanced performance | General coding, analysis |
| `llmd-big` | High-quality model | Complex tasks, detailed analysis |
| `llmd-coding` | Code-specialized (Ollama) | Programming tasks |
| `llmd-ocr` | Document OCR (Ollama) | Document analysis |

## Configuration for Different Environments

### Local Development
```json
{
  "api": {
    "provider": "openai-compatible",
    "baseUrl": "http://localhost:8100/v1",
    "apiKey": "dummy"
  }
}
```

### Remote Access
If Fluxibri runs on a different machine:

```json
{
  "api": {
    "provider": "openai-compatible",
    "baseUrl": "http://your-server:8100/v1",
    "apiKey": "dummy"
  }
}
```

### Custom Port
If using a different API port:

```bash
# Set environment variable
export API_PORT=8200

# Then start API server, or configure Cline to use port 8200
# Base URL: http://localhost:8200/v1
```

## Troubleshooting

### Common Issues

**1. Connection Refused**
- Ensure API server is running: `ps aux | grep api_server`
- Check port availability: `lsof -i :8100`
- Verify Cline base URL matches your API server port

**2. "No models available"**
- Check orchestrator and workers are running
- Verify models are loaded: `curl http://localhost:8100/v1/models`

**3. Slow responses**
- Check worker tier selection
- Monitor system resources
- Consider using smaller models for faster iteration

**4. Streaming not working**
- Ensure API_PORT matches Cline configuration
- Check network connectivity between Cline and Fluxibri

### Debug Commands

```bash
# Check API server logs
tail -f logs/serv_api_server_*.log

# Test direct API calls
curl -v http://localhost:8100/v1/models

# Verify orchestrator connectivity
curl -v http://localhost:9000/health

# Check service registry
redis-cli keys 'service:*'
```

### Log Analysis

**API Server Logs:**
```bash
# Real-time debugging
tail -f logs/serv_api_server_*.log | grep -i error

# Request tracking
grep "2023-10-28.*chat/completions" logs/serv_api_server_*.log
```

## Advanced Features

### Session Management
Fluxibri supports conversation sessions in Cline through `conversation_id`. Each Cline session remains persistent across API calls.

### Energy-Aware Inference
Fluxibri automatically selects optimal model tiers based on:
- Available compute resources
- Energy tariffs and solar power availability
- User-requested response characteristics

### Multi-backend Support
Fluxibri routes requests between different inference backends (LLAMA.cpp, Ollama, ollama, etc.) automatically based on model availability and performance.

## Integration Benefits

Using Fluxibri with Cline provides:

1. **Local Execution**: Keep all data local, privacy-focused development
2. **Multi-modal Support**: Text, code, and multimodal models available
3. **Energy Efficiency**: Automatic power-aware model selection
4. **Streaming Support**: Real-time responses with immediate feedback
5. **Scalability**: From single machines to distributed clusters
6. **Observability**: Full tracing and monitoring of all requests

## Next Steps

1. Complete initial setup and testing
2. Experiment with different model tiers for various task types
3. Explore advanced features like document analysis and multimodal capabilities
4. Consider integrating with production deployment pipelines

For additional help, refer to:
- [Fluxibri Architecture Overview](../../architecture/ARCHITECTURE_CURRENT.md)
- [API Reference](../../reference/API_Reference.md)
- [Troubleshooting Guide](Troubleshooting_Production.md)
