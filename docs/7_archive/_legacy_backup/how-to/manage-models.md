---
title: "Managing AI Models"
summary: "A guide on how to download, list, and configure AI models for the Fluxibri stack using Ollama."
updated: 2025-10-29
---

## Managing AI Models with Ollama

The Fluxibri stack leverages Ollama as its primary backend for serving and managing large language models. This guide outlines the standard procedures for downloading new models, listing available ones, and configuring the system to use them.

### Architecture Overview

All models are managed within the `fluxibri-ollama-1` Docker container. You will interact with the Ollama instance running inside this container to perform model management tasks. Configuration is handled through environment variables in the `.env` file at the root of the project.

### 1. Downloading Models on Startup (Recommended)

The recommended way to manage models is to specify them in the `OLLAMA_MODELS` environment variable within your `.env` or `.env.local` file. This ensures that the required models are automatically downloaded when the Ollama container starts.

**Configuration:**

Open your `.env` file and add or modify the `OLLAMA_MODELS` variable. It should be a comma-separated list of model names.

```env
# .env

# A comma-separated list of models to pull on startup.
# Example: OLLAMA_MODELS="gemma:2b,llama3"
OLLAMA_MODELS="gemma:2b"
```

After updating the variable, rebuild and restart the stack:

```bash
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri up --quick
```

The Ollama container will now pull the specified models during its startup sequence.

### 2. Manually Downloading a New Model

You can also manually pull models into the running Ollama container. This is useful for testing or temporary use.

**Command:**

```bash
docker exec fluxibri-ollama-1 ollama pull <model_name>:<tag>
```

**Example:**

To download the `gemma:2b` model, which is a small and capable model, you would run:

```bash
docker exec fluxibri-ollama-1 ollama pull gemma:2b
```

The download process will show progress bars for each layer of the model. This can take a significant amount of time and disk space depending on the model size.

### 2. Listing Available Models

To see which models are already downloaded and available to the Ollama server, use the `ollama list` command.

**Command:**

```bash
docker exec fluxibri-ollama-1 ollama list
```

This will output a table showing the model name, ID, size, and modification date for all locally stored models.

### 3. Configuring the Stack to Use a Model

Fluxibri uses environment variables to map abstract model tiers (e.g., `llmd-coding`) to specific Ollama models. These variables are defined in the `.env` or `.env.local` file.

**Example Configuration:**

To ensure the `llmd-coding` tier used by tools like Cline points to the correct model, you would set the following variable in your `.env` file:

```
# .env

# Ollama Model Configuration
# Defines the specific Ollama models to be used for different task-oriented tiers.
# - OLLAMA_CODING_MODEL: Must support function calling for tools like Cline.
#   - Recommended: command-r:35b-instruct, hermes-2-pro-mistral:7b
#   - Avoid: qwen2.5-coder:7b-instruct (lacks function calling, causes errors)
OLLAMA_CODING_MODEL="command-r:35b-instruct"
```

After changing any environment variables, you must rebuild and restart the stack for the changes to take effect:

```bash
./scripts/quickstart.sh
./fluxibri up --quick
```

By following these steps, you can effectively manage the lifecycle of AI models within your Fluxibri deployment.
